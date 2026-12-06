# The trailer

A 60-second trailer: the HD models, the VR table, the flat game with
both looks. Everything is made here, with no video tool but Blender (5.0):

| Script | What it does |
|---|---|
| `turntable.py` | Blender: one character of `assets3d` playing one clip, the camera orbiting |
| `tojpg.py` | A recording's TGA frames to JPEG (`--fps 30`: spreads a real-time recording on a regular rate) |
| `music.py` | The music, synthesised with numpy (60 s, 120 BPM) |
| `title.py` | The title: the poster's face and chrome lettering, a chrome "VR" in Bitstream's Orbit-B BT (`ORBITBN.TTF`, a Windows font). The launcher's banner uses them too (`launcher/art/poster.py`) |
| `compose.py` | Every frame of the trailer: the shots, captions, the gallery, the title and end cards |
| `encode.py` | Blender: the frames and the music into an MP4 (H.264, AAC) |

Work in a folder `T` (outside the repository: about 2 GB while working),
with `rec/` for the recordings. From `build/vr-viewer` (after
`vr/viewer/build.sh`), with `SWARS_GAMEDATA` set to the game data. The
VR shots come from the table program (the desktop window shows what the
headset would, the table in a room); `--record` plays them on a fixed
clock, so they are smooth whatever the machine.

```
V="--desktop --mission 0,1 --look upgraded --no-fog --no-desktop-frame --window 1920x1080"
./syndwars-vr-table.exe $V --zoom 4500 --orbit-ground --orbit 1.95 0.9 1.05 --orbit-spin 0.06 --record T/rec/v1 30 8 13
./syndwars-vr-table.exe $V --zoom 1300 --orbit-ground --orbit 0.6 0.38 0.42 --orbit-spin 0.14 --record T/rec/v2 30 6 15
./syndwars-vr-table.exe $V --zoom 1800 --orbit-ground --orbit 2.2 0.55 0.5 --orbit-spin 0.05 \
    --key ] 15.2 --press 960 200 16 2 3.5 --record T/rec/v3 30 6 15.5
./syndwars-vr-table.exe $V --table-only --zoom 6000 --orbit 0.9 0.75 1.35 --orbit-spin 0.12 --record T/rec/v4 30 7 18
./syndwars-vr-table.exe $V --zoom 4000 --orbit-ground --orbit 0.6 0.95 1.1 --orbit-spin 0.06 --key G 16.5 --record T/rec/f1 30 6 15
./syndwars-hd.exe --mission 0,1 --look upgraded --window 1920x1080 --key F7 18 --key F7 21.5 --record T/rec/h1 30 10 14
python tojpg.py T/rec/v1          # (v2, v3, v4, f1 the same)
python tojpg.py T/rec/h1 --fps 30
```

The models (`A` = `assets3d/models`; arguments: clip, weapon, frames,
start and end angle in degrees, output, size, distance factor):

```
blender -b --factory-startup --python turntable.py -- A/agent/agent_armed.glb rifle_walk minigun 120 -45 15 T/rec/m1
blender -b --factory-startup --python turntable.py -- A/agent/agent_armed.glb rifle_shoot minigun 90 60 35 T/rec/m2 1920 1080 0.85
blender -b --factory-startup --python turntable.py -- A/zealot/zealot3_cape_armed.glb walk none 120 35 -40 T/rec/m3
blender -b --factory-startup --python turntable.py -- A/police/police_armed.glb pistol_walk uzi 45 -35 -15 T/rec/g_police
blender -b --factory-startup --python turntable.py -- A/mercenary/mercenary_armed.glb rifle_aim minigun 45 25 5 T/rec/g_mercenary
blender -b --factory-startup --python turntable.py -- A/high_priest/high_priest_cape.glb walk none 45 -30 -10 T/rec/g_high_priest
# and each of scientist briefcase_m shady_m leth_jackt_m punk_m punk_f white_brun_f whit_blond_f:
blender -b --factory-startup --python turntable.py -- A/<c>/<c>_armed.glb walk none 40 -32 -14 T/rec/g_<c>
```

Then:

```
python music.py T/music.wav
python compose.py T <repository> <assets3d> 0 900      # in two halves, about a minute each
python compose.py T <repository> <assets3d> 900 1800
blender -b --factory-startup --python encode.py -- T/out T/music.wav T/syndicate-vr-trailer.mp4
```

`f1` starts without the fog (`$V` has `--no-fog`) and G switches it on
at 16.5 s.

`compose.py` holds the shot list (times, captions); it uses Windows'
Segoe UI and Orbit-B BT fonts and the viewer's Share Tech Mono. The title
and end cards need `T/poster.jpg`, the Syndicate Wars poster (1000 x
1500, the title lettering at the top; not in the repository: it is EA's
artwork). `title.py` cuts the lettering out by its brightness, so another
picture needs its crop boxes adjusted.

Finding a shot: record at full rate (30) for a fraction of a second and
look at the frame; at a low rate the camera's glides go slower (a frame's
time step is capped at 0.1 s). In the table program, button 1 of
`--click` walks the selected agent and button 2 (`--press`) fires; `]`
draws the next weapon. `--center` doesn't hold yet (the table moves away
from it): use `--orbit-ground`, the table following the agents.
