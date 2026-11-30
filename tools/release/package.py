#!/usr/bin/env python3
"""Packs a platform's release files into build/dist/.

    tools/release/package.py --platform windows-x64 --version 0.1.0

Expects the builds done:
  build/x64/lang/<lang>/          the game's texts (tools/decomp-agent/build.sh --x64)
  build/vr-viewer/                the programs (vr/viewer/build.sh, or
                                  build_unix.sh on Linux and macOS)
  build/launcher/                 the launcher (launcher/build.sh)

Makes in build/dist/:
  syndicate-vr-<v>-<platform>.zip           the game's programs, conf/,
                                            language/, fonts/
  syndicate-vr-launcher-<v>-<platform>.zip  the launcher
and a .sha256 next to each.

Platforms: windows-x64, linux-x64, linux-arm64, macos (an .app each for the
game and the launcher; the libraries copied in by build_unix.sh).
"""
import argparse
import hashlib
import os
import shutil
import stat
import sys
import zipfile

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
LANGS = ['eng', 'fre', 'ger', 'ita', 'pol', 'spa', 'swe']
# conf/ files that are the game's settings (the rest are build files)
CONF_SKIP = ('Makefile', 'wrappers', 'fnmap', 'char_encoding')


def copy_conf(dst):
    os.makedirs(dst, exist_ok=True)
    for n in sorted(os.listdir(os.path.join(REPO, 'conf'))):
        if n.startswith(CONF_SKIP):
            continue
        src = os.path.join(REPO, 'conf', n)
        if os.path.isdir(src):  # Tone_000: the MIDI instruments
            shutil.copytree(src, os.path.join(dst, n), dirs_exist_ok=True)
        else:
            shutil.copy2(src, os.path.join(dst, n))


def copy_language(dst):
    src = os.path.join(REPO, 'build', 'x64', 'lang')
    for lang in LANGS:
        d = os.path.join(src, lang)
        if not os.path.isdir(d):
            sys.exit(f'missing {d}: build the game first (tools/decomp-agent/build.sh --x64)')
        os.makedirs(os.path.join(dst, lang), exist_ok=True)
        for n in os.listdir(d):
            # alltext-[psz].idx/.wad and guitext.dat (not the build's
            # intermediate .idx.idx / .idx.wad)
            if n == 'guitext.dat' or (n.startswith('alltext-') and n.count('.') == 1):
                shutil.copy2(os.path.join(d, n), os.path.join(dst, lang, n))


def copy_fonts(dst):
    src = os.path.join(REPO, 'vr', 'viewer', 'fonts')
    os.makedirs(dst, exist_ok=True)
    for n in ('ShareTechMono-Regular.ttf', 'OFL.txt'):
        shutil.copy2(os.path.join(src, n), os.path.join(dst, n))


def need(path):
    if not os.path.exists(path):
        sys.exit(f'missing {path}')
    return path


def zip_dir(src, zip_path):
    """Zips src's content (its folder name as the zip's root if keep_root)."""
    if os.path.exists(zip_path):
        os.remove(zip_path)
    with zipfile.ZipFile(zip_path, 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for root, dirs, files in os.walk(src):
            dirs.sort()
            for n in sorted(files + [d for d in dirs if os.path.islink(os.path.join(root, d))]):
                p = os.path.join(root, n)
                rel = os.path.relpath(p, src).replace(os.sep, '/')
                info = zipfile.ZipInfo(rel)
                info.compress_type = zipfile.ZIP_DEFLATED
                st = os.lstat(p)
                if stat.S_ISLNK(st.st_mode):
                    info.external_attr = (stat.S_IFLNK | 0o777) << 16
                    z.writestr(info, os.readlink(p))
                    continue
                mode = 0o755 if (st.st_mode & 0o111 or n.endswith('.exe') or n.endswith('.dll')) else 0o644
                info.external_attr = (stat.S_IFREG | mode) << 16
                with open(p, 'rb') as f:
                    z.writestr(info, f.read())


def sha256(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for b in iter(lambda: f.read(1 << 20), b''):
            h.update(b)
    with open(path + '.sha256', 'w', newline='\n') as f:
        f.write(f'{h.hexdigest()}  {os.path.basename(path)}\n')
    return h.hexdigest()


def stage_game(platform, stage):
    viewer = os.path.join(REPO, 'build', 'vr-viewer')
    if platform == 'macos':
        # the programs in an .app (build_unix.sh made it, libraries in)
        app = need(os.path.join(viewer, 'SyndicateWars.app'))
        shutil.copytree(app, os.path.join(stage, 'SyndicateWars.app'), symlinks=True)
        res = os.path.join(stage, 'SyndicateWars.app', 'Contents', 'Resources')
        copy_conf(os.path.join(res, 'conf'))
        copy_language(os.path.join(res, 'language'))
        copy_fonts(os.path.join(res, 'fonts'))
        return
    if platform == 'windows-x64':
        progs = ['syndwars-hd.exe', 'syndwars-vr.exe', 'syndwars-vr-table.exe']
        for p in progs:
            shutil.copy2(need(os.path.join(viewer, p)), stage)
        for n in sorted(os.listdir(viewer)):
            if n.lower().endswith('.dll'):
                shutil.copy2(os.path.join(viewer, n), stage)
        tool = os.path.join(viewer, 'swars-music.exe')
    else:
        shutil.copy2(need(os.path.join(viewer, 'syndwars-hd')), stage)
        lib = os.path.join(viewer, 'lib')
        if os.path.isdir(lib):
            shutil.copytree(lib, os.path.join(stage, 'lib'), symlinks=True)
        tool = os.path.join(viewer, 'swars-music')
    if os.path.exists(tool):
        shutil.copy2(tool, stage)
    else:
        print(f'warning: {os.path.basename(tool)} not built: no music from GOG installs')
    copy_conf(os.path.join(stage, 'conf'))
    copy_language(os.path.join(stage, 'language'))
    copy_fonts(os.path.join(stage, 'fonts'))


def stage_launcher(platform, stage):
    src = os.path.join(REPO, 'build', 'launcher')
    if platform == 'macos':
        app = need(os.path.join(src, 'Syndicate Wars VR.app'))
        shutil.copytree(app, os.path.join(stage, os.path.basename(app)), symlinks=True)
    else:
        name = 'syndicate-vr-launcher' + ('.exe' if platform == 'windows-x64' else '')
        shutil.copy2(need(os.path.join(src, name)), stage)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--platform', required=True,
                    choices=['windows-x64', 'linux-x64', 'linux-arm64', 'macos'])
    ap.add_argument('--version', required=True)
    ap.add_argument('--no-launcher', action='store_true')
    a = ap.parse_args()
    dist = os.path.join(REPO, 'build', 'dist')
    os.makedirs(dist, exist_ok=True)
    stage_root = os.path.join(REPO, 'build', 'package')
    out = []
    parts = [('syndicate-vr', stage_game)]
    if not a.no_launcher:
        parts.append(('syndicate-vr-launcher', stage_launcher))
    for prefix, fn in parts:
        stage = os.path.join(stage_root, f'{prefix}-{a.version}-{a.platform}')
        shutil.rmtree(stage, ignore_errors=True)
        os.makedirs(stage)
        fn(a.platform, stage)
        z = os.path.join(dist, f'{prefix}-{a.version}-{a.platform}.zip')
        zip_dir(stage, z)
        out.append((z, sha256(z)))
    for z, h in out:
        print(f'{os.path.relpath(z, REPO)}  {os.path.getsize(z) / 1e6:.1f} MB  sha256 {h[:16]}...')


if __name__ == '__main__':
    main()
