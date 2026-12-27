"""Answers the page. Only Stevedore95 can reach the socket, so there is no login to write."""
import http.server
import json
import os
import socketserver
import subprocess
import urllib.parse


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        query = urllib.parse.parse_qs(urllib.parse.urlparse(self.path).query)
        path = query.get("path", ["/"])[0]
        if not os.path.isabs(path) or not os.path.isdir(path):
            return self.answer(400, {"error": path + " isn't a folder"})
        out = subprocess.run(["du", "-xk", "--max-depth=1", "--", path], capture_output=True, text=True).stdout
        rows = [line.split("\t", 1) for line in out.splitlines()]
        rows = [{"path": p, "size": int(k) * 1024} for k, p in rows if p != path]
        self.answer(200, {"user": self.headers["X-Stevedore95-User"], "folders": sorted(rows, key=lambda r: -r["size"])[:100]})

    def answer(self, status, value):
        body = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def address_string(self):
        return "page"


class Server(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True


Server(os.environ["SOCKET"], Handler).serve_forever()
