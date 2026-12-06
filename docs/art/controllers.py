"""Draws docs/images/steam-frame-controls.png: the Steam Frame controllers
(front view, drawn from Valve's product photo) with what each button does
in Syndicate Wars VR (the bindings: vr/viewer/xr.h, frame_ext_).

    python docs/art/controllers.py docs/images/steam-frame-controls.png
"""
import sys

from PIL import Image, ImageDraw, ImageFont

S = 2  # drawn at twice the size, then reduced (smooth edges)
W, H = 2000, 1240
F = 'C:/Windows/Fonts/'
BG = (14, 19, 28)
BODY = (38, 42, 50)
BODY_EDGE = (78, 86, 100)
FACE = (24, 27, 33)
TEXT = (232, 240, 250)
MUTED = (130, 145, 162)
CYAN = (79, 208, 232)
ORANGE = (255, 138, 30)
GREEN = (61, 220, 132)
VIOLET = (178, 140, 255)
GREY = (95, 105, 120)

im = Image.new('RGB', (W * S, H * S), BG)
d = ImageDraw.Draw(im)


def f(name, size):
    return ImageFont.truetype(F + name, size * S)


F_T = f('segoeuib.ttf', 38)
F_B = f('segoeuib.ttf', 25)
F_N = f('segoeui.ttf', 22)
F_K = f('segoeuib.ttf', 20)


def s(*v):
    return [x * S for x in v]


def circle(c, r, fill, outline=None, width=2):
    d.ellipse(s(c[0] - r, c[1] - r, c[0] + r, c[1] + r), fill=fill, outline=outline, width=width * S)


def controller(cx, cy, mirror):
    """head centred on cx, cy; the handle towards the outside"""
    m = -1 if mirror else 1
    # the handle: from under the head, down and slightly out
    hand = [(cx - 70 * m, cy + 120), (cx + 40 * m, cy + 150), (cx + 30 * m, cy + 560),
            (cx - 10 * m, cy + 600), (cx - 70 * m, cy + 590), (cx - 95 * m, cy + 540), (cx - 100 * m, cy + 300)]
    d.polygon([tuple(s(*p)) for p in hand], fill=BODY, outline=BODY_EDGE, width=2 * S)
    # the grip: the handle's front
    grip = [(cx - 85 * m, cy + 250), (cx + 30 * m, cy + 250), (cx + 25 * m, cy + 470), (cx - 92 * m, cy + 470)]
    d.polygon([tuple(s(*p)) for p in grip], fill=(48, 53, 63))
    # the triggers: they come out behind the head, on the inner side
    tx = cx + 150 * m
    for i, ty in enumerate((cy - 95, cy - 15)):
        box = (min(tx, tx + 70 * m), ty, max(tx, tx + 70 * m), ty + 52)
        d.rounded_rectangle(s(*box), radius=18 * S, fill=(52, 57, 68), outline=BODY_EDGE, width=2 * S)
    circle((cx, cy), 182, BODY, BODY_EDGE, 3)
    circle((cx, cy), 168, FACE)


def label(xy, lines, color, anchor_pt, side, key=None, mid=None, via=None):
    """a dot on the button, a line to the text; side 'l' or 'r' or 't'"""
    x, y = xy
    ax, ay = anchor_pt
    circle((ax, ay), 7, color)
    if side == 't':
        ex, ey = x, y + 72
        vx = ax if via is None else via
        if via is not None:
            d.line(s(ax, ay, vx, ay), fill=color, width=2 * S)
        d.line(s(vx, ay, vx, ey - 8), fill=color, width=2 * S)
        d.line(s(vx, ey - 8, ex, ey - 8), fill=color, width=2 * S)
    else:
        ex = x + (410 if side == 'l' else -12)
        ey = y + 16
        mid = mid if mid is not None else ex + (30 if side == 'l' else -30)
        d.line(s(ax, ay, mid, ay) if abs(ay - ey) > 1 else s(ax, ay, ex, ey), fill=color, width=2 * S)
        if abs(ay - ey) > 1:
            d.line(s(mid, ay, mid, ey, mid, ey, ex, ey), fill=color, width=2 * S)
    tx = x
    if key:
        kb = d.textbbox((0, 0), key, font=F_K)
        kw = (kb[2] - kb[0]) / S + 18
        d.rounded_rectangle(s(x, y + 2, x + kw, y + 32), radius=8 * S, fill=color)
        d.text(s(x + 9, y + 3), key, font=F_K, fill=BG)
        tx = x + kw + 10
    d.text(s(tx, y), lines[0], font=F_B, fill=TEXT if color != GREY else MUTED)
    for i, ln in enumerate(lines[1:]):
        d.text(s(x, y + 34 + 28 * i), ln, font=F_N, fill=MUTED)


