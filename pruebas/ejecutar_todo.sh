#!/usr/bin/env bash
# Corre las suites que funcionan en Linux/macOS y arma el reporte (pruebas/reporte/reporte.html).
# Necesita Go 1.24, Node 20, Python 3 con pytest + playwright + pillow y Google Chrome.
set -u
P="$(cd "$(dirname "$0")" && pwd)"; SRC="$(dirname "$P")"; R="$P/resultados"; mkdir -p "$R"
export TRADUCTOR_BIN="${TRADUCTOR_BIN:-/tmp/traductor-pruebas}"
(cd "$SRC" && go build -trimpath -o "$TRADUCTOR_BIN" .)
(cd "$SRC" && go test -count=1 -json . > "$R/go.json")
node --test --test-reporter=junit --test-reporter-destination="$R/js.xml" "$P/caja_blanca/js/core.test.mjs" > /dev/null
python3 -m pytest "$P/caja_gris" -q --junitxml="$R/api.xml"
python3 -m pytest "$P/caja_negra/playwright" -q --junitxml="$R/playwright.xml"
python3 "$P/reporte/generar_reporte.py" --resultados "$R"
