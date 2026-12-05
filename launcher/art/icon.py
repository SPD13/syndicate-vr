# The launcher's icon: the rebuilt agent close up, over the city, with the
# game's red "S" emblem in the corner. Writes icon.png (512) and favicon (64).
from PIL import Image, ImageDraw, ImageFilter, ImageFont
import numpy as np

S = 1024
# background: the city, graded like the banner
city = Image.open("sky1.ppm").convert("RGB").crop((420, 330, 1100, 800)).resize((S, S), Image.LANCZOS)
city = city.filter(ImageFilter.GaussianBlur(5))
a = np.asarray(city).astype(float) / 255
lum = a.mean(2, keepdims=True)
a = lum * np.array([0.30, 0.75, 0.95]) * 1.1 + a * 0.2
yy, xx = np.mgrid[0:S, 0:S] / S
red = np.exp(-(((xx - 0.62) / 0.4) ** 2 + ((yy - 0.45) / 0.45) ** 2))[..., None]
a = a * 0.75 + red * np.array([0.6, 0.07, 0.05]) * 0.7
bg = Image.fromarray((np.clip(a, 0, 1) * 255).astype(np.uint8)).convert("RGBA")

ag = Image.open("portrait.png").convert("RGBA").crop((90, 210, 790, 910)).resize((S, S), Image.LANCZOS)
glow = Image.new("RGBA", (S, S), (255, 40, 20, 0))
glow.putalpha(ag.getchannel("A").filter(ImageFilter.GaussianBlur(24)).point(lambda v: int(v * 0.5)))
bg.alpha_composite(glow)
bg.alpha_composite(ag)

# the emblem: a red disc with a white S, on a black ring and crossed bars
def emblem(size):
    e = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(e)
    c = size / 2
    bar = size * 0.17
    for ang in (45, 135):
        t = np.radians(ang)
        dx, dy = np.cos(t) * size * 0.48, np.sin(t) * size * 0.48
        nx, ny = -np.sin(t) * bar / 2, np.cos(t) * bar / 2
        d.polygon([(c - dx + nx, c - dy + ny), (c + dx + nx, c + dy + ny),
                   (c + dx - nx, c + dy - ny), (c - dx - nx, c - dy - ny)], fill=(14, 14, 16, 255))
    r1, r2 = size * 0.40, size * 0.33
    d.ellipse((c - r1, c - r1, c + r1, c + r1), fill=(14, 14, 16, 255))
    d.ellipse((c - r2, c - r2, c + r2, c + r2), fill=(206, 38, 30, 255))
    f = ImageFont.truetype("C:/Windows/Fonts/georgiab.ttf", int(size * 0.52))
    tb = d.textbbox((0, 0), "S", font=f)
    d.text((c - (tb[0] + tb[2]) / 2, c - (tb[1] + tb[3]) / 2), "S", font=f, fill=(245, 245, 245, 255),
           stroke_width=max(1, size // 90), stroke_fill=(14, 14, 16, 255))
    return e

em = emblem(330)
sh = Image.new("RGBA", em.size, (0, 0, 0, 0))
sh.putalpha(em.getchannel("A").filter(ImageFilter.GaussianBlur(12)).point(lambda v: int(v * 0.8)))
bg.alpha_composite(sh, (S - 330 - 30, S - 330 - 22))
bg.alpha_composite(em, (S - 330 - 40, S - 330 - 40))

# rounded square, as Privateer 2's
mask = Image.new("L", (S, S), 0)
ImageDraw.Draw(mask).rounded_rectangle((0, 0, S - 1, S - 1), radius=S // 9, fill=255)
bg.putalpha(mask)
bg.resize((512, 512), Image.LANCZOS).save("icon.png")
bg.resize((256, 256), Image.LANCZOS).save("icon256.png")
bg.resize((64, 64), Image.LANCZOS).save("favicon.png")
emblem(512).save("emblem.png")
bg.resize((256, 256), Image.LANCZOS).save("icon.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])
print("ok")
