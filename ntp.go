package main

// Hora atómica: cliente SNTP (RFC 4330) contra servidores públicos referenciados a
// relojes atómicos. Se elige la respuesta con menor retraso de ida y vuelta, que es
// la más precisa, y se guarda el desfase del reloj de la PC.

import (
	"bufio"
	"encoding/binary"
	"errors"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type timeServer struct {
	Host string `json:"servidor"`
	Name string `json:"nombre"`
}

var defaultTimeServers = []timeServer{
	{"cronos.cenam.mx:123", "CENAM, México"},
	{"time.nist.gov:123", "NIST, EE. UU."},
	{"time.google.com:123", "Google"},
	{"time.cloudflare.com:123", "Cloudflare"},
	{"time.windows.com:123", "Microsoft"},
	{"pool.ntp.org:123", "NTP Pool"},
}

func timeServers() []timeServer {
	v := strings.TrimSpace(os.Getenv("TRADUCTOR_NTP_SERVERS"))
	if v == "" {
		return defaultTimeServers
	}
	var out []timeServer
	for _, h := range strings.Split(v, ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, timeServer{Host: h, Name: h})
		}
	}
	return out
}

const ntpEpochOffset = 2208988800 // segundos entre 1900 (NTP) y 1970 (Unix)

func toNTP(t time.Time) uint64 {
	secs := uint64(t.Unix() + ntpEpochOffset)
	frac := (uint64(t.Nanosecond()) << 32) / 1e9
	return secs<<32 | frac
}

func fromNTP(v uint64) time.Time {
	secs := int64(v>>32) - ntpEpochOffset
	nanos := (int64(v&0xffffffff) * 1e9) >> 32
	return time.Unix(secs, nanos)
}

// parseNTP valida la respuesta y calcula desfase y retraso con los cuatro tiempos:
// t1 envío (cliente), t2 recepción (servidor), t3 envío (servidor), t4 recepción (cliente).
func parseNTP(resp []byte, t1, t4 time.Time, sent uint64) (off, delay time.Duration, stratum int, err error) {
	if len(resp) < 48 {
		return 0, 0, 0, errors.New("respuesta NTP incompleta")
	}
	li, mode := resp[0]>>6, resp[0]&7
	stratum = int(resp[1])
	if mode != 4 && mode != 5 {
		return 0, 0, stratum, errors.New("modo NTP inesperado")
	}
	if li == 3 || stratum == 0 || stratum > 15 {
		return 0, 0, stratum, errors.New("servidor NTP sin sincronizar")
	}
	if binary.BigEndian.Uint64(resp[24:32]) != sent {
		return 0, 0, stratum, errors.New("la respuesta NTP no corresponde a la consulta")
	}
	t2 := fromNTP(binary.BigEndian.Uint64(resp[32:40]))
	t3 := fromNTP(binary.BigEndian.Uint64(resp[40:48]))
	off = (t2.Sub(t1) + t3.Sub(t4)) / 2
	delay = t4.Sub(t1) - t3.Sub(t2)
	if delay < 0 {
		delay = 0
	}
	return off, delay, stratum, nil
}

