package main

// Leer el texto de una imagen con el lector de texto (OCR) que trae Windows. Es mucho más rápido
// que pedirle al modelo que mire la imagen (en una PC sin tarjeta de video, eso tarda medio minuto
// o más): el modelo solo mira la imagen si Windows no encuentra texto. En Windows lo hace
// ocr_windows.go con PowerShell; fuera de Windows (pruebas) hay uno simulado en ocr_other.go.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ocrLine struct {
	T string  `json:"t"` // texto de la línea
	X float64 `json:"x"` // caja de la línea en píxeles de la imagen
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type ocrResult struct {
	Lineas []ocrLine `json:"lineas"`
	Idioma string    `json:"idioma,omitempty"` // idioma del lector que usó Windows (es-MX, en-US…)
}

var errNoOCR = errors.New("este equipo no tiene el lector de texto de Windows")

// ocrRun lo pone cada sistema (ocr_windows.go / ocr_other.go); las pruebas lo cambian.
var ocrRun func(ctx context.Context, img []byte, lang string) (ocrResult, error)

const ocrMax = 20 << 20

func (a *app) ocr(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, ocrMax+1))
	if err != nil {
		return
	}
	if len(b) > ocrMax || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		jsonErr(w, http.StatusBadRequest, "imagen", "Usa una imagen JPG, PNG, WebP o GIF de menos de 20 MB.")
		return
	}
	lang := r.URL.Query().Get("idioma")
	if lang != "es" && lang != "en" {
		lang = ""
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	res, err := ocrRun(ctx, b, lang)
	switch {
	case errors.Is(err, errNoOCR):
		jsonErr(w, http.StatusNotImplemented, "sin-ocr", err.Error())
	case err != nil:
		jsonErr(w, http.StatusBadGateway, "ocr", err.Error())
	default:
		if res.Lineas == nil {
			res.Lineas = []ocrLine{}
		}
		writeJSON(w, http.StatusOK, res)
	}
}

// parseOCR lee lo que deja el script de PowerShell. Windows PowerShell 5.1 convierte a JSON un
// arreglo de un solo elemento como un objeto suelto: se aceptan las dos formas.
func parseOCR(out []byte) (ocrResult, error) {
	out = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(out), []byte("\xef\xbb\xbf")))
	var raw struct {
		Error  string          `json:"error"`
		Idioma string          `json:"idioma"`
		Lineas json.RawMessage `json:"lineas"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return ocrResult{}, fmt.Errorf("el lector de texto de Windows respondió algo raro: %v", err)
	}
	if raw.Error == "sin-idioma" {
		return ocrResult{}, errNoOCR
	}
	if raw.Error != "" {
		return ocrResult{}, fmt.Errorf("el lector de texto de Windows falló: %s", raw.Error)
	}
	var ls []ocrLine
	switch l := bytes.TrimSpace(raw.Lineas); {
	case len(l) == 0 || string(l) == "null":
	case l[0] == '{':
		var one ocrLine
		if err := json.Unmarshal(l, &one); err != nil {
			return ocrResult{}, err
		}
		ls = []ocrLine{one}
	default:
		if err := json.Unmarshal(l, &ls); err != nil {
			return ocrResult{}, err
		}
	}
	res := ocrResult{Idioma: raw.Idioma, Lineas: []ocrLine{}}
	for _, ln := range ls {
		if ln.T = strings.TrimSpace(ln.T); ln.T != "" {
			res.Lineas = append(res.Lineas, ln)
		}
	}
	return res, nil
}

// ocrScript usa Windows.Media.Ocr desde Windows PowerShell 5.1 (PowerShell 7 ya no carga las
// clases de Windows). Va en un archivo .ps1 temporal y solo usa ASCII. Las rutas y el idioma llegan
// por variables de entorno, nunca dentro del script. El resultado se escribe en un archivo en UTF-8,
// sin depender de la página de códigos de la consola.
const ocrScript = `$ErrorActionPreference = 'Stop'
function Fin($o) {
  [IO.File]::WriteAllText($env:TRADUCTOR_OCR_OUT, (ConvertTo-Json -InputObject $o -Depth 4 -Compress), (New-Object Text.UTF8Encoding $false))
  exit 0
}
try {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime
  $null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
  $null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
  $null = [Windows.Foundation.IAsyncOperation` + "`" + `1, Windows.Foundation, ContentType = WindowsRuntime]
  $null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Foundation, ContentType = WindowsRuntime]
  $null = [Windows.Storage.Streams.RandomAccessStream, Windows.Storage.Streams, ContentType = WindowsRuntime]
  $null = [WindowsRuntimeSystemExtensions]
  $awaiter = [WindowsRuntimeSystemExtensions].GetMember('GetAwaiter', 'Method', 'Public,Static') |
    Where-Object { $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' } | Select-Object -First 1
  function Await($op, [Type]$t) { $awaiter.MakeGenericMethod($t).Invoke($null, @($op)).GetResult() }
  $file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($env:TRADUCTOR_OCR_IN)) ([Windows.Storage.StorageFile])
  $stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
  $decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
  $bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
  $engine = $null
  $want = $env:TRADUCTOR_OCR_IDIOMA
  if ($want) {
    $lang = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages | Where-Object { $_.LanguageTag -like ($want + '*') } | Select-Object -First 1
    if ($lang) { $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($lang) }
  }
  if (-not $engine) { $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages() }
  if (-not $engine) {
    $lang = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages | Select-Object -First 1
    if ($lang) { $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($lang) }
  }
  if (-not $engine) { Fin @{ error = 'sin-idioma' } }
  $res = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
  $lineas = @(foreach ($l in $res.Lines) {
    $ws = @($l.Words)
    if ($ws.Count -eq 0) { continue }
    $x = ($ws | ForEach-Object { $_.BoundingRect.X } | Measure-Object -Minimum).Minimum
    $y = ($ws | ForEach-Object { $_.BoundingRect.Y } | Measure-Object -Minimum).Minimum
    $r = ($ws | ForEach-Object { $_.BoundingRect.X + $_.BoundingRect.Width } | Measure-Object -Maximum).Maximum
    $h = ($ws | ForEach-Object { $_.BoundingRect.Height } | Measure-Object -Maximum).Maximum
    @{ t = $l.Text; x = [math]::Round($x, 1); y = [math]::Round($y, 1); w = [math]::Round($r - $x, 1); h = [math]::Round($h, 1) }
  })
  Fin @{ idioma = $engine.RecognizerLanguage.LanguageTag; lineas = $lineas }
} catch {
  Fin @{ error = $_.Exception.Message }
}
`
