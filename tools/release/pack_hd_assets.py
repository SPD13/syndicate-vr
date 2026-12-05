#!/usr/bin/env python3
"""Packs the HD models (the upgraded look) for players: build/dist/syndicate-vr-hd-models.zip

    tools/release/pack_hd_assets.py --assets ../assets3d --version 1 \
        --original "GOG=D:/GOG/Syndicate Wars/SWARS" [--max-size 1024]

The pack is locked to the original game's files (--original, see
launcher/hdlock): its files are encrypted, and the launcher unlocks them
with the player's own copy of the game. Needs Go (go run ./cmd/hdlock).

Reads the assets repository (only reads it): the files the viewer loads,
models/ (the GLB models, models/scale.json) and effects/effects.json, as
committed there (git ls-files). Each GLB's embedded pictures are made at
most --max-size pixels wide and high and saved as JPEG (PNG when they have
see-through pixels), which stb_image in the viewer reads; the meshes,
skins and animations are kept as they are. Needs Pillow.
"""
import argparse
import hashlib
import io
import json
import os
import struct
import subprocess
import sys
import zipfile
from concurrent.futures import ProcessPoolExecutor

from PIL import Image

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))


def shrink_image(data, max_size, quality):
    """The picture smaller and re-encoded: (bytes, mime type)."""
    im = Image.open(io.BytesIO(data))
    im.load()
    alpha = im.mode in ('RGBA', 'LA') or (im.mode == 'P' and 'transparency' in im.info)
    if alpha:
        im = im.convert('RGBA')
        if im.getextrema()[3][0] == 255:  # all opaque after all
            alpha = False
    if not alpha:
        im = im.convert('RGB')
    if max(im.size) > max_size:
        scale = max_size / max(im.size)
        im = im.resize((max(1, round(im.width * scale)), max(1, round(im.height * scale))), Image.LANCZOS)
    out = io.BytesIO()
    if alpha:
        im.save(out, 'PNG', optimize=True)
        mime = 'image/png'
    else:
        im.save(out, 'JPEG', quality=quality, optimize=True, progressive=False)
        mime = 'image/jpeg'
    b = out.getvalue()
    if len(b) >= len(data):  # no gain: keep it
        return data, None
    return b, mime


def shrink_glb(data, max_size, quality):
    """A GLB with its embedded pictures shrunk (the binary chunk relaid)."""
    magic, version, _ = struct.unpack_from('<III', data, 0)
    if magic != 0x46546C67 or version != 2:
        return data
    jlen, jtype = struct.unpack_from('<II', data, 12)
    doc = json.loads(data[20:20 + jlen])
    pos = 20 + jlen
    bin_chunk = b''
    if pos < len(data):
        blen, btype = struct.unpack_from('<II', data, pos)
        bin_chunk = data[pos + 8:pos + 8 + blen]
    views = doc.get('bufferViews', [])
    images = doc.get('images', [])
    if not images or not views:
        return data
    by_view = {im['bufferView']: im for im in images if 'bufferView' in im}
    new_bin = bytearray()
    for i, v in enumerate(views):
        if v.get('buffer', 0) != 0:
            return data  # external buffers: leave the file alone
        start = v.get('byteOffset', 0)
        chunk = bytes(bin_chunk[start:start + v['byteLength']])
        if i in by_view:
            chunk, mime = shrink_image(chunk, max_size, quality)
            if mime:
                by_view[i]['mimeType'] = mime
        while len(new_bin) % 4:
            new_bin.append(0)
        v['byteOffset'] = len(new_bin)
        v['byteLength'] = len(chunk)
        new_bin += chunk
    while len(new_bin) % 4:
        new_bin.append(0)
    doc['buffers'][0]['byteLength'] = len(new_bin)
    j = json.dumps(doc, separators=(',', ':')).encode()
    while len(j) % 4:
        j += b' '
    total = 12 + 8 + len(j) + 8 + len(new_bin)
    return (struct.pack('<III', 0x46546C67, 2, total) + struct.pack('<II', len(j), 0x4E4F534A) + j +
            struct.pack('<II', len(new_bin), 0x004E4942) + bytes(new_bin))


