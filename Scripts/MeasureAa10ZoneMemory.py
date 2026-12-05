"""Read-only Windows ZoneHost memory map, residency and process counters.

Does not trim, read page contents, or modify target memory. Requires 64-bit Python.
The maps and residency counters are sequential observations, not an atomic dump.
"""
import argparse
import ctypes as C
from ctypes import wintypes as W
from collections import defaultdict
from datetime import datetime, timezone
import json
import os
from pathlib import Path


class MemoryInfo(C.Structure):
    _fields_ = [("base", C.c_void_p), ("allocation_base", C.c_void_p),
                ("allocation_protect", W.DWORD), ("partition", W.WORD),
                ("size", C.c_size_t), ("state", W.DWORD),
                ("protect", W.DWORD), ("kind", W.DWORD)]


class Counters(C.Structure):
    _fields_ = [("cb", W.DWORD), ("page_faults", W.DWORD)] + [
        (name, C.c_size_t) for name in (
            "peak_working_set", "working_set", "peak_paged_pool", "paged_pool",
            "peak_nonpaged_pool", "nonpaged_pool", "pagefile", "peak_pagefile", "private_commit")]


class WorkingPage(C.Structure):
    _fields_ = [("address", C.c_void_p), ("flags", C.c_size_t)]


def snapshot(process_id):
    if os.name != "nt" or C.sizeof(C.c_void_p) != 8:
        raise RuntimeError("Use 64-bit Python on Windows")
    assert C.sizeof(MemoryInfo) == 48
    assert C.sizeof(Counters) == 80
    assert C.sizeof(WorkingPage) == 16
    kernel, psapi = C.WinDLL("kernel32", use_last_error=True), C.WinDLL("psapi", use_last_error=True)
    kernel.OpenProcess.argtypes = [W.DWORD, W.BOOL, W.DWORD]
    kernel.OpenProcess.restype = W.HANDLE
    kernel.CloseHandle.argtypes = [W.HANDLE]
    kernel.VirtualQueryEx.argtypes = [W.HANDLE, C.c_void_p, C.POINTER(MemoryInfo), C.c_size_t]
    kernel.VirtualQueryEx.restype = C.c_size_t
    kernel.QueryFullProcessImageNameW.argtypes = [W.HANDLE, W.DWORD, W.LPWSTR, C.POINTER(W.DWORD)]
    kernel.GetExitCodeProcess.argtypes = [W.HANDLE, C.POINTER(W.DWORD)]
    psapi.GetProcessMemoryInfo.argtypes = [W.HANDLE, C.POINTER(Counters), W.DWORD]
    psapi.QueryWorkingSetEx.argtypes = [W.HANDLE, C.c_void_p, W.DWORD]
    psapi.GetMappedFileNameW.argtypes = [W.HANDLE, C.c_void_p, W.LPWSTR, W.DWORD]
    process = kernel.OpenProcess(0x400 | 0x10, False, process_id)
    if not process:
        raise C.WinError(C.get_last_error())
    try:
        executable, size = C.create_unicode_buffer(32768), W.DWORD(32768)
        if not kernel.QueryFullProcessImageNameW(process, 0, executable, C.byref(size)):
            raise C.WinError(C.get_last_error())
        if Path(executable.value).name.lower() != "aaemu.zonehost.exe":
            raise ValueError("Target must be AAEmu.ZoneHost.exe")
        counter = Counters(); counter.cb = C.sizeof(counter)
        if not psapi.GetProcessMemoryInfo(process, C.byref(counter), C.sizeof(counter)):
            raise C.WinError(C.get_last_error())
        totals = defaultdict(lambda: defaultdict(int))
        allocations = {}
        names = {0x20000: "private", 0x40000: "mapped", 0x1000000: "image"}
        cursor = 0
        while cursor < 0x7FFFFFFFFFFF:
            item = MemoryInfo()
            if not kernel.VirtualQueryEx(process, cursor, C.byref(item), C.sizeof(item)):
                break
            next_cursor = int(item.base or 0) + item.size
            if next_cursor <= cursor:
                raise RuntimeError("Non-advancing virtual memory map")
            cursor = next_cursor
            if item.state not in (0x1000, 0x2000):
                continue
            kind = names.get(item.kind, hex(item.kind))
            base = int(item.allocation_base or 0)
            allocation = allocations.setdefault(base, {"base": hex(base), "kind": kind,
                "committed_bytes": 0, "reserved_bytes": 0, "resident_bytes": 0,
                "resident_private_bytes": 0, "region_count": 0})
            allocation["region_count"] += 1
            field = "committed_bytes" if item.state == 0x1000 else "reserved_bytes"
            allocation[field] += item.size
            totals[kind][field] += item.size
            if kind in ("image", "mapped") and "file" not in allocation:
                file_name = C.create_unicode_buffer(32768)
                if psapi.GetMappedFileNameW(process, item.base, file_name, len(file_name)):
                    allocation["file"] = file_name.value
            if item.state != 0x1000:
                continue
            for first in range(int(item.base or 0), next_cursor, 4096 * 4096):
                count = min(4096, (next_cursor-first)//4096)
                pages = (WorkingPage * count)()
                for index in range(count): pages[index].address = first + index * 4096
                if not psapi.QueryWorkingSetEx(process, pages, C.sizeof(pages)):
                    raise C.WinError(C.get_last_error())
                resident = sum(bool(page.flags & 1) for page in pages) * 4096
                private = sum(bool(page.flags & 1) and not bool(page.flags & (1 << 15)) for page in pages) * 4096
                allocation["resident_bytes"] += resident
                allocation["resident_private_bytes"] += private
                totals[kind]["resident_bytes"] += resident
                totals[kind]["resident_private_bytes"] += private
        exit_code = W.DWORD()
        if not kernel.GetExitCodeProcess(process, C.byref(exit_code)) or exit_code.value != 259:
            raise RuntimeError("Target exited during memory observation; discard incomplete snapshot")
        return {"captured_at_utc": datetime.now(timezone.utc).isoformat(), "pid": process_id,
                "executable": executable.value, "page_bytes": 4096,
                "process_counters": {key: getattr(counter, key) for key, _ in Counters._fields_ if key != "cb"},
                "by_type": {key: dict(value) for key, value in totals.items()},
                "allocations": sorted(allocations.values(), key=lambda row: row["committed_bytes"], reverse=True),
                "limitations": ["Sequential non-atomic observation; does not identify individual heap objects.",
                                "Private committed memory is not equivalent to resident RAM.",
                                "MEM_MAPPED/MEM_IMAGE may contain private copy-on-write pages."]}
    finally:
        kernel.CloseHandle(process)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--pid", type=int, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    result = snapshot(args.pid)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2)+"\n", encoding="utf-8")
    print(json.dumps({key: result[key] for key in ("pid", "process_counters", "by_type")}))


if __name__ == "__main__":
    main()
