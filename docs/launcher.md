# The launcher

`syndicate-vr-launcher` (Windows, Linux, macOS) installs the game from the
original Syndicate Wars, plays it in VR or on the PC (flat, the upgraded
or the classic look), keeps it up to date from the project's GitHub releases,
and turns in-game snapshots into bug reports. Its source is in `launcher/`
(Go, with the Fyne toolkit); its artwork, and how it was made, in
`launcher/assets/` and `launcher/art/`.

## Installing

Download the launcher for your system from the
[releases](https://github.com/SPD13/syndicate-vr/releases) and start it.

- **Windows:** `syndicate-vr-launcher.exe`.
- **Linux:** `syndicate-vr-launcher`. It needs OpenGL and X11 or
  XWayland, which desktops have.
- **macOS:** `Syndicate Wars.app`. The builds aren't signed by Apple
  yet. The first time, right-click the app and choose **Open**, then
  **Open** again. If macOS still refuses, run
  `xattr -dr com.apple.quarantine "Syndicate Wars.app"` in Terminal.

At its first start, the launcher looks for the original game:

| Where | Found by |
|---|---|
| GOG (Windows) | GOG's registry entry for Syndicate Wars, and its usual folders |
| GOG through Heroic, Lutris or Wine (Linux) | Heroic's list of installed games, `~/Games`, `~/GOG Games`, Wine prefixes |
| GOG (macOS) | `/Applications/Syndicate Wars.app` |
| The DOS CD, or a copy of it | Choose its folder (the one with `GAME` inside) |
| An installed Syndicate Wars Fan Expansion | Its registry entry, or choose its folder |

If it isn't found, choose the folder with **Choose folder...**: GOG's folder
(the one with `SWARS` inside), or the CD's. The launcher then:

1. downloads the game's programs (the latest release);
2. copies the original files (the original install isn't changed);
3. downloads the fan expansion's level, graphics and sound packages,
   checking each one;
4. converts the music from GOG's CD image (`game.gog`) to OGG. From a
   CD folder, music can't be read: copy `track_1.ogg` to `track_3.ogg`
   into `gamedata/music` yourself;
5. downloads the **HD models** for the upgraded look, the default (about
   200 MB; ticked at first). They can also be added later under **Game**.
   They are locked to the original game: the launcher unlocks them with
   your copy's files, so they need the original game files installed
   first.

Everything goes into one folder. A failed or cancelled install leaves the
previous one as it was.

| System | Install folder |
|---|---|
| Windows | `%LOCALAPPDATA%\SyndicateVR` |
| Linux | `~/.local/share/syndicate-vr` |
| macOS | `~/Library/Application Support/SyndicateVR` |

The folder contains:

| Item | Content |
|---|---|
| `gamedata/` | The game's data |
| `versions/<v>/` | The game's programs; the previous version is kept |
| `hd/` | The HD models |
| `snapshots/` | The in-game snapshots, one folder per game played |
| `logs/` | One log per game run, and the launcher's own (`launcher.log`) |

## The window

One page, under the banner:

| Part | What it does |
|---|---|
| **Play** | **Play in VR** (Windows, with SteamVR, Meta Quest Link or another OpenXR runtime; greyed out without one) or **Play on the PC** (the flat game in a window). Choose the starting look: upgraded (the default; needs the HD models), or classic. **Extra options for the game** go to the game (see `docs/vr-viewer-options.md`). |
| **Game** | The installed version, the latest release, the HD models and the original game. **Update**, **Install** or **Remove HD models**, **Reinstall game files**, **Open install folder**, and **Go back** to the version kept before the last update. |
| **Report a bug** | The snapshots, by game, to make a bug report (below). |

The footer links to this guide, the bug report, the launcher's log and
the project's page.

In the game:

| Key or control | Action |
|---|---|
| **F7** | Switches the look |
| **Print Screen** | Saves a snapshot for a bug report |
| Centring button held for a second (in VR) | Saves a snapshot for a bug report |

When the game ends, the launcher says how many snapshots were saved in it.
If the game stops with an error, the launcher offers to make a report from
its logs.

## Reporting a bug

**Report a bug** shows the snapshots as pictures, grouped by the game
they were taken in ("Game of Thu 4 Dec, 16:30 (VR)"), newest first. Each
picture shows the time, the map and turn (or "menus", or "crash"), and the
size. Click one to pick it; the newest is picked at first.

| Button | Action |
|---|---|
| **Report on GitHub** | Saves the picked snapshot as a zip in your Downloads folder and opens a new GitHub issue, already filled in with the versions, your system and the mission. It then shows the zip: drag it into the issue's text box, describe what happened, and submit. You need a GitHub account. With no snapshot, it opens an empty bug report. |
| **Save bug report (.zip)** | Saves the zip in Downloads only, to send it another way. |
| **Show files** | Opens the snapshot's folder. |
| **Delete** (under a picture) | Removes that snapshot. |
| **Delete all snapshots...** | Removes them all. Zips already saved stay. |

A zip above GitHub's 25 MB limit gets a warning: share it through a file
sharing service and paste its link in the issue. The list follows new
snapshots when you come back to the launcher.

A snapshot contains:

- the pictures of the desktop window, the game's own frame and, in VR,
  both eyes;
- `state.json`: the game's and launcher's versions, your OS, GPU and VR
  runtime, the options, and the mission's state (turn, map, objective,
  camera, the agents);
- the world's data at that turn;
- the game's last log lines.

The zip adds `system.txt` (the launcher's, game's and HD models'
versions, your system, the OpenXR runtime, the original game's kind and
language, the options) and the launcher's log.

Your home folder's name is written `~` in it.

## Updates

At start, at most once a day, and with **About > Check for updates**, the
launcher asks GitHub for the latest release. If it's newer, it offers it,
with its notes:

- the game is downloaded and checked;
- the previous version is kept, and **About** can go back to it;
- the HD models are updated if they changed;
- then the launcher replaces itself and restarts.

A release can need a newer launcher than the player's (`min_launcher` in
its manifest, see `docs/releasing.md`). Then the launcher replaces itself
first and restarts with `--continue-update`, and the new one installs the
rest without asking again. A first install from an old launcher does the
same, and the new launcher shows the install page again. If the release
has no launcher for the system, the launcher says to download the new one.

## Without the window

For scripts and tests:

```
syndicate-vr-launcher --install-from "D:\GOG\Syndicate Wars" [--lang eng] [--no-music]
syndicate-vr-launcher --update
syndicate-vr-launcher --play flat --game-args "--mission 0,1"
```

| Option | Effect |
|---|---|
| `--root DIR` | Another install folder, with its settings kept in it |
| `--local-build DIR` | Installs a build folder (e.g. `build/vr-viewer` with `conf/` and `language/`, or `build/package/...`) as version `local` |
| `--update-url URL` | Uses another server in place of GitHub's API (`tools/release/fake_github.py`, for tests) |
| `--continue-update` | Set by the launcher itself when it restarts after replacing itself for a release that needs it: it carries on with that release, and doesn't replace itself again |