def work(args):
    path, rel, max_size, quality = args
    with open(path, 'rb') as f:
        data = f.read()
    if rel.endswith('.glb'):
        try:
            data = shrink_glb(data, max_size, quality)
        except Exception as e:  # keep the original rather than lose the model
            print(f'warning: {rel} kept as it is: {e}', flush=True)
    return rel, data


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--assets', required=True, help='the assets repository')
    ap.add_argument('--version', required=True, help='the HD pack version (e.g. 1)')
    ap.add_argument('--max-size', type=int, default=1024)
    ap.add_argument('--quality', type=int, default=88)
    ap.add_argument('--out', default=os.path.join(REPO, 'build', 'dist'))
    ap.add_argument('--original', action='append', default=[],
                    help='[NAME=]DIR: a folder of the original game (GOG\'s SWARS, the CD\'s GAME) to lock the '
                    'pack to; repeat for versions whose files differ')
    ap.add_argument('--unlocked', action='store_true', help='no lock (tests only)')
    a = ap.parse_args()
    if not a.original and not a.unlocked:
        sys.exit('give --original DIR (the original game, to lock the pack to), or --unlocked')
    files = subprocess.run(['git', '-C', a.assets, 'ls-files', 'models', 'effects/effects.json'],
                           capture_output=True, text=True, check=True).stdout.split('\n')
    files = [f for f in files if f and (f.endswith('.glb') or f.endswith('.json'))]
    if not files:
        sys.exit('no models in ' + a.assets)
    os.makedirs(a.out, exist_ok=True)
    zpath = os.path.join(a.out, 'syndicate-vr-hd-models.zip')
    before = after = 0
    with zipfile.ZipFile(zpath + '.part', 'w', zipfile.ZIP_DEFLATED, compresslevel=6) as z, \
            ProcessPoolExecutor(max_workers=max(1, (os.cpu_count() or 2) - 2)) as ex:
        jobs = [(os.path.join(a.assets, f), f, a.max_size, a.quality) for f in files]
        for n, (rel, data) in enumerate(ex.map(work, jobs, chunksize=1), 1):
            before += os.path.getsize(os.path.join(a.assets, rel))
            after += len(data)
            # GLBs: pictures already compressed; stored
            z.writestr(zipfile.ZipInfo(rel, (2026, 1, 1, 0, 0, 0)), data,
                       zipfile.ZIP_STORED if rel.endswith('.glb') else zipfile.ZIP_DEFLATED)
            if n % 20 == 0 or n == len(jobs):
                print(f'{n}/{len(jobs)} files, {before / 1e6:.0f} MB -> {after / 1e6:.0f} MB', flush=True)
        # the pack's version is in this line (tools/release/manifest.py reads it);
        # it stays readable in a locked pack
        z.writestr('hd-readme.txt', 'Syndicate Wars VR: the upgraded look\'s models (HD pack '
                   f'{a.version}), installed by the launcher.\n')
    os.replace(zpath + '.part', zpath)
    if a.original:
        # locked to the original game's files (launcher/hdlock): the pack
        # opens only for players who have them
        cmd = ['go', 'run', './cmd/hdlock', 'seal', '-in', zpath]
        for o in a.original:
            cmd += ['-original', o]
        subprocess.run(cmd, cwd=os.path.join(REPO, 'launcher'), check=True)
    else:
        print('warning: not locked (--unlocked): anyone can unpack it')
    h = hashlib.sha256(open(zpath, 'rb').read()).hexdigest()
    with open(zpath + '.sha256', 'w', newline='\n') as f:
        f.write(f'{h}  {os.path.basename(zpath)}\n')
    print(f'{zpath}: {os.path.getsize(zpath) / 1e6:.0f} MB ({len(files)} files)')


if __name__ == '__main__':
    main()
