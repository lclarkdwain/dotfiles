#!/usr/bin/env python3
# Synthesises the shell's event sounds into this folder: python3 make.py
import math
import random
import struct
import wave
from pathlib import Path

RATE = 44100
here = Path(__file__).resolve().parent


def write(name, samples):
    peak = max(1e-9, max(abs(s) for s in samples))
    with wave.open(str(here / f"{name}.wav"), "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(RATE)
        w.writeframes(b"".join(struct.pack("<h", int(s / peak * 0.6 * 32767)) for s in samples))


def env(i, n, attack=0.005, release=0.04):
    t, d = i / RATE, n / RATE
    return min(1.0, t / attack) * min(1.0, (d - t) / release)


def tone(freqs, seconds, shape=lambda p: math.sin(p), attack=0.005, release=0.04):
    """A tone gliding through freqs, as a list of (start fraction, hz)."""
    n = int(seconds * RATE)
    out, phase = [], 0.0
    for i in range(n):
        f = freqs[0][1]
        for start, hz in freqs:
            if i / n >= start:
                f = hz
        phase += 2 * math.pi * f / RATE
        out.append(shape(phase) * env(i, n, attack, release))
    return out


def soft_square(p):
    return math.tanh(3 * math.sin(p))


random.seed(7)

# shutter: a bright noise click, then a softer second blade
n = int(0.09 * RATE)
low = 0.0
shutter = []
for i in range(n):
    low += 0.35 * (random.uniform(-1, 1) - low)
    blade = 1.0 if i < 0.012 * RATE else (0.55 if 0.045 * RATE < i < 0.06 * RATE else 0.0)
    shutter.append(low * blade * math.exp(-i / (0.03 * RATE)))
write("shutter", shutter)

# recording: two-note chirps, rising to start and falling to stop
write("rec-start", tone([(0, 660), (0.5, 990)], 0.18, soft_square))
write("rec-stop", tone([(0, 990), (0.5, 660)], 0.18, soft_square))

# alert: two sharp, slightly detuned beeps
beep = [a + 0.5 * b for a, b in zip(tone([(0, 1320)], 0.09, soft_square), tone([(0, 1335)], 0.09))]
write("alert", beep + [0.0] * int(0.05 * RATE) + beep)

# armed: a low saw buzz that stutters, like a failing tube
saw = tone([(0, 110)], 0.26, lambda p: (p / math.pi) % 2 - 1, release=0.06)
write("armed", [s * (0.35 if 0.08 < i / RATE < 0.11 or 0.16 < i / RATE < 0.18 else 1.0) for i, s in enumerate(saw)])
