"""The trailer's music: 60 s of dark synth at 120 BPM, made from numpy only.

    python music.py OUT.wav

Sections (seconds): 0-4 intro (pad, boom), 4-23 models (bass, half-time
kick), 23-24 break (riser), 24-46 VR (full beat, arpeggio), 46-54 PC,
54-60 outro (boom, pad, fade).
"""
import sys
import wave

import numpy as np

SR = 44100
BPM = 120
BEAT = 60 / BPM
LEN = 60.0
N = int(SR * LEN)
rng = np.random.default_rng(7)
out = np.zeros((N, 2))


def note_hz(n):  # MIDI note
    return 440.0 * 2 ** ((n - 69) / 12)


def at(t):
    return int(t * SR)


def add(sig, t, pan=0.0, gain=1.0):
    i = at(t)
    if i >= N:
        return
    sig = sig[: N - i] * gain
    out[i:i + len(sig), 0] += sig * np.sqrt(0.5 * (1 - pan))
    out[i:i + len(sig), 1] += sig * np.sqrt(0.5 * (1 + pan))


def additive(hz, dur, harm=8, tilt=1.4, detune=0.0):
    t = np.arange(int(dur * SR)) / SR
    s = np.zeros_like(t)
    for k in range(1, harm + 1):
        f = hz * k
        if f > 9000:
            break
        s += np.sin(2 * np.pi * f * (1 + detune) * t + k) / k ** tilt
    return s


def env(n, a, d, s=1.0, r=0.05):
    """attack, decay to s, release at the end (seconds)"""
    e = np.ones(n) * s
    na, nd, nr = int(a * SR), int(d * SR), int(r * SR)
    na = max(1, min(na, n))
    e[:na] = np.linspace(0, 1, na)
    nd = min(nd, n - na)
    if nd > 0:
        e[na:na + nd] = np.linspace(1, s, nd)
    nr = min(nr, n)
    e[n - nr:] *= np.linspace(1, 0, nr)
    return e


def smooth(x, k):
    return np.convolve(x, np.ones(k) / k, mode='same')


# chords, one per bar (2 s): A minor, F, D minor, E
CHORDS = [[57, 60, 64], [53, 57, 60], [50, 53, 57], [52, 56, 59]]
ROOTS = [45, 41, 38, 40]


def chord(bar):
    return CHORDS[bar % 4], ROOTS[bar % 4]


# --- pad: the whole piece, soft, detuned
for bar in range(30):
    notes, _ = chord(bar)
    t0 = bar * 2.0
    for n in notes:
        for det, pan in ((-0.004, -0.6), (0.004, 0.6)):
            s = additive(note_hz(n), 2.3, harm=10, tilt=1.6, detune=det)
            s *= env(len(s), 0.5, 0.3, 0.8, 0.6)
            g = 0.05 if t0 < 54 else 0.07
            add(s, t0, pan, g)

# --- bass: eighths, from 4 s to 54 s
for bar in range(2, 27):
    _, root = chord(bar)
    for e8 in range(8):
        t = bar * 2.0 + e8 * BEAT / 2
        if 23.0 <= t < 24.0:
            continue
        n = root - 12 + (12 if e8 in (3, 7) else 0)
        s = additive(note_hz(n), 0.24, harm=9, tilt=1.2)
        s *= env(len(s), 0.004, 0.18, 0.25, 0.04)
        add(s, t, 0.0, 0.32)

# --- drums
def kick():
    n = int(0.45 * SR)
    t = np.arange(n) / SR
    f = 45 + 95 * np.exp(-t * 28)
    ph = 2 * np.pi * np.cumsum(f) / SR
    return np.sin(ph) * np.exp(-t * 7) + 0.3 * np.sin(ph * 2) * np.exp(-t * 30)


def snare():
    n = int(0.3 * SR)
    t = np.arange(n) / SR
    no = rng.standard_normal(n)
    no = no - smooth(no, 6)
    return (no * 0.6 + 0.4 * np.sin(2 * np.pi * 190 * t)) * np.exp(-t * 16)


def hat(open_=False):
    n = int((0.2 if open_ else 0.06) * SR)
    t = np.arange(n) / SR
    no = rng.standard_normal(n)
    no = no - smooth(no, 3)
    return no * np.exp(-t * (14 if open_ else 70))


K, S = kick(), snare()
for b in range(int(LEN / BEAT)):
    t = b * BEAT
    if 4.0 <= t < 23.0:  # half time
        if b % 4 == 0:
            add(K, t, 0, 0.75)
        if b % 4 == 2:
            add(S, t, 0.1, 0.32)
    elif 24.0 <= t < 54.0:
        add(K, t, 0, 0.8)
        if b % 2 == 1:
            add(S, t, 0.1, 0.4)
        add(hat(), t + BEAT / 2, 0.35, 0.18)
        add(hat(), t, -0.35, 0.09)
        if b % 8 == 7:
            add(hat(True), t + BEAT / 2, 0.4, 0.15)

# --- arpeggio in the VR and PC sections, with a delay
arp = np.zeros((N, 2))
for bar in range(12, 27):
    notes, _ = chord(bar)
    seq = [notes[0] + 12, notes[1] + 12, notes[2] + 12, notes[1] + 24]
    for s16 in range(16):
        t = bar * 2.0 + s16 * BEAT / 4
        n = seq[s16 % 4]
        s = additive(note_hz(n), 0.16, harm=6, tilt=1.0)
        s *= env(len(s), 0.002, 0.1, 0.1, 0.03)
        i = at(t)
        m = min(len(s), N - i)
        arp[i:i + m, 0] += s[:m] * 0.07
        arp[i:i + m, 1] += s[:m] * 0.07
d = int(BEAT * 0.75 * SR)
for k in range(1, 4):
    g = 0.45 ** k
    arp[d * k:, 0 if k % 2 else 1] += arp[:-d * k, 0] * g
out += arp


# --- impacts and risers
def boom(dur=3.0):
    n = int(dur * SR)
    t = np.arange(n) / SR
    f = 32 + 60 * np.exp(-t * 6)
    s = np.sin(2 * np.pi * np.cumsum(f) / SR) * np.exp(-t * 1.3)
    no = smooth(rng.standard_normal(n), 40) * np.exp(-t * 4) * 3
    return s + no


def riser(dur):
    n = int(dur * SR)
    t = np.arange(n) / SR
    no = rng.standard_normal(n)
    no = no - smooth(no, 8)
    return no * (t / dur) ** 2.5


for t in (0.0, 24.0, 54.0):
    add(boom(), t, 0, 0.9)
for t in (4.0, 46.0):
    add(boom(1.5), t, 0, 0.45)
add(riser(1.0), 23.0, 0, 0.35)
add(riser(2.0), 2.0, 0, 0.15)
add(riser(2.0), 52.0, 0, 0.25)

# fade out, gentle saturation, normalise
fade = np.ones(N)
nf = at(3.0)
fade[-nf:] = np.linspace(1, 0, nf) ** 1.5
out *= fade[:, None]
out[: at(0.05)] *= np.linspace(0, 1, at(0.05))[:, None]
out = np.tanh(out * 1.6) / np.tanh(1.6)
out /= np.max(np.abs(out)) / 0.89
pcm = (out * 32767).astype('<i2')
with wave.open(sys.argv[1], 'wb') as w:
    w.setnchannels(2)
    w.setsampwidth(2)
    w.setframerate(SR)
    w.writeframes(pcm.tobytes())
print('wrote', sys.argv[1], LEN, 's')
