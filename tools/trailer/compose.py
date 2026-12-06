"""Composes the trailer's frames (1920x1080, 30 fps) from the recordings.

    python compose.py TRAILER_DIR REPO ASSETS3D [FROM TO]

Writes TRAILER_DIR/out/f%05d.jpg. Sources in TRAILER_DIR/rec (see the
shot list below).
"""
import os
import sys

from PIL import Image, ImageDraw, ImageEnhance, ImageFilter, ImageFont

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import title  # noqa: E402

D, REPO, A3 = sys.argv[1], sys.argv[2], sys.argv[3]
K0 = int(sys.argv[4]) if len(sys.argv) > 4 else 0
K1 = int(sys.argv[5]) if len(sys.argv) > 5 else 1800
REC = os.path.join(D, 'rec')
OUT = os.path.join(D, 'out')
os.makedirs(OUT, exist_ok=True)
W, H, FPS = 1920, 1080, 30
F = 'C:/Windows/Fonts/'
MONO = os.path.join(REPO, 'build', 'vr-viewer', 'fonts', 'ShareTechMono-Regular.ttf')
font = lambda p, s: ImageFont.truetype(p, s)
F_TAG = font(MONO, 34)
F_CAP = font(F + 'seguibl.ttf', 66)
F_CARD = font(title.ORB, 104)
F_END = font(F + 'segoeuib.ttf', 44)
F_SMALL = font(F + 'segoeui.ttf', 30)
ORANGE = (255, 140, 30)
CYAN = (80, 210, 240)
BG = (8, 10, 16)

_cache = {}


def load(path):
    if path not in _cache:
        if len(_cache) > 64:
            _cache.clear()
        _cache[path] = Image.open(path).convert('RGB')
    return _cache[path]


def rec(name, i, digits=5, first=0):
    return load(os.path.join(REC, name, 'jpg' if digits == 5 else '', ('f%0' + str(digits) + 'd.jpg') % (i + first)))


def render(name, i):  # Blender frames, f0001.jpg
    return load(os.path.join(REC, name, 'f%04d.jpg' % (i + 1)))


def zoom(im, k, cx=None, cy=None):
    cx = im.width / 2 if cx is None else cx
    cy = im.height / 2 if cy is None else cy
    w, h = im.width / k, im.height / k
    x0 = min(max(cx - w / 2, 0), im.width - w)
    y0 = min(max(cy - h / 2, 0), im.height - h)
    return im.crop((int(x0), int(y0), int(x0 + w), int(y0 + h))).resize((W, H), Image.LANCZOS)


def fade_alpha(t, t0, t1, f=0.3):
    if t < t0 or t > t1:
        return 0.0
    return max(0.0, min(1.0, (t - t0) / f, (t1 - t) / f))


