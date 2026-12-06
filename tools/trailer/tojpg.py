"""Converts a recording's TGA frames to JPEG (and deletes the TGAs).
With times.txt from a real-time recording (syndwars-hd) and --fps, the
frames are spread on a regular rate: frame k of the output is the
recorded frame nearest to k/fps.

    python tojpg.py DIR [--fps 30]
"""
import os
import sys
from PIL import Image

d = sys.argv[1]
fps = float(sys.argv[sys.argv.index('--fps') + 1]) if '--fps' in sys.argv else 0
out = os.path.join(d, 'jpg')
os.makedirs(out, exist_ok=True)
names = sorted(f for f in os.listdir(d) if f.endswith('.tga'))
if fps:
    times = {}
    for line in open(os.path.join(d, 'times.txt')):
        n, t = line.split()
        times[int(n)] = float(t)
    have = sorted(n for n in times if os.path.exists(os.path.join(d, 'f%05d.tga' % n)))
    end = times[have[-1]]
    k, j = 0, 0
    cache = {}
    while k / fps <= end:
        t = k / fps
        while j + 1 < len(have) and abs(times[have[j + 1]] - t) <= abs(times[have[j]] - t):
            j += 1
        n = have[j]
        if n not in cache:
            cache.clear()
            cache[n] = Image.open(os.path.join(d, 'f%05d.tga' % n)).convert('RGB')
        cache[n].save(os.path.join(out, 'f%05d.jpg' % k), quality=92)
        k += 1
    for n in have:
        os.remove(os.path.join(d, 'f%05d.tga' % n))
    print(d, len(have), 'recorded ->', k, 'frames at', fps)
else:
    for f in names:
        p = os.path.join(d, f)
        Image.open(p).convert('RGB').save(os.path.join(out, f[:-4] + '.jpg'), quality=92)
        os.remove(p)
    print(d, len(names), 'frames')
