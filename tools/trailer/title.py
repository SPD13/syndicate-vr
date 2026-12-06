"""The title artwork: the poster's face and its chrome lettering, a chrome "VR"."""
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

W, H = 1920, 1080
ORB = 'C:/Windows/Fonts/ORBITBN.TTF'


def load_poster(path):
    p = Image.open(path).convert('RGB')
    # the lettering: bright chrome over a dark ground, kept by its brightness
    lg = p.crop((40, 80, 960, 349))
    a = np.asarray(lg.convert('L')).astype(np.float32)
    rgb = np.asarray(lg).astype(np.float32)
    sat = rgb.max(2) - rgb.min(2)
    alpha = np.clip((a - 70) / 70, 0, 1)
    # the face behind WARS is blue: drop the saturated mid-tones
    alpha *= np.clip(1.2 - (sat - 60) / 90, 0, 1) ** 0.5 * (a > 95) + alpha * (a <= 95) * 0
    alpha = np.clip(alpha + np.clip((a - 150) / 40, 0, 1), 0, 1)
    logo = lg.convert('RGBA')
    logo.putalpha(Image.fromarray((alpha * 255).astype(np.uint8)).filter(ImageFilter.GaussianBlur(0.6)))
    logo = logo.crop(logo.getbbox())
    face = p.crop((0, 380, 1000, 1500))
    return logo, face


def chrome_text(text, size, tracking=0.08):
    f = ImageFont.truetype(ORB, size)
    widths = [f.getbbox(c)[2] for c in text]
    gap = int(size * tracking)
    w = sum(widths) + gap * (len(text) - 1) + 40
    h = int(size * 1.3)
    mask = Image.new('L', (w, h))
    d = ImageDraw.Draw(mask)
    x = 20
    for c, cw in zip(text, widths):
        d.text((x, 10), c, font=f, fill=255)
        x += cw + gap
    bb = mask.getbbox()
    y = np.linspace(0, 1, h)[:, None]
    t = np.clip((y - bb[1] / h) / ((bb[3] - bb[1]) / h), 0, 1)
    # chrome: light sky top, a bright band, dark horizon, light floor
    stops = [(0.0, (225, 245, 255)), (0.38, (150, 205, 230)), (0.47, (250, 255, 255)),
             (0.53, (40, 70, 90)), (0.75, (120, 175, 200)), (1.0, (210, 240, 255))]
    col = np.zeros((h, 3))
    for (t0, c0), (t1, c1) in zip(stops, stops[1:]):
        m = ((t >= t0) & (t <= t1))[:, 0]
        k = ((t[m] - t0) / (t1 - t0))
        col[m] = np.array(c0) * (1 - k) + np.array(c1) * k
    fill = Image.fromarray(np.repeat(col[:, None, :], w, 1).astype(np.uint8))
    edge = mask.filter(ImageFilter.MaxFilter(5))
    out = Image.new('RGBA', (w, h), (0, 0, 0, 0))
    out.paste((10, 30, 40, 255), (0, 0), edge)
    out.paste(fill, (0, 0), mask)
    glow = Image.new('RGBA', (w, h), (80, 210, 240, 0))
    glow.putalpha(mask.filter(ImageFilter.GaussianBlur(18)).point(lambda v: v * 0.5))
    bb = edge.getbbox()
    pad = 40
    return Image.alpha_composite(glow, out).crop((max(0, bb[0] - pad), max(0, bb[1] - pad), min(w, bb[2] + pad), min(h, bb[3] + pad)))


def logo_block(logo, vr, lw=980):
    """the poster's lettering with VR beside WARS, bottoms aligned (RGBA)"""
    lg = logo.resize((lw, int(logo.height * lw / logo.width)), Image.LANCZOS)
    al = np.asarray(lg.getchannel('A'))
    cols = np.where(al[al.shape[0] * 3 // 5:].max(0) > 128)[0]
    rows = np.where(al[:, :cols[-1]].max(1) > 128)[0]
    k = lw / 980
    v = vr.resize((int(vr.width * k), int(vr.height * k)), Image.LANCZOS)
    pad = int(40 * k)
    x = cols[-1] + int(70 * k) - pad
    y = rows[-1] - (v.height - 2 * pad) - pad
    w = max(lg.width, x + v.width)
    out = Image.new('RGBA', (w, lg.height + pad), (0, 0, 0, 0))
    out.alpha_composite(lg, (0, 0))
    out.alpha_composite(v, (x, y))
    return out, v, (x, y)


def title_frame(logo, face, t, dur=4.0, vr=None, bg=(4, 8, 12)):
    im = Image.new('RGB', (W, H), bg)
    # the face on the right, slowly closer, fading into the dark on the left
    k = 1.0 + 0.04 * t / dur
    fh = int(H * k)
    fw = int(face.width * fh / face.height)
    fc = face.resize((fw, fh), Image.LANCZOS)
    m = np.ones((fh, fw), np.float32)
    m *= (np.clip(np.arange(fw) / (fw * 0.45), 0, 1) ** 1.6)[None, :]
    m *= np.clip(np.arange(fh)[::-1] / (fh * 0.12), 0, 1)[:, None]
    fade = min(1.0, t / 1.2)
    im.paste(fc, (W - fw + int(400 * (k - 1)), (H - fh) // 2), Image.fromarray((m * 255 * fade).astype(np.uint8)))
    # the lettering, then VR
    block, v, (vx, vy) = logo_block(logo, vr)
    x0, y0 = 90, 330
    la = min(1.0, max(0.0, (t - 0.5) / 0.8))
    va = min(1.0, max(0.0, (t - 1.5) / 0.4))
    lg = block.copy()
    lg.paste((0, 0, 0, 0), (vx, vy, vx + v.width, vy + v.height))
    lg.alpha_composite(v.copy() if False else Image.new('RGBA', v.size, (0, 0, 0, 0)), (vx, vy))
    for img, a in ((lg, la), (None, va)):
        if a <= 0:
            continue
        src = img if img is not None else v
        pos = (x0, y0) if img is not None else (x0 + vx, y0 + vy)
        im.paste(src.convert('RGB'), pos, src.getchannel('A').point(lambda p: int(p * a)))
    return im


if __name__ == '__main__':
    import sys
    logo, face = load_poster(sys.argv[1])
    logo.save('logo.png')
    vr = chrome_text('VR', 160)
    title_frame(logo, face, 3.0, vr=vr).save('title_test.jpg')
