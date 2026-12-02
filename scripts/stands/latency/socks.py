# SOCKS5 server of the stand "latency" without authentication: it waits the given number of
# milliseconds before it connects to the target, like a far proxy behind a slow line.
# Usage: python3 socks.py <port> <delay ms>
import socket
import struct
import sys
import threading
import time

delay = int(sys.argv[2]) / 1000


def pipe(source, target):
    try:
        while data := source.recv(65536):
            target.sendall(data)
    except OSError:
        pass
    finally:
        target.close()


def handle(client):
    client.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
    try:
        client.recv(262)
        client.sendall(b"\x05\x00")
        header = client.recv(4)
        if header[3] == 1:
            host = socket.inet_ntoa(client.recv(4))
        else:
            host = client.recv(client.recv(1)[0]).decode()
        port = struct.unpack(">H", client.recv(2))[0]
        time.sleep(delay)
        remote = socket.create_connection((host, port), timeout=5)
    except (OSError, IndexError):
        client.sendall(b"\x05\x05\x00\x01\x00\x00\x00\x00\x00\x00")
        client.close()
        return
    remote.settimeout(None)
    remote.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
    client.sendall(b"\x05\x00\x00\x01\x00\x00\x00\x00\x00\x00")
    threading.Thread(target=pipe, args=(remote, client), daemon=True).start()
    pipe(client, remote)


listener = socket.socket()
listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
listener.bind(("0.0.0.0", int(sys.argv[1])))
listener.listen(64)
while True:
    connection, _ = listener.accept()
    threading.Thread(target=handle, args=(connection,), daemon=True).start()
