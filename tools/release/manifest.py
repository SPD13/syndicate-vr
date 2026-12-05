#!/usr/bin/env python3
"""Writes build/dist/manifest.json from the release files in build/dist/.

    tools/release/manifest.py --version 0.1.0 [--min-launcher 0.1.0]

min_launcher, if not given, is tools/release/min_launcher.txt (empty: none):
an older launcher replaces itself before it installs this release.

The launcher (launcher/update.go) reads it from the release:
  {"version": "0.1.0", "min_launcher": "0.1.0",
   "game":     {"windows-x64": {"file": ..., "sha256": ..., "size": ...}, ...},
   "launcher": {"windows-x64": {...}, ...},
   "hd":       {"version": "1", "file": ..., "sha256": ..., "size": ...}}
The game and launcher files are those of --version
(syndicate-vr-<v>-<platform>.zip, syndicate-vr-launcher-<v>-<platform>.zip);
the HD pack is syndicate-vr-hd-models.zip there, its version read from its
hd-readme.txt ("(HD pack <version>)", written by pack_hd_assets.py).
"""
import argparse
import glob
import hashlib
import json
import os
import re
import zipfile

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
PLATFORMS = ['windows-x64', 'linux-x64', 'linux-arm64', 'macos']
HD_PACK = 'syndicate-vr-hd-models.zip'


def ref(path):
    sha = path + '.sha256'
    if os.path.exists(sha):
        digest = open(sha).read().split()[0]
    else:
        h = hashlib.sha256()
        with open(path, 'rb') as f:
            for b in iter(lambda: f.read(1 << 20), b''):
                h.update(b)
        digest = h.hexdigest()
    return {'file': os.path.basename(path), 'sha256': digest, 'size': os.path.getsize(path)}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--version', required=True)
    ap.add_argument('--min-launcher', default=None)
    ap.add_argument('--dist', default=os.path.join(REPO, 'build', 'dist'))
    a = ap.parse_args()
    if a.min_launcher is None:
        with open(os.path.join(REPO, 'tools', 'release', 'min_launcher.txt')) as f:
            a.min_launcher = f.read().strip()
    m = {'version': a.version, 'min_launcher': a.min_launcher, 'game': {}, 'launcher': {}}
    for p in PLATFORMS:
        g = os.path.join(a.dist, f'syndicate-vr-{a.version}-{p}.zip')
        if os.path.exists(g):
            m['game'][p] = ref(g)
        l = os.path.join(a.dist, f'syndicate-vr-launcher-{a.version}-{p}.zip')
        if os.path.exists(l):
            m['launcher'][p] = ref(l)
    z = os.path.join(a.dist, HD_PACK)
    if os.path.exists(z):
        with zipfile.ZipFile(z) as zf:
            readme = zf.read('hd-readme.txt').decode('utf-8')
        v = re.search(r'\(HD pack ([^)]+)\)', readme)
        if not v:
            raise SystemExit(f'{z}: no "(HD pack <version>)" in hd-readme.txt')
        m['hd'] = {'version': v.group(1), **ref(z)}
    if not m['game']:
        raise SystemExit(f'no game files of {a.version} in {a.dist}')
    out = os.path.join(a.dist, 'manifest.json')
    with open(out, 'w', newline='\n') as f:
        json.dump(m, f, indent=2)
        f.write('\n')
    print(f'{out}: game for {", ".join(m["game"])}; launcher for {", ".join(m["launcher"]) or "none"}; '
          f'HD {m["hd"]["version"] if "hd" in m else "none"}')


if __name__ == '__main__':
    main()
