#!/usr/bin/env python3
"""Send one synthetic TCP event twice and show UDP gap recovery on loopback."""
import json
import os
import socket
import struct
import time
import urllib.request
import uuid
from pathlib import Path

API = "http://127.0.0.1:8080/api/v1/network"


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


def tcp():
    dataset = Path(__file__).resolve().parents[1] / "datasets" / "demo-transactions.json"
    tx = json.loads(dataset.read_bytes())[0]
    tx["id"] = "net-demo-" + uuid.uuid4().hex
    envelope = {"transaction": tx, "token": os.environ.get("FG_TCP_TOKEN", "")}
    body = json.dumps(envelope).encode()
    with socket.create_connection(("127.0.0.1", 9090), timeout=3) as peer, peer.makefile("rb") as inbound:
        for expected in ("accepted", "duplicate"):
            peer.sendall(struct.pack(">I", len(body)) + body)
            length, = struct.unpack(">I", inbound.read(4))
            reply = json.loads(inbound.read(length))
            print("TCP acknowledgement", reply)
            if reply["status"] != expected:
                raise RuntimeError("Unexpected TCP acknowledgement")


def udp():
    baseline = stats()
    stream = "net-demo-" + uuid.uuid4().hex
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as peer:
        def send(sequence):
            body = json.dumps({"stream": stream, "sequence": sequence, "healthy": True})
            peer.sendto(body.encode(), ("127.0.0.1", 9091))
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
    tcp()
    udp()
