# Cuts the Syndicate Wars logo out of the GOG manual's cover, onto
# transparency: red SYNDICATE (on the cover's white) and white WARS (on its
# picture). Writes logo_keyed.png. Needs PyMuPDF (pip install pymupdf).
#   python logo.py "D:/GOG/Syndicate Wars/Manual.pdf"
import sys
import numpy as np
import pymupdf
from PIL import Image, ImageFilter

doc = pymupdf.open(sys.argv[1])
xref = doc[0].get_images()[0][0]           # the cover: one picture, 837x1239
x = doc.extract_image(xref)
open("cover." + x["ext"], "wb").write(x["image"])
cover = Image.open("cover." + x["ext"]).convert("RGB")
crop = cover.crop((0, 560, 837, 930))       # the logo's band

im = np.asarray(crop).astype(float)
r, g, b = im[..., 0], im[..., 1], im[..., 2]
H, W = r.shape
A = np.zeros((H, W))
C = np.zeros((H, W, 3))
# SYNDICATE: red on white, above the picture's top edge (y 121)
a1 = np.clip((r - g - 25) / 110, 0, 1)
a1[121:] = 0
a1[:, 640:] = 0
A = np.maximum(A, a1)
C[a1 > 0] = [206, 38, 30]
# WARS: white on the dark picture
lum = im.mean(2)
a2 = np.clip((lum - 95) / 120, 0, 1)
m = np.zeros_like(a2)
m[121:200, 330:632] = 1
a2 *= m
C[a2 > a1] = [245, 245, 245]
A = np.maximum(A, a2)

img = Image.fromarray(np.dstack([C, A * 255]).astype(np.uint8), "RGBA")
bb = img.getbbox()
img = img.crop((bb[0] - 4, bb[1] - 4, bb[2] + 4, bb[3] + 4))
img = img.resize((img.width * 3, img.height * 3), Image.LANCZOS)
# smooth the JPEG's edges, then make them crisp again
al = img.getchannel("A").filter(ImageFilter.GaussianBlur(1.6))
al = al.point(lambda v: max(0, min(255, (v - 90) * 3)))
img.putalpha(al)
img.save("logo_keyed.png")
print("logo_keyed.png", img.size)