func ntpQuery(addr string, timeout time.Duration) (off, delay time.Duration, stratum int, err error) {
	conn, err := net.DialTimeout("udp", addr, timeout)
	if err != nil {
		return 0, 0, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	req := make([]byte, 48)
	req[0] = 0x23 // LI=0, versión 4, modo cliente
	t1 := time.Now()
	sent := toNTP(t1)
	binary.BigEndian.PutUint64(req[40:], sent)
	if _, err = conn.Write(req); err != nil {
		return 0, 0, 0, err
	}
	resp := make([]byte, 128)
	n, err := conn.Read(resp)
	t4 := time.Now()
	if err != nil {
		return 0, 0, 0, err
	}
	return parseNTP(resp[:n], t1, t4, sent)
}

type clockAttempt struct {
	Server string  `json:"servidor"`
	Name   string  `json:"nombre"`
	OK     bool    `json:"ok"`
	Delay  float64 `json:"retraso_ms,omitempty"`
	Error  string  `json:"error,omitempty"`
}

type clockState struct {
	mu       sync.Mutex
	ok       bool
	method   string
	offset   time.Duration
	delay    time.Duration
	stratum  int
	server   timeServer
	at       time.Time
	attempts []clockAttempt
	syncing  bool
}

type sample struct {
	srv     timeServer
	off     time.Duration
	delay   time.Duration
	stratum int
}

// pickBest elige la muestra con menor retraso; prefiere CENAM si su retraso
// está a menos de 20 ms de la mejor (hora oficial de México).
func pickBest(samples []sample) sample {
	sort.Slice(samples, func(i, j int) bool { return samples[i].delay < samples[j].delay })
	best := samples[0]
	for _, s := range samples {
		if strings.HasPrefix(s.srv.Host, "cronos.cenam.mx") && s.delay <= best.delay+20*time.Millisecond {
			return s
		}
	}
	return best
}

func (a *app) syncClock() {
	a.clock.mu.Lock()
	if a.clock.syncing {
		a.clock.mu.Unlock()
		return
	}
	a.clock.syncing = true
	a.clock.mu.Unlock()
	defer func() { a.clock.mu.Lock(); a.clock.syncing = false; a.clock.mu.Unlock() }()

	servers := timeServers()
	type res struct {
		s   sample
		err error
	}
	ch := make(chan res, len(servers))
	for _, s := range servers {
		go func(s timeServer) {
			off, d, st, err := ntpQuery(s.Host, 2*time.Second)
			ch <- res{sample{s, off, d, st}, err}
		}(s)
	}
	var good []sample
	var attempts []clockAttempt
	for range servers {
		r := <-ch
		at := clockAttempt{Server: strings.TrimSuffix(r.s.srv.Host, ":123"), Name: r.s.srv.Name, OK: r.err == nil}
		if r.err != nil {
			at.Error = r.err.Error()
		} else {
			at.Delay = ms(r.s.delay)
			good = append(good, r.s)
		}
		attempts = append(attempts, at)
	}
	if len(good) > 0 {
		best := pickBest(good)
		// refina con tres consultas más al mejor servidor y se queda con la de menor retraso
		for i := 0; i < 3; i++ {
			if off, d, st, err := ntpQuery(best.srv.Host, 2*time.Second); err == nil && d < best.delay {
				best.off, best.delay, best.stratum = off, d, st
			}
		}
		a.setClock(true, "ntp", best.off, best.delay, best.stratum, best.srv, attempts)
		return
	}
	if off, d, err := a.httpTime(); err == nil {
		a.setClock(true, "http", off, d, 0, timeServer{"cloudflare.com", "Cloudflare (respaldo por HTTPS)"}, attempts)
		return
	}
	a.setClock(false, "sistema", 0, 0, 0, timeServer{"", "Reloj de esta PC"}, attempts)
}

func (a *app) setClock(ok bool, method string, off, delay time.Duration, stratum int, srv timeServer, attempts []clockAttempt) {
	a.clock.mu.Lock()
	defer a.clock.mu.Unlock()
	a.clock.ok, a.clock.method, a.clock.offset, a.clock.delay, a.clock.stratum = ok, method, off, delay, stratum
	a.clock.server, a.clock.at, a.clock.attempts = srv, time.Now(), attempts
	log.Printf("hora: %s %s desfase=%v retraso=%v", method, srv.Host, off, delay)
}

// httpTime usa la marca de tiempo con milisegundos de cdn-cgi/trace cuando el UDP 123 está bloqueado.
func (a *app) httpTime() (time.Duration, time.Duration, error) {
	u := envOr("TRADUCTOR_TIME_HTTP", "https://www.cloudflare.com/cdn-cgi/trace")
	c := &http.Client{Timeout: 5 * time.Second, Transport: a.cloud.Transport}
	t1 := time.Now()
	resp, err := c.Get(u)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	t4 := time.Now()
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "ts=") {
			f, err := strconv.ParseFloat(strings.TrimPrefix(line, "ts="), 64)
			if err != nil {
				return 0, 0, err
			}
			sec, frac := math.Modf(f)
			server := time.Unix(int64(sec), int64(frac*1e9))
			rtt := t4.Sub(t1)
			mid := t1.Add(rtt / 2)
			return server.Sub(mid), rtt, nil
		}
	}
	return 0, 0, errors.New("sin marca de tiempo")
}

func ms(d time.Duration) float64 { return math.Round(float64(d)/1e4) / 100 }

func (a *app) clockJSON() map[string]any {
	a.clock.mu.Lock()
	defer a.clock.mu.Unlock()
	unc := 0.0
	if a.clock.ok {
		unc = ms(a.clock.delay/2) + 0.5
	}
	since := -1.0
	if !a.clock.at.IsZero() {
		since = math.Round(time.Since(a.clock.at).Seconds())
	}
	return map[string]any{
		"ok":                  a.clock.ok,
		"metodo":              a.clock.method,
		"servidor":            strings.TrimSuffix(a.clock.server.Host, ":123"),
		"fuente":              a.clock.server.Name,
		"desfase_ms":          ms(a.clock.offset),
		"incertidumbre_ms":    unc,
		"estrato":             a.clock.stratum,
		"sincronizado_hace_s": since,
		"sincronizando":       a.clock.syncing,
		"intentos":            a.clock.attempts,
		"utc_ms":              float64(time.Now().Add(a.clock.offset).UnixNano()) / 1e6,
	}
}

func (a *app) clockLoop() {
	a.syncClock()
	t := time.NewTicker(15 * time.Minute)
	for range t.C {
		a.syncClock()
	}
}

func (a *app) timeNow(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.clockJSON())
}

func (a *app) timeSync(w http.ResponseWriter, r *http.Request) {
	a.syncClock()
	writeJSON(w, http.StatusOK, a.clockJSON())
}
