# Stub resolver of the stand "dns", like systemd-resolved on 127.0.0.53 of a desktop host.
#   python3 stub.py <listen address> <upstream address>
# Answers UDP queries on port 53 of the listen address by asking the upstream over UDP from
# the network of the host, so the upstream query is captured like that of systemd-resolved.
# Log line: "stub <bytes of the answer> from=<client>" or "stub failed from=<client>: <error>".
import socket
import sys
import threading

listen, upstream = sys.argv[1], sys.argv[2]


def forward(server, packet, client):
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
            sock.settimeout(5)
            sock.sendto(packet, (upstream, 53))
            reply = sock.recv(4096)
        server.sendto(reply, client)
        print(f"stub {len(reply)} from={client[0]}", flush=True)
    except OSError as error:
        print(f"stub failed from={client[0]}: {error}", flush=True)


server = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
server.bind((listen, 53))
while True:
    packet, client = server.recvfrom(4096)
    threading.Thread(target=forward, args=(server, packet, client), daemon=True).start()
