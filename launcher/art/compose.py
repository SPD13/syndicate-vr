# Composes the launcher's banner: the game's city (upgraded look) behind,
# the rebuilt agents (Blender) on the right, the logo on the left.
import sys
from PIL import Image, ImageFilter, ImageEnhance, ImageDraw, ImageFont, ImageChops
import numpy as np

W, H = 1520, 520
out = sys.argv[1] if len(sys.argv) > 1 else "hero.jpg"

# --- background: the city, graded dark teal with a red glow on the right
city = Image.open("sky1.ppm").convert("RGB")       # 1280x800
city = city.crop((0, 300, 1280, 800))                # below the floating HUD
scale = W / city.width
city = city.resize((W, int(city.height * scale)), Image.LANCZOS)
top = max(0, city.height - H)
city = city.crop((0, top, W, top + H))
city = city.filter(ImageFilter.GaussianBlur(2.2))
a = np.asarray(city).astype(float) / 255
lum = a.mean(2, keepdims=True)
teal = np.array([0.30, 0.75, 0.95])
a = lum * teal * 1.25 + a * 0.25                     # tint to teal, keep a little colour
yy, xx = np.mgrid[0:H, 0:W]
xs, ys = xx / W, yy / H
red = np.exp(-(((xs - 0.80) / 0.28) ** 2 + ((ys - 0.65) / 0.55) ** 2))[..., None]
a = a + red * np.array([0.55, 0.06, 0.04]) * 0.55     # red haze behind the agents
sky = np.clip(1 - ys / 0.55, 0, 1)[..., None]
a = a * (1 - sky * 0.55) + np.array([0.02, 0.03, 0.06]) * sky * 0.55
vign = (1 - 0.65 * np.clip(((xs - 0.55) / 0.75) ** 2 + ((ys - 0.5) / 0.9) ** 2, 0, 1))[..., None]
a = a * vign
left = np.clip(1 - xs / 0.55, 0, 1)[..., None] ** 1.5   # darker on the left, for the logo
a = a * (1 - left * 0.6)
# scanlines, as on the game's screens
a = a * (1 - 0.10 * ((yy % 3) == 0))[..., None]
bg = Image.fromarray((np.clip(a, 0, 1) * 255).astype(np.uint8), "RGB").convert("RGBA")

# --- agents
ag = Image.open("agents.png").convert("RGBA").resize((W, H), Image.LANCZOS)
# a soft red glow around them
glow = Image.new("RGBA", (W, H), (255, 40, 20, 0))
glow.putalpha(ag.getchannel("A").filter(ImageFilter.GaussianBlur(18)).point(lambda v: int(v * 0.45)))
bg.alpha_composite(glow)
bg.alpha_composite(ag)

# --- logo, with a dark shadow so it reads over anything
logo = Image.open("logo_keyed.png").convert("RGBA")
lw = int(W * 0.47)
logo = logo.resize((lw, int(logo.height * lw / logo.width)), Image.LANCZOS)
lx, ly = 48, 70
sh = Image.new("RGBA", logo.size, (0, 0, 0, 0))
sh.putalpha(logo.getchannel("A").filter(ImageFilter.GaussianBlur(7)).point(lambda v: int(v * 0.9)))
bg.alpha_composite(sh, (lx + 4, ly + 6))
bg.alpha_composite(logo, (lx, ly))

# --- the badge: "VR + FLAT" like Privateer 2's "VR MOD"
def badge(text, x, y, fill=(255, 122, 26), edge=(255, 214, 170)):
    try:
        f = ImageFont.truetype("C:/Windows/Fonts/bahnschrift.ttf", 46)
        f.set_variation_by_name("Bold")
    except Exception:
        f = ImageFont.truetype("C:/Windows/Fonts/arialbd.ttf", 44)
    d0 = ImageDraw.Draw(bg)
    tb = d0.textbbox((0, 0), text, font=f)
    tw, th = tb[2] - tb[0], tb[3] - tb[1]
    bw, bh = tw + 56, th + 34
    b = Image.new("RGBA", (bw, bh), (0, 0, 0, 0))
    d = ImageDraw.Draw(b)
    d.rounded_rectangle((0, 0, bw - 1, bh - 1), radius=16, fill=edge)
    d.rounded_rectangle((3, 3, bw - 4, bh - 4), radius=13, fill=fill)
    # top sheen
    sheen = Image.new("RGBA", (bw, bh), (0, 0, 0, 0))
    ImageDraw.Draw(sheen).rounded_rectangle((5, 5, bw - 6, bh // 2), radius=11, fill=(255, 255, 255, 50))
    b.alpha_composite(sheen)
    d.text(((bw - tw) // 2 - tb[0] + 2, (bh - th) // 2 - tb[1] + 2), text, font=f, fill=(90, 30, 0, 160))
    d.text(((bw - tw) // 2 - tb[0], (bh - th) // 2 - tb[1]), text, font=f, fill=(255, 255, 255))
    s2 = Image.new("RGBA", (bw + 40, bh + 40), (0, 0, 0, 0))
    s2.paste(Image.new("RGBA", (bw, bh), (0, 0, 0, 150)), (20, 26))
    s2 = s2.filter(ImageFilter.GaussianBlur(9))
    bg.alpha_composite(s2, (x - 20, y - 20))
    bg.alpha_composite(b, (x, y))
    return bw, bh

lh = logo.height
badge("VR  +  HD", lx + int(lw * 0.06), ly + lh + 34)

# bottom fade into the launcher's background colour
fade = np.clip((yy - (H - 70)) / 70, 0, 1)[..., None]
arr = np.asarray(bg.convert("RGB")).astype(float)
arr = arr * (1 - fade) + np.array([11, 16, 24]) * fade
Image.fromarray(arr.astype(np.uint8)).save(out, quality=92)
print("wrote", out)