def caption(im, tag, text, a, color=ORANGE):
    """lower third: a coloured tag over a big line, on a soft shade"""
    if a <= 0:
        return im
    ov = Image.new('RGBA', (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(ov)
    shade = Image.linear_gradient('L').resize((W, 330)).point(lambda v: int(v * 0.75 * a))
    ov.paste((0, 0, 0, 255), (0, H - 330), shade)
    x, y = 96, H - 205
    d.rectangle((x, y + 8, x + 8, y + 132), fill=color + (int(255 * a),))
    d.text((x + 30, y), tag, font=F_TAG, fill=color + (int(255 * a),))
    d.text((x + 28, y + 42), text, font=F_CAP, fill=(240, 242, 248, int(255 * a)))
    return Image.alpha_composite(im.convert('RGBA'), ov).convert('RGB')


def card(text, sub=None, a=1.0):
    im = Image.new('RGB', (W, H), BG)
    d = ImageDraw.Draw(im)
    b = d.textbbox((0, 0), text, font=F_CARD)
    c = tuple(int(v * a) for v in (240, 242, 248))
    d.text(((W - b[2]) / 2, (H - b[3]) / 2 - 40), text, font=F_CARD, fill=c)
    d.rectangle((W / 2 - 60, H / 2 + 70, W / 2 + 60, H / 2 + 76), fill=tuple(int(v * a) for v in ORANGE))
    if sub:
        b = d.textbbox((0, 0), sub, font=F_TAG)
        d.text(((W - b[2]) / 2, H / 2 + 100), sub, font=F_TAG, fill=tuple(int(v * a) for v in CYAN))
    return im


LOGO, FACE = title.load_poster(os.path.join(D, 'poster.jpg'))
VR = title.chrome_text('VR', 160)
BLOCK = title.logo_block(LOGO, VR, 900)[0]
HERO = Image.open(os.path.join(REPO, 'launcher', 'assets', 'hero.jpg')).convert('RGB')


def hero_frame(scale, y=None, dim=1.0):
    im = Image.new('RGB', (W, H), BG)
    w = int(W * scale)
    h = int(HERO.height * w / HERO.width)
    hero = HERO.resize((w, h), Image.LANCZOS)
    if dim < 1:
        hero = ImageEnhance.Brightness(hero).enhance(dim)
    # soft edges into the background
    mask = Image.new('L', (w, h), 255)
    md = ImageDraw.Draw(mask)
    for i in range(60):
        v = int(255 * i / 60)
        md.rectangle((i, i, w - 1 - i, h - 1 - i), outline=v)
    mask = mask.filter(ImageFilter.GaussianBlur(8))
    im.paste(hero, ((W - w) // 2, (H - h) // 2 if y is None else y), mask)
    return im


# the sprite, for the "1996 -> now" shot
_spr = Image.open(os.path.join(A3, 'refs', 'agent', 'front34.png')).convert('RGBA')
_spr.putdata([(0, 0, 0, 0) if p[:3] == (255, 255, 255) else p for p in _spr.getdata()])
_spr = _spr.crop(_spr.getbbox())
SPRITE = Image.new('RGB', (W, H), (14, 18, 28))
_s = _spr.resize((int(_spr.width * 760 / _spr.height), 760), Image.NEAREST)
SPRITE.paste(_s, ((W - _s.width) // 2, 150), _s)

GALLERY = ['g_police', 'g_mercenary', 'g_high_priest', 'm3', 'g_scientist', 'g_briefcase_m',
           'g_shady_m', 'g_leth_jackt_m', 'g_punk_m', 'g_punk_f', 'g_white_brun_f', 'g_whit_blond_f']


def gallery(t):
    im = Image.new('RGB', (W, H), BG)
    tw, th = W // 6, H // 2
    for k, name in enumerate(GALLERY):
        tk = t - k * 0.17
        if tk < 0:
            continue
        n = 40 if name.startswith('g_') else 120
        i = min(int(tk * FPS), n - 1)
        src = render(name, i)
        cw = 600
        tile = src.crop((960 - cw // 2, 60, 960 + cw // 2, 60 + int(cw * th / tw))).resize((tw, th), Image.LANCZOS)
        a = min(1.0, tk / 0.25)
        if a < 1:
            tile = Image.blend(Image.new('RGB', tile.size, BG), tile, a)
        im.paste(tile, ((k % 6) * tw, (k // 6) * th))
    d = ImageDraw.Draw(im)
    for c in range(1, 6):
        d.line((c * tw, 0, c * tw, H), fill=BG, width=4)
    d.line((0, th, W, th), fill=BG, width=4)
    return im


def bright(im, k=1.35, c=1.1):
    return ImageEnhance.Contrast(ImageEnhance.Brightness(im).enhance(k)).enhance(c)


# shot list: (start, end, function of local time -> image, caption list)
SHOTS = [
    (0, 4, lambda t: title.title_frame(LOGO, FACE, t, vr=VR, bg=BG), []),
    (4, 8, None, [('1996', 'The original sprite', 4.2, 5.7), ('NOW', 'Rebuilt in 3D', 6.3, 7.9)]),
    (8, 12, lambda t: render('m1', min(int(t * FPS), 119)),
     [('EUROCORP AGENT', 'Every character rebuilt in HD', 8.3, 11.8)]),
    (12, 15, lambda t: render('m2', min(int(t * FPS), 89)), [('24 ANIMATIONS EACH', 'Walk, run, aim, fire', 12.2, 14.8)]),
    (15, 19, lambda t: render('m3', min(int(t * FPS), 119)),
     [('CHURCH OF THE NEW EPOCH', 'Simulated capes and cloth', 15.3, 18.8)]),
    (19, 23, gallery, [('13 CHARACTERS', 'Police, mercenaries, the whole city', 20.4, 22.9)]),
    (23, 24, lambda t: card('PLAY IN VR', 'OPENXR  ·  STEAMVR  ·  QUEST LINK', min(1.0, t / 0.2)), []),
    (24, 29, lambda t: zoom(bright(rec('v1', min(int(t * FPS), 239)), 1.45, 1.12), 1.0 + 0.3 * t / 5, 960, 525), [('VR', 'The city on your table', 24.4, 28.8)]),
    (29, 33, lambda t: rec('v2', min(int(t * FPS), 179)), [('VR', 'Your squad, up close', 29.3, 32.8)]),
    (33, 37, lambda t: zoom(rec('v3', min(int(t * FPS) + 30, 179)), 1.9, 940, 430),
     [('VR', 'Point. Shoot. Command.', 33.3, 36.8)]),
    (37, 41, lambda t: bright(rec('v4', min(int(t * FPS), 209))),
     [('VR', 'The mission at your fingertips', 37.3, 40.8)]),
    (41, 46, lambda t: zoom(bright(rec('f1', min(int(t * FPS) + 15, 179)), 1.3, 1.08), 1.2, 900, 480),
     [('FOG OF WAR', 'See only what your agents see', 41.9, 45.8)]),
    (46, 54, lambda t: zoom(rec('h1', min(int(t * FPS), 299)), 1.4, 960, 560),
     [('ON THE PC', 'No headset? Play in a window', 46.3, 49.8),
      ('F7', 'The original look...', 50.1, 51.4), ('F7', '...or HD, any time', 51.6, 53.9)]),
    (54, 60, None, []),
]


def end_card(t):
    im = Image.new('RGB', (W, H), BG)
    la = min(1.0, t / 0.8)
    im.paste(BLOCK.convert('RGB'), ((W - BLOCK.width) // 2, 170), BLOCK.getchannel('A').point(lambda p: int(p * la)))
    d = ImageDraw.Draw(im)
    a = max(0.0, min(1.0, (t - 0.5) / 0.6))
    lines = [
        (F_END, 'FREE DOWNLOAD  ·  WINDOWS  ·  LINUX  ·  MACOS', (240, 242, 248), 610),
        (F_END, 'Requires the original Syndicate Wars (GOG.com or CD)', ORANGE, 680),
        (font(MONO, 52), 'github.com/SPD13/syndicate-vr', CYAN, 770),
        (F_SMALL, 'Fan-made, free and open source. Syndicate Wars is a trademark of Electronic Arts.', (150, 158, 172), 900),
    ]
    for f, s, c, y in lines:
        b = d.textbbox((0, 0), s, font=f)
        d.text(((W - b[2]) / 2, y), s, font=f, fill=tuple(int(v * a) for v in c))
    return im


def sprite_shot(t):
    model = zoom(render('m1', 0), 1.3, 960, 470)
    if t < 1.9:
        return SPRITE
    k = min(1.0, (t - 1.9) / 0.7)
    return Image.blend(SPRITE, model, k)


for k in range(K0, min(K1, 60 * FPS)):
    T = k / FPS
    for s0, s1, fn, caps in SHOTS:
        if s0 <= T < s1:
            break
    t = T - s0
    if s0 == 4:
        im = sprite_shot(t)
    elif s0 == 54:
        im = end_card(t)
    else:
        im = fn(t)
    for tag, text, c0, c1 in caps:
        im = caption(im, tag, text, fade_alpha(T, c0, c1), CYAN if tag in ('VR', 'F7', 'FOG OF WAR') else ORANGE)
    # in from black, a flash at the VR section, out to black
    if T < 0.6:
        im = Image.blend(Image.new('RGB', (W, H)), im, T / 0.6)
    if 24 <= T < 24.25:
        im = Image.blend(im, Image.new('RGB', (W, H), (255, 255, 255)), 0.7 * (1 - (T - 24) / 0.25))
    if T > 59.0:
        im = Image.blend(im, Image.new('RGB', (W, H)), min(1.0, (T - 59.0) / 0.9))
    im.save(os.path.join(OUT, 'f%05d.jpg' % k), quality=93)
print('frames', K0, 'to', K1)
