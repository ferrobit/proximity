# The "Internet" of a stand: an HTTP server that answers every request with the address of
# its client, so a check sees where the connection left (the exit point). Listens on every
# address of the container on the ports given as arguments (default 80 and 443). Started by
# stand_wan of scripts/stands/lib.sh.
import http.server
import socketserver
import sys
import threading


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    disable_nagle_algorithm = True

    def do_GET(self):
        body = (self.client_address[0] + "\n").encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, format, *arguments):
        pass


class Server(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True
    allow_reuse_address = True


ports = [int(port) for port in sys.argv[1:]] or [80, 443]
servers = [Server(("0.0.0.0", port), Handler) for port in ports]
for server in servers[1:]:
    threading.Thread(target=server.serve_forever, daemon=True).start()
servers[0].serve_forever()
