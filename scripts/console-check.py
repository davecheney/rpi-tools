#!/usr/bin/env python3
import sys, time, serial

def read_for(p, secs, stop=None):
    buf, end = b"", time.monotonic() + secs
    while time.monotonic() < end:
        buf += p.read(4096)
        if stop and stop in buf:
            break
    return buf

def reset(port):
    port.rts = False
    time.sleep(0.1)
    port.rts = True
    try:
        port.send_break(0.1)
    except OSError:
        pass  # The adapter does not support a break.

def boot_to_prompt(p, label):
    p.reset_input_buffer()
    t0 = time.monotonic()
    reset(p)
    print("--- waiting for U-Boot, power-cycle the board if it has no reset wire", flush=True)
    out = b""
    end = t0 + 60
    while time.monotonic() < end and b"U-Boot> " not in out:
        out += p.read(4096)
        if b"Hit any key" in out:
            p.write(b" ")
    print(f"--- {label}: {time.monotonic()-t0:.1f}s, banner={b'U-Boot 20' in out}, prompt={b'U-Boot> ' in out}")
    print(out.decode(errors="replace"))
    return b"U-Boot> " in out

p = serial.Serial(sys.argv[1], 115200, timeout=0.1)
idle = read_for(p, 3)
print(f"--- idle 3s before reset: {len(idle)} bytes")
print(idle.decode(errors="replace")[-500:])
ok1 = boot_to_prompt(p, "reset 1")
if ok1:
    p.write(b"version\r")
    out = read_for(p, 3, b"U-Boot> ")
    print("--- version:")
    print(out.decode(errors="replace"))
    print(f"--- echo seen: {b'version' in out}")
    ok2 = boot_to_prompt(p, "reset 2 from prompt")
