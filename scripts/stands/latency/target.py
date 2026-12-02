# Web server of the stand "latency": HTTP on 8080, HTTPS on 8443 (certificate and key are the
# arguments). /delay/<ms> answers after a pause, /bytes/<count> sends a body of that size,
# anything else answers "hello". Nagle is off, so small answers are not held back.
import http.server
import ssl
import sys
import threading
import time


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    disable_nagle_algorithm = True

    def do_GET(self):
        parts = self.path.strip("/").split("/")
        number = int(parts[1]) if len(parts) > 1 and parts[1].isdigit() else 0
        if parts[0] == "delay":
            time.sleep(number / 1000)
        body = b"x" * number if parts[0] == "bytes" else b"hello"
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *arguments):
        pass


def serve(port, secure):
    server = http.server.ThreadingHTTPServer(("0.0.0.0", port), Handler)
    if secure:
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(sys.argv[1], sys.argv[2])
        server.socket = context.wrap_socket(server.socket, server_side=True)
    server.serve_forever()


threading.Thread(target=serve, args=(8080, False), daemon=True).start()
serve(8443, True)
