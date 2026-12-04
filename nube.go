// nube.go — «Ollama en la nube»: la IA corre en los servidores de Ollama (ollama.com) con la clave
// de API de la cuenta del usuario, sin descargar modelos ni usar el procesador de la PC.
//
// La clave se guarda cifrada con el usuario de Windows (DPAPI), igual que la de Claude, y la página
// nunca la ve: pide aquí y este puente agrega «Authorization: Bearer …» camino a ollama.com/api.
// En la nube no hay salida estructurada (Ollama no la admite allá): la página manda la forma del
// JSON dentro del pedido y lee la respuesta con tolerancia.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
)

// Lo único que la página puede pedirle a la nube: la lista de modelos, el saldo, qué sabe hacer un
// modelo y el chat. Nada de borrar, subir ni crear modelos.
var nubeOps = map[string]string{"tags": "GET", "balance": "GET", "show": "POST", "chat": "POST"}

func (a *app) nubeKey() (string, string) {
	c := a.loadCfg()
	if c.NubeClave != "" {
		if raw, err := base64.StdEncoding.DecodeString(c.NubeClave); err == nil {
			if plain, err := unprotectSecret(raw, c.NubeCifrado); err == nil {
				return strings.TrimSpace(string(plain)), "app"
			} else {
				log.Println("no pude descifrar la clave de Ollama guardada:", err)
			}
		}
	}
	if k := strings.TrimSpace(os.Getenv("OLLAMA_API_KEY")); k != "" {
		return k, "entorno"
	}
	return "", ""
}

// nubeKeyProblem dice por qué un texto no sirve como clave de API de Ollama ("" si sirve). Ollama no
// publica un formato fijo para sus claves, así que se rechaza lo que con seguridad no es una: la clave
// de Claude, la clave pública de la instalación (ssh-ed25519 …, que se confunde fácil) y lo que no
// podría ir en un encabezado HTTP.
func nubeKeyProblem(k string) string {
	switch {
	case k == "":
		return "Pega tu clave de API de Ollama."
	case strings.HasPrefix(k, "sk-ant-"):
		return "Esa es una clave de Anthropic (Claude). Para Ollama en la nube crea una clave en ollama.com → Settings → Keys."
	case strings.HasPrefix(k, "ssh-"):
		return "Esa es la clave pública de tu Ollama (ssh-ed25519…), no una clave de API. Crea una clave de API en ollama.com → Settings → Keys."
	case len(k) < 20 || len(k) > 400:
		return "Esa no parece una clave de API de Ollama: revisa que la copiaste completa."
	}
	for i := 0; i < len(k); i++ {
		if k[i] < 0x21 || k[i] > 0x7e {
			return "Esa no parece una clave de API de Ollama: tiene espacios o caracteres raros."
		}
	}
	return ""
}

func (a *app) nubeSetKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Clave string `json:"clave"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		jsonErr(w, http.StatusBadRequest, "formato", "Solicitud inválida.")
		return
	}
	k := strings.TrimSpace(in.Clave)
	if p := nubeKeyProblem(k); p != "" {
		jsonErr(w, http.StatusBadRequest, "clave", p)
		return
	}
	enc, method, err := protectSecret([]byte(k))
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "cifrado", "No pude cifrar la clave: "+err.Error())
		return
	}
	if err := a.updateCfg(func(c *config) { c.NubeClave, c.NubeCifrado = base64.StdEncoding.EncodeToString(enc), method }); err != nil {
		jsonErr(w, http.StatusInternalServerError, "disco", "No pude guardar la clave: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pista": hint(k)})
}

func (a *app) nubeDelKey(w http.ResponseWriter, r *http.Request) {
	_ = a.updateCfg(func(c *config) { c.NubeClave, c.NubeCifrado = "", "" })
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) nubeProxy(w http.ResponseWriter, r *http.Request) {
	a.touch()
	op := r.PathValue("op")
	method, ok := nubeOps[op]
	if !ok || method != r.Method {
		jsonErr(w, http.StatusNotFound, "no_existe", "Operación desconocida.")
		return
	}
	key, _ := a.nubeKey()
	if key == "" && op != "tags" { // la lista de modelos de la nube es pública
		jsonErr(w, http.StatusUnauthorized, "sin_clave", "No hay clave de Ollama configurada.")
		return
	}
	var body io.Reader
	if method == http.MethodPost {
		b, err := io.ReadAll(io.LimitReader(r.Body, maxAIBody+1))
		if err != nil {
			return
		}
		if len(b) > maxAIBody {
			jsonErr(w, http.StatusRequestEntityTooLarge, "request_too_large", "La solicitud es demasiado grande.")
			return
		}
		if !json.Valid(b) {
			jsonErr(w, http.StatusBadRequest, "formato", "Solicitud inválida.")
			return
		}
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(r.Context(), method, a.nubeBase+"/api/"+op, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	a.pipe(w, r, a.cloud, req)
}
