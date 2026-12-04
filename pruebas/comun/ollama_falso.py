"""Un «ollama serve» de mentira para probar el arranque en Linux: responde /api/version y
/api/tags en la dirección de OLLAMA_HOST y guarda su PID en OLLAMA_FALSO_PID para cerrarlo."""
import json, os
from http.server import BaseHTTPRequestHandler, HTTPServer

host, _, port = os.environ.get("OLLAMA_HOST", "127.0.0.1:11434").rpartition(":")


class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_GET(self):
        body = {"/api/version": {"version": "0.40.17"}, "/api/tags": {"models": []}}.get(self.path)
        b = json.dumps(body or {"error": "not found"}).encode()
        self.send_response(200 if body else 404)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)


if os.environ.get("OLLAMA_FALSO_PID"):
    open(os.environ["OLLAMA_FALSO_PID"], "w").write(str(os.getpid()))
HTTPServer((host or "127.0.0.1", int(port)), H).serve_forever()
