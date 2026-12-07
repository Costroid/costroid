# Serves /mirror over https on port 443 with the certificate in /tls, as a
# mirror of Costroid's releases. It logs each request as one line of JSON, its
# path and its status, and nothing else.
import functools
import http.server
import json
import ssl
import sys


class Handler(http.server.SimpleHTTPRequestHandler):
    def log_request(self, code="-", size="-"):
        sys.stderr.write(json.dumps({"path": self.path, "status": int(code)}) + "\n")
        sys.stderr.flush()

    def log_message(self, format, *args):
        return


server = http.server.ThreadingHTTPServer(("", 443), functools.partial(Handler, directory="/mirror"))
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("/tls/tls.crt", "/tls/tls.key")
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
