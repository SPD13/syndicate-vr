# Releasing

The launcher (`docs/launcher.md`) installs and updates from the latest
**published** release of `SPD13/syndicate-vr`. A release carries:

| File | Content |
|---|---|
| `syndicate-vr-<v>-<platform>.zip` | The game's programs, `conf/`, `language/`, `fonts/` and `swars-music`, per platform (`windows-x64`, `linux-x64`, `linux-arm64`, `macos`) |
| `syndicate-vr-launcher-<v>-<platform>.zip` | The launcher |
| `syndicate-vr-hd-<n>.zip` | The HD models, copied from the release `hd-assets` |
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

To build without releasing, go to **Actions > Release > Run workflow**
with a version: the files become the run's artifacts.

## The HD pack

The models come from the assets repository, which is private, so its pack
is made locally and kept in a release of its own named `hd-assets`. Each
game release copies it from there.

```
python tools/release/pack_hd_assets.py --assets ../assets3d --version 2
gh release create hd-assets --prerelease --title "HD models" --notes "Copied into each release." \
    build/dist/syndicate-vr-hd-2.zip            # the first time
gh release upload hd-assets build/dist/syndicate-vr-hd-2.zip --clobber   # later ones
```

Remove the older `syndicate-vr-hd-*.zip` from `hd-assets`, since the
release workflow takes the highest version. Launchers that have the HD
models update them when the version changes.

The pack is the models the viewer loads (`models/`, `effects/effects.json`)
as committed in the assets repository. Their pictures are made at most
1024 px and saved as JPEG, or PNG where they have see-through pixels:
1.4 GB becomes about 190 MB. `--max-size 2048` keeps more detail.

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