LX, RX, CY = 640, 1360, 520
controller(LX, CY, False)
controller(RX, CY, True)

# the faces: left d-pad, stick, menu, Steam; right stick, A B X Y, menu, Steam
dp = (LX - 70, CY - 15)
for dx, dy in ((0, 0),):
    d.rounded_rectangle(s(dp[0] - 58, dp[1] - 20, dp[0] + 58, dp[1] + 20), radius=8 * S, fill=(10, 11, 14))
    d.rounded_rectangle(s(dp[0] - 20, dp[1] - 58, dp[0] + 20, dp[1] + 58), radius=8 * S, fill=(10, 11, 14))
for c in ((LX + 75, CY + 15), (RX - 75, CY + 15)):
    circle(c, 52, (10, 11, 14))
    circle(c, 34, (30, 33, 40), (60, 66, 78), 2)
for c in ((LX - 5, CY - 120), (RX + 5, CY - 120)):
    d.rounded_rectangle(s(c[0] - 22, c[1] - 9, c[0] + 22, c[1] + 9), radius=9 * S, fill=(10, 11, 14))
for c in ((LX - 5, CY + 110), (RX + 5, CY + 110)):
    circle(c, 20, (10, 11, 14))
ab = (RX + 72, CY - 15)
btn = {'Y': (0, -48), 'X': (-48, 0), 'B': (48, 0), 'A': (0, 48)}
for k, (dx, dy) in btn.items():
    circle((ab[0] + dx, ab[1] + dy), 22, (10, 11, 14))
    bb = d.textbbox((0, 0), k, font=F_K)
    d.text(s(ab[0] + dx - (bb[2] - bb[0]) / S / 2, ab[1] + dy - 13), k, font=F_K, fill=(200, 205, 215))

d.text(s(60, 40), 'Steam Frame controllers', font=F_T, fill=TEXT)
d.text(s(60, 92), 'One hand points (blue beam), the right one at first. Pull a trigger of the other hand to point with it; '
       'the wrist panels sit on the hand that is not pointing.', font=F_N, fill=MUTED)

# the triggers, above
label((300, 150), ['Bottom trigger: select, walk, click', 'agents, the ground, vehicles, the wrist panels'], CYAN,
      (LX + 185, CY - 15 + 26), 't', 'L2  R2', via=900)
label((1110, 150), ['Top trigger: shoot', 'hold: keep firing, charge weapons; the right click'], ORANGE,
      (RX - 185, CY - 95 + 26), 't', 'L1  R1')
# the other trigger tabs share the labels: dots only
circle((LX + 185, CY - 95 + 26), 7, ORANGE)
circle((RX - 185, CY - 15 + 26), 7, CYAN)

# left controller, on the left
label((40, 300), ['Menu, Steam buttons', "SteamVR's, not the game's"], GREY, (LX - 5, CY - 120), 'l')
label((40, 420), ['Previous / next weapon', 'left / right on the d-pad'], VIOLET, (dp[0] - 40, dp[1]), 'l', 'D-PAD')
label((40, 610), ['Move the map', 'click: put the table in front of you'], GREEN, (LX + 75, CY + 72), 'l', 'STICK')
label((40, 800), ['Centre on the selected agent', 'hold 1 s: a snapshot for a bug report'], CYAN, (LX - 40, CY + 360), 'l', 'GRIP')

# right controller, on the right
label((1560, 320), ['Classic / HD look', ''], ORANGE, (ab[0] + 70, ab[1]), 'r', 'B', mid=1580)
label((1560, ab[1] + 48 - 16), ['Link the views', 'headset and desktop together'], GREEN, (ab[0] + 22, ab[1] + 48), 'r', 'A')
label((1560, 660), ['Zoom, turn the table', 'up/down zoom, left/right turn;', 'click: whole world / table only'],
      GREEN, (RX - 75, CY + 72), 'r', 'STICK')
label((1560, 840), ['Fog of war on / off', ''], VIOLET, (RX + 40, CY + 360), 'r', 'GRIP')
d.text(s(1560, 980), 'X, Y: not used', font=F_B, fill=MUTED)

d.text(s(60, 1150), 'A mission won or lost: the bottom trigger goes on to the debriefing. '
       'Index and Touch controllers: see docs/vr-viewer-options.md.', font=F_N, fill=MUTED)

im.resize((W, H), Image.LANCZOS).save(sys.argv[1])
print('wrote', sys.argv[1])
