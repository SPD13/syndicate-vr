# Releasing

The launcher (`docs/launcher.md`) installs and updates from the latest
**published** release of `SPD13/syndicate-vr`. A release carries:

| File | Content |
|---|---|
| `syndicate-vr-<v>-<platform>.zip` | The game's programs, `conf/`, `language/`, `fonts/` and `swars-music`, per platform (`windows-x64`, `linux-x64`, `linux-arm64`, `macos`) |
| `syndicate-vr-launcher-<v>-<platform>.zip` | The launcher |
| `syndicate-vr-hd-models.zip` | The HD models, copied from the release `hd-assets` |
| `manifest.json` | Each file's sha256 and size, the HD pack's version, and `min_launcher` (`tools/release/manifest.py`) |

## Making one

1. Tag and push: `git tag v0.1.0 && git push origin v0.1.0`.
2. `.github/workflows/release.yaml` builds every platform, the game and
   the launcher, and makes a **draft** release with the files and
   `manifest.json`. A failed macOS job doesn't stop the rest; the
   manifest then has no macOS entry.
3. Check the draft. Write its notes: the launcher shows them when it
   offers the update.
4. Publish it. From then on, launchers offer it.

Launchers replace themselves with each release's after the game. When a
release needs the new launcher to install it (the manifest's format, the
install folder's layout or the way files are installed changed), put
that release's version in `tools/release/min_launcher.txt` before
tagging: older launchers then replace themselves first, and install the
game with the new launcher. Empty means any launcher.

To build without releasing, go to **Actions > Release > Run workflow**
with a version: the files become the run's artifacts.

## The HD pack

The models come from the assets repository, which is private, so its pack
is made locally and kept in a release of its own named `hd-assets`. Each
game release copies it from there.

```
python tools/release/pack_hd_assets.py --assets ../assets3d --version 2 \
    --original "GOG=D:/GOG/Syndicate Wars/SWARS" --original "CD=E:/GAME"
gh release create hd-assets --prerelease --title "HD models" --notes "Copied into each release." \
    build/dist/syndicate-vr-hd-models.zip            # the first time
gh release upload hd-assets build/dist/syndicate-vr-hd-models.zip --clobber   # later ones
```

There is one pack, always named `syndicate-vr-hd-models.zip`; `--version`
goes into its `hd-readme.txt` ("HD pack 2"), and `manifest.py` reads it
from there. Give each new pack a higher version: launchers that have the
HD models update them when the version changes.

The pack is the models the viewer loads (`models/`, `effects/effects.json`)
as committed in the assets repository. Their pictures are made at most
1024 px and saved as JPEG, or PNG where they have see-through pixels:
1.4 GB becomes about 190 MB. `--max-size 2048` keeps more detail.

### The lock

The pack is locked to the original game's files (`launcher/hdlock`), so
only players who have the game can unpack it:

- **Encryption.** Its files are encrypted with AES-256-GCM, using a random
  key made at packing time and kept nowhere.
- **The lock.** `hd-lock.json` in the pack holds that key, encrypted with
  a key derived from four original files: `data/mspr-0.dat`,
  `data/mlpr-0.dat`, `qdata/s-proj.dat` and `qdata/z-proj.dat`. They are
  the same in the GOG version and on the CD, hold no text, and the fan
  expansion doesn't replace them. The derivation is HKDF-SHA256 over a
  salted SHA-256 of their contents, so the published checksums of the
  game's files (GOG's `hashdb`, redump) don't give it.
- **Unlocking.** The launcher reads the same files from the installed game
  data (or the original install) and unlocks the pack as it installs it.
  The game then loads plain files.
- **Versions.** Each `--original` adds a lock for a version of the game;
  folders with the same files share one. If a player's version isn't
  recognised (the launcher says so), add a lock made from that version's
  folder and publish the pack again.
- **Checking a pack.** `go run ./cmd/hdlock check -in build/dist/syndicate-vr-hd-models.zip -original DIR`,
  run from `launcher/`.

This proves the player has the files. It can't stop someone who has them
from sharing the key or the unpacked models.

## Testing locally

On Windows:

```
tools/decomp-agent/build.sh --x64 && vr/viewer/build.sh && launcher/build.sh 0.2.0
python tools/release/package.py --platform windows-x64 --version 0.2.0
python tools/release/manifest.py --version 0.2.0
python tools/release/fake_github.py --dist build/dist --tag v0.2.0 &
syndicate-vr-launcher --root /tmp/t --update-url http://127.0.0.1:8765 --install-from "D:\GOG\Syndicate Wars"
```

Linux and macOS use `vr/viewer/build_unix.sh` in place of `build.sh`.

## Notes

- **Linux:** the programs are built on Ubuntu 22.04. The libraries a
  system may lack are copied into `lib/` next to them.
- **Linux, known issue:** the game's own software renderer draws the
  world black there, so the flat game shows its panels over a black
  world. It is not yet investigated; the Windows build is fine.
- **macOS:** the game hasn't been built for macOS before, and the CI job
  is its first build. The apps are signed ad hoc only (see
  `docs/launcher.md` for opening them). Apple signing and notarisation
  can be added with an Apple developer certificate as repository secrets.
