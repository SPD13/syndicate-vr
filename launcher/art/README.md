# The launcher's artwork

`launcher/assets/` holds what the launcher shows. It is laid out as the
Privateer 2 VR launcher's: the game's logo on the left, a picture on the
right. The banner shares its look with the trailer (`tools/trailer/`).

| File | Content |
|---|---|
| `hero.jpg` (1520 x 520) | The banner: the Syndicate Wars poster's chrome "SYNDICATE WARS" lettering with a chrome "VR" beside "WARS" and "+ HD MODELS" under it, and the poster's chrome face on the right. The window crops its top and bottom (more the wider it is), so the lettering stays in the middle |
| `icon.png`, `icon.ico` | One agent close up, with the game's red "S" emblem. Used for the window, the Windows program and the macOS app (`build.sh`) |
| `emblem.png` | The "S" emblem alone |

## Making them again

**The banner**: `python poster.py POSTER.jpg ../assets/hero.jpg`.
POSTER.jpg is the Syndicate Wars poster (1000 x 1500, the lettering at
the top; it is EA's artwork, not in the repository). The lettering is cut
out by `tools/trailer/title.py`; "VR" and "+ HD MODELS" are drawn in
Bitstream's Orbit-B BT (`C:/Windows/Fonts/ORBITBN.TTF`), whose look is
close to the poster's lettering. The font file itself can't be shipped
(commercial), only pictures drawn with it.

The icon, and the older banner (the manual's logo and four rebuilt agents
over the city, `compose.py`), are made as below. The scripts are run from
a working folder; their intermediate files go there.

1. **The logo**, from the GOG manual's cover (needs `pip install pymupdf`):

   `python logo.py "D:/GOG/Syndicate Wars/Manual.pdf"` gives `logo_keyed.png`.

2. **The city**: a picture of mission 1,2 with the upgraded look, from
   the table viewer:

   ```
   build/vr-viewer/syndwars-vr-table.exe --data ../gamedata --assets ../assets3d --look upgraded \
       --mission 1,2 --no-fog --zoom 12000 --orbit 2.4 0.22 1.5 --screenshot sky1.ppm 14
   ```

3. **The agents**, rendered in Blender (5.0). The assets repository is only
   read.

   ```
   blender -b --factory-startup --python agents.py -- agents.png 1520 520
   blender -b --factory-startup --python portrait.py -- portrait.png 1024 1024
   ```

4. **The banner and the icon**:

   - `python compose.py hero.jpg` uses `sky1.ppm`, `agents.png` and `logo_keyed.png`.
   - `python icon.py` uses `sky1.ppm` and `portrait.png`, and writes
     `icon.png`, `icon.ico`, `favicon.png` and `emblem.png`.

   Copy the results into `launcher/assets/`.

The logo and the "S" emblem are the original game's. The emblem is
redrawn: a red disc with a white S, on a black ring with crossed bars.
