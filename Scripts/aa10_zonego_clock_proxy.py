"""Private test driver: replace ONLY WZ game-clock input, never World state.

Normal worker builds do not contain this driver. All NPC/Join/heartbeat frames
are relayed unchanged to the actual isolated World. One session, no player ports.
"""
from __future__ import annotations

import asyncio
import collections
import ipaddress
import json
import math
from pathlib import Path
import struct
import sys


def frame(opcode, body):
    if not 0 <= opcode <= 65535 or len(body) > 65533:
        raise ValueError("invalid frame")
    return struct.pack("<HH", len(body)+2, opcode)+body


def rewrite(opcode, body, hour):
    if not math.isfinite(hour) or not 0 <= hour <= 24:
        raise ValueError("invalid controlled hour")
    if opcode == 0x54:
        if len(body) != 4 or not all(math.isfinite(x) for x in struct.unpack("<f", body)):
            raise ValueError("invalid original simple clock")
        return struct.pack("<f", hour)
    if opcode == 0x55:
        if len(body) != 16 or not all(math.isfinite(x) for x in struct.unpack("<4f", body)):
            raise ValueError("invalid original detailed clock")
        return struct.pack("<4f", hour, 0, 0, 24)
    return body


async def read(reader):
    header = await reader.readexactly(2)
    n = struct.unpack("<H", header)[0]
    if n < 2:
        raise ValueError("invalid frame length")
    payload = await reader.readexactly(n)
    return struct.unpack("<H", payload[:2])[0], payload[2:]


def log(value):
    print(json.dumps(value, separators=(",", ":")), flush=True)


async def run(address):
    ip = ipaddress.ip_address(address)
    if ip not in ipaddress.ip_network("10.217.179.0/24"):
        raise ValueError("driver is restricted to the owned private World subnet")
    control = Path("/control")
    occupied = False

    async def session(reader, writer):
        nonlocal occupied
        if occupied:
            writer.close()
            await writer.wait_closed()
            return
        occupied = True
        upstream = None
        tasks = []
        counts = collections.Counter()
        phase, hour = 0, 6.
        lock = asyncio.Lock()
        seeded = asyncio.Event()
        try:
            world_reader, upstream = await asyncio.open_connection(str(ip), 1240)

            async def send(opcode, body):
                async with lock:
                    writer.write(frame(opcode, body))
                    await writer.drain()

            async def world_to_go():
                while True:
                    opcode, body = await read(world_reader)
                    modified = rewrite(opcode, body, hour)
                    if opcode in (0x54, 0x55):
                        log({"kind": "clock_replaced", "phase": phase, "opcode": opcode, "original_hex": body.hex(), "controlled_hex": modified.hex()})
                    await send(opcode, modified)
                    if opcode == 0x85:
                        seeded.set()

            async def go_to_world():
                while True:
                    opcode, body = await read(reader)
                    if opcode not in (0, 2, 3, 0x3c):
                        raise ValueError("unexpected worker capability in temporal proof")
                    counts[opcode] += 1
                    upstream.write(frame(opcode, body))
                    await upstream.drain()

            async def inject():
                nonlocal phase, hour
                await seeded.wait()
                while True:
                    path = control / "phase.json"
                    if path.exists():
                        state = json.loads(path.read_text())
                        if state["phase"] > phase:
                            if state["phase"] != phase+1:
                                raise ValueError("phase skipped")
                            phase, hour = state["phase"], state["hour"]
                            body = rewrite(0x55, struct.pack("<4f", 0, 0, 0, 24), hour)
                            await send(0x55, body)
                            log({"kind": "controlled_clock_injected", "phase": phase, "hour": hour, "body_hex": body.hex()})
                            (control / "phase-ack.json").write_text(json.dumps({"phase": phase, "hour": hour})+"\n")
                    await asyncio.sleep(.05)

            tasks = [asyncio.create_task(world_to_go()), asyncio.create_task(go_to_world()), asyncio.create_task(inject())]
            done, _ = await asyncio.wait(tasks, return_when=asyncio.FIRST_COMPLETED)
            for task in done:
                task.result()
        except (asyncio.IncompleteReadError, ConnectionError):
            log({"kind": "session_closed", "worker_opcodes": dict(counts), "phase": phase})
        except Exception as error:
            log({"kind": "driver_error", "type": type(error).__name__, "message": str(error)})
        finally:
            for task in tasks:
                task.cancel()
            await asyncio.gather(*tasks, return_exceptions=True)
            if upstream is not None:
                upstream.close()
                await upstream.wait_closed()
            writer.close()
            await writer.wait_closed()
            occupied = False

    server = await asyncio.start_server(session, "0.0.0.0", 1240)
    (control / "ready").write_text("clock-only-controlled-driver\n")
    log({"kind": "ready", "controlled_clock": True, "world_clock_mutated": False})
    async with server:
        await server.serve_forever()


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("pass exact private World IPv4 address")
    asyncio.run(run(sys.argv[1]))
