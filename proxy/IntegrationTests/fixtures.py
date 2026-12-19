"""Ephemeral local-only origin and two loopback gateways, pinned to the test socket."""
import ipaddress

import secrets
import socket
import socketserver
import struct
import subprocess
import sys
import threading

host = str(ipaddress.IPv4Address(sys.argv[1]))
nonce = secrets.token_hex(16).encode()
if not ipaddress.ip_address(host).is_private or ipaddress.ip_address(host).is_loopback:
    raise ValueError("Use this Mac's private, non-loopback interface address")


class Service(socketserver.StreamRequestHandler):
    timeout = 4

    def handle(self):
        kind = self.server.kind
        if kind == b"DIRECT":
            if self.client_address[0] not in (host, "127.0.0.1"):
                return
        elif kind == b"SOCKS":
            if self.rfile.read(3) != b"\x05\x01\x00":
                return
            self.wfile.write(b"\x05\x00")
            cmd = self.rfile.read(4)
            if not cmd:
                return  # handshake test
            if cmd != b"\x05\x01\x00\x01" or self.rfile.read(6) != socket.inet_aton(host) + struct.pack(">H", target):
                return
            self.wfile.write(b"\x05\0\0\x01" + socket.inet_aton("127.0.0.1") + b"\0\0")
        else:
            start = self.rfile.readline(256)
            for _ in range(12):
                if self.rfile.readline(512) == b"\r\n":
                    break
            if start.startswith(b"OPTIONS * "):
                self.wfile.write(b"HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n")
                return
            if start != f"CONNECT {host}:{target} HTTP/1.1\r\n".encode():
                return
            self.wfile.write(b"HTTP/1.1 200 Connection Established\r\n\r\n")
        challenge = self.rfile.readline(128)
        if challenge != nonce + b"\n":
            return
        if kind == b"DIRECT":
            self.wfile.write(kind + b" " + challenge)
        else:
            with socket.create_connection((host, target), 3) as upstream:
                upstream.sendall(challenge)
                reply = upstream.makefile("rb").readline(128)
            if reply == b"DIRECT " + challenge:
                self.wfile.write(kind + b" " + challenge)


def listen(kind, address="127.0.0.1", port=0):
    server = socketserver.ThreadingTCPServer((address, port), Service)
    server.kind = kind
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server.server_address[1]


target = listen(b"DIRECT", host)
listen(b"DIRECT", port=target)
other = listen(b"DIRECT", host)
socks = listen(b"SOCKS")
http = listen(b"HTTP")
args = ["./runner", host, str(target), str(other), str(socks), str(http), nonce.decode()] + sys.argv[2:]
sys.exit(subprocess.call(args))
