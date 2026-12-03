#!/usr/bin/env python3
"""Send synthetic framed transactions and optionally show UDP gap recovery."""
import argparse
from datetime import datetime, timedelta, timezone
import json
import os
import socket
import struct
import time
import urllib.request
import uuid
from pathlib import Path

API = "http://" + os.environ.get("FG_HTTP_ADDR", "127.0.0.1:8080") + "/api/v1/network"
HOST = "127.0.0.1"


def stats():
    request = urllib.request.Request(API)
    if token := os.environ.get("FG_API_TOKEN"):
        request.add_header("Authorization", "Bearer " + token)
    with urllib.request.urlopen(request, timeout=3) as response:
        return json.load(response)


def wait_for(predicate):
    deadline = time.monotonic() + 3
    while time.monotonic() < deadline:
        sample = stats()
        if predicate(sample):
            return sample
        time.sleep(0.05)
    raise RuntimeError("Expected telemetry change was not observed")


def framed(transaction):
    envelope = {"transaction": transaction, "token": os.environ.get("FG_TCP_TOKEN", "")}
    body = json.dumps(envelope, separators=(",", ":")).encode()
    return struct.pack(">I", len(body)) + body


def tcp(cycle):
    dataset = Path(__file__).resolve().parents[1] / "datasets" / "demo-transactions.json"
    tx = json.loads(dataset.read_bytes())[0]
    key = uuid.uuid4().hex[:12]
    port = int(os.environ.get("FG_TCP_ADDR", "127.0.0.1:9090").rsplit(":", 1)[-1])
    start = datetime.now(timezone.utc) - timedelta(seconds=3)
    if cycle:
        rows = [
            dict(tx, id=f"net-{key}-{i}", sender=sender, receiver=receiver,
                 timestamp=(start + timedelta(seconds=i)).isoformat(), currency="USD",
                 amount_minor=92000 - i * 1000, type="transfer", status="settled")
            for i, (sender, receiver) in enumerate(
                [("NET-DEMO-A", "NET-DEMO-B"), ("NET-DEMO-B", "NET-DEMO-C"), ("NET-DEMO-C", "NET-DEMO-A")]
            )
        ]
    else:
        rows = [dict(tx, id=f"net-{key}-0")]

    def submit(peer, inbound, row, expected):
        peer.sendall(framed(row))
        header = inbound.read(4)
        if len(header) != 4:
            raise RuntimeError("Connection closed before an acknowledgement was received")
        length, = struct.unpack(">I", header)
        if not 1 <= length <= 8192:
            raise RuntimeError("Invalid acknowledgement length")
        reply = json.loads(inbound.read(length))
        print("TCP application ACK", reply)
        if reply["status"] != expected or reply["id"] != row["id"]:
            raise RuntimeError("Unexpected TCP acknowledgement")

    with socket.create_connection((HOST, port), timeout=4) as peer, peer.makefile("rb") as inbound:
        for row in rows:
            submit(peer, inbound, row, "accepted")

    # Resend the same data on a new connection, as a client would after losing an ACK.
    with socket.create_connection((HOST, port), timeout=4) as peer, peer.makefile("rb") as inbound:
        submit(peer, inbound, rows[0], "duplicate")
        if cycle:
            submit(peer, inbound, dict(rows[0], id=f"net-{key}-bad", amount_minor=0), "rejected")
            print("Open account NET-DEMO-A, or trace NET-DEMO-A → NET-DEMO-C in Graph Explorer.")


def udp():
    baseline = stats()
    stream = "net-demo-" + uuid.uuid4().hex
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as peer:
        def send(sequence):
            body = json.dumps({"stream": stream, "sequence": sequence, "healthy": True})
            port = int(os.environ.get("FG_UDP_ADDR", "127.0.0.1:9091").rsplit(":", 1)[-1])
            peer.sendto(body.encode(), (HOST, port))
        send(1)
        send(3)
        gap = wait_for(lambda sample: sample["udp_missing"] > baseline["udp_missing"])
        print("UDP missing sequences after sending 1, 3:", gap["udp_missing"])
        send(2)
        recovery = wait_for(lambda sample: sample["udp_missing"] == baseline["udp_missing"] and
                            sample["udp_out_of_order"] > baseline["udp_out_of_order"])
        print("UDP recovered gap:", recovery["udp_missing"], "missing;",
              recovery["udp_out_of_order"], "out of order")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cycle", action="store_true", help="send a three-transfer loop, a replay and an invalid transfer")
    parser.add_argument("--tcp-only", action="store_true", help="omit the UDP sequence demo")
    args = parser.parse_args()
    tcp(args.cycle)
    if not args.tcp_only:
        udp()
