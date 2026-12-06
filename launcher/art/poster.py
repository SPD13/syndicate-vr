"""The banner from the Syndicate Wars poster: its chrome lettering and face.

    python poster.py POSTER.jpg hero.jpg

POSTER.jpg is the 1000 x 1500 poster (the title lettering at the top); the
lettering is cut out with tools/trailer/title.py, as for the trailer's title.
"""
import os
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFont

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'tools', 'trailer'))
import title  # noqa: E402

W, H = 1520, 520
BG = (6, 9, 14)

logo, _ = title.load_poster(sys.argv[1])
poster = Image.open(sys.argv[1]).convert('RGB')
im = Image.new('RGB', (W, H), BG)

# the face on the right, eyes to chin, fading into the dark on the left
face = poster.crop((60, 400, 1000, 1180))
fh = H
fw = int(face.width * fh / face.height)
face = face.resize((fw, fh), Image.LANCZOS)
m = np.clip(np.arange(fw) / (fw * 0.5), 0, 1) ** 1.5
m = np.repeat(m[None, :], fh, 0)
im.paste(face, (W - fw + 30, 0), Image.fromarray((m * 255).astype(np.uint8)))

# the lettering with VR beside WARS, inside the band the window always shows
vr = title.chrome_text('VR', 160)
block = title.logo_block(logo, vr, 700)[0]
x0, y0 = 70, (H - block.height - 50) // 2
im.paste(block.convert('RGB'), (x0, y0), block.getchannel('A'))

# "+ HD" under it, in the same lettering's font
f = ImageFont.truetype(title.ORB, 40)
d = ImageDraw.Draw(im)
y = y0 + block.height + 4
d.text((x0 + 6, y), '+  HD MODELS', font=f, fill=(80, 210, 240))
im.save(sys.argv[2], quality=92)
print('wrote', sys.argv[2])
