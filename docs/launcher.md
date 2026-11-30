# The launcher

`syndicate-vr-launcher` (Windows, Linux, macOS) installs the game from the
original Syndicate Wars, plays it in VR or flat, keeps it up to date from
the project's GitHub releases, and turns in-game snapshots into bug reports.
Its source is in `launcher/` (Go, with the Fyne toolkit).

## Installing

Download the launcher for your system from the
[releases](https://github.com/SPD13/syndicate-vr/releases) and start it.

- **Windows:** `syndicate-vr-launcher.exe`.
- **Linux:** `syndicate-vr-launcher`. It needs OpenGL and X11 or
  XWayland, which desktops have.
- **macOS:** `Syndicate Wars VR.app`. The builds aren't signed by Apple
  yet. The first time, right-click the app and choose **Open**, then
  **Open** again. If macOS still refuses, run
  `xattr -dr com.apple.quarantine "Syndicate Wars VR.app"` in Terminal.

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
5. optionally downloads the **HD models** (the upgraded look, about
   200 MB). They can also be added later in **Game files**.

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
| `snapshots/` | The in-game snapshots |
| `logs/` | One log per game run |

## Playing

**Play in VR** (Windows, with SteamVR, Meta Quest Link or another OpenXR
runtime) or **Play Flat**. Choose the starting look: classic, or upgraded
(needs the HD models). **Extra options** go to the game (see
`docs/vr-viewer-options.md`).

In the game:

| Key or control | Action |
|---|---|
| **F7** | Switches the look |
| **Print Screen** | Saves a snapshot for a bug report |
| Centring button held for a second (in VR) | Saves a snapshot for a bug report |

If the game stops with an error, the launcher offers to make a report from
its logs.

## Reporting a bug

The **Snapshots** tab lists the snapshots, newest first, with the picture
and what the game was doing.

| Button | Action |
|---|---|
| **Report on GitHub** | Saves the snapshot as a zip in your Downloads folder and opens a new GitHub issue, already filled in with the versions, your system and the mission. It then shows the zip: drag it into the issue's text box, describe what happened, and submit. You need a GitHub account. |
| **Save zip...** | Saves the zip where you choose, to send it another way. |
| **Delete** | Removes the snapshot. |

A snapshot contains:

- the pictures of the desktop window, the game's own frame and, in VR,
  both eyes;
- `state.json`: the game's and launcher's versions, your OS, GPU and VR
  runtime, the options, and the mission's state (turn, map, objective,
  camera, the agents);
- the world's data at that turn;
- the game's last log lines.

Your home folder's name is written `~` in it.

## Updates

At start, at most once a day, and with **About > Check for updates**, the
launcher asks GitHub for the latest release. If it's newer, it offers it,
with its notes:

- the game is downloaded and checked;
- the previous version is kept, and **About** can go back to it;
- the HD models are updated if they changed;
- then the launcher replaces itself and restarts.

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
