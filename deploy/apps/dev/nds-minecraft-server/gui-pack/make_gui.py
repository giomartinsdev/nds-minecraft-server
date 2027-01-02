#!/usr/bin/env python3
"""Draw the NDS menu background (resource pack) — the "site" inside the chest.

## What this file generates

`assets/nascerdosol/textures/gui/menu.png` — 176x222, the ENTIRE WINDOW of a
54-slot container (the chest area + the player inventory below). It is the
glyph the plugin places in the inventory title.

`assets/nascerdosol/font/gui.json` (hand-written, not by this script) — the
font provider that turns this PNG into a character (`U+E000`) and defines the
two "negative spaces" that align the image with the window:

- `U+E001` = -8px: the container title starts at x=8; without this the art
  would start 8px to the right of the edge.
- `U+E002` = -165px: after the glyph (176px + 1px advance) the cursor is at
  x=177; going back 165 puts the page name at x=12, inside the header.

`ascent: 13` puts the image top at the window top: the title line starts at
y=6 and the baseline at y=13, so `top = 13 - 13 = 0`.

## Geometry (measured from 1.21.8's generic_54.png)

- window: 176x222
- header (drawn here): 0..17; the game title falls at y 6..13
- 6 chest rows: y 18..123, step 18, 16x16 cell, x 8..167
- vanilla "Inventory" label: x=8, y=128..135 — the game draws AFTER the
  glyph, so the light pill at 125..137 (behind the text only, not full width)
  exists to keep it readable: #404040 over a light background
- player inventory: 3 rows at 140/158/176 and the hotbar at 198
- footer: 214..221

## Why draw cells

The glyph covers the vanilla texture, so the little slot squares disappear. The
cells here follow the exact vanilla grid and are only a dark "card": the item
icon lands in the center and remains readable.

Run with Pillow: `/usr/bin/python3 make_gui.py`
"""

import os

from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/menu.png")
HOME_OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/nds_home.png")
ADMIN_OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/admin.png")

W, H = 176, 222
HEADER = 18
CHEST = 126
SCALE = 4  # draw at 4x and scale down: corners and curves look less jagged

INK0 = (15, 11, 8)
INK1 = (44, 32, 23)
LINE = (78, 55, 37)
AMBER = (242, 184, 75)
ORANGE = (224, 122, 63)
STRIP = (176, 166, 148)


def gradient(size, top, bottom):
    w, h = size
    img = Image.new("RGBA", (w, h))
    px = img.load()
    for y in range(h):
        t = y / max(1, h - 1)
        row = tuple(round(top[i] + (bottom[i] - top[i]) * t) for i in range(3)) + (255,)
        for x in range(w):
            px[x, y] = row
    return img


def rounded_mask(size, radius):
    mask = Image.new("L", size, 0)
    ImageDraw.Draw(mask).rounded_rectangle(
        (0, 0, size[0] - 1, size[1] - 1), radius=radius, fill=255
    )
    return mask


def cells(draw, rows):
    for row in rows:
        for col in range(9):
            x0 = (8 + 18 * col) * SCALE
            y0 = row * SCALE
            draw.rounded_rectangle(
                (x0, y0, x0 + 15 * SCALE, y0 + 15 * SCALE),
                radius=2 * SCALE,
                fill=(0, 0, 0, 46),
                outline=(255, 255, 255, 16),
                width=1 * SCALE,
            )


def main():
    s = SCALE
    w, h = W * s, H * s

    img = gradient((w, h), INK1, INK0)
    img.paste(img, (0, 0), rounded_mask((w, h), 4 * s))

    # Body: warm glow at the top, like the sun coming in from the left. A
    # blurred disc, not concentric ellipses: the stepped edges of 60 ellipses
    # became a visible diagonal band across the inventory.
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(glow).ellipse(
        (-120 * s, -90 * s, 150 * s, 110 * s), fill=AMBER + (44,)
    )
    glow = glow.filter(ImageFilter.GaussianBlur(14 * s))
    img.alpha_composite(glow)

    # Watermark: a large, nearly invisible sun arc behind the content.
    watermark = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    wd = ImageDraw.Draw(watermark)
    cx, cy, r = 156 * s, 160 * s, 96 * s
    wd.ellipse((cx - r, cy - r, cx + r, cy + r), outline=AMBER + (12,), width=2 * s)
    wd.ellipse(
        (cx - r + 10 * s, cy - r + 10 * s, cx + r - 10 * s, cy + r - 10 * s),
        outline=ORANGE + (8,),
        width=1 * s,
    )
    img.alpha_composite(watermark)

    # Everything translucent goes on its own layer: `ImageDraw` WRITES RGBA
    # (it does not composite), so drawing `(0,0,0,46)` directly into the PNG
    # would open an 82% transparency hole in the cell instead of darkening it.
    over = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    od = ImageDraw.Draw(over)
    cells(od, [18, 36, 54, 72, 90, 108, 140, 158, 176, 198])

    # Header: darker strip, separated by an amber line.
    od.rectangle((0, 0, w - 1, (HEADER - 2) * s), fill=(12, 9, 7, 216))
    od.rectangle((0, (HEADER - 1) * s, w - 1, HEADER * s - 1), fill=LINE + (255,))
    od.rectangle((10 * s, (HEADER - 1) * s, 78 * s, HEADER * s - 1), fill=AMBER + (225,))

    # The "Inventory" label (#404040, x=8, y=128) is drawn BY THE CLIENT over
    # the art. Instead of the full-width strip — which looked like a broken bar
    # cutting through the panel — a short pill behind the text, and only it.
    od.rounded_rectangle(
        (6 * s, (CHEST - 1) * s, 70 * s, (CHEST + 11) * s),
        radius=3 * s,
        fill=STRIP + (255,),
    )
    od.rectangle((6 * s, (CHEST - 1) * s, 70 * s, CHEST * s - 1), fill=AMBER + (70,))

    # Thin vertical bar on the left edge: the site "navigation".
    od.rectangle((4 * s, (HEADER + 6) * s, 5 * s - 1, (CHEST - 8) * s), fill=AMBER + (46,))
    od.rectangle(
        (4 * s, (HEADER + 6) * s, 5 * s - 1, (HEADER + 28) * s), fill=AMBER + (190,)
    )

    # Footer: two amber strokes, like a site.
    od.rectangle((10 * s, (H - 7) * s, 34 * s, (H - 7) * s + 1 * s - 1), fill=AMBER + (46,))
    od.rectangle(
        ((W - 34) * s, (H - 7) * s, (W - 10) * s, (H - 7) * s + 1 * s - 1),
        fill=AMBER + (46,),
    )
    img.alpha_composite(over)

    # Real rounded corners: the header is a full-width rectangle, so without
    # this mask it would spill out of the panel corners.
    rounded = rounded_mask((w, h), 4 * s)
    img.putalpha(Image.composite(img.getchannel("A"), Image.new("L", (w, h), 0), rounded))

    draw = ImageDraw.Draw(img, "RGBA")
    # Border and inner highlight last, already inside the clip.
    draw.rounded_rectangle((0, 0, w - 1, h - 1), radius=4 * s, outline=LINE + (255,), width=1 * s)
    draw.line((2 * s, 1 * s, w - 2 * s, 1 * s), fill=(98, 72, 50, 255), width=1 * s)

    img = img.resize((W, H), Image.LANCZOS)
    img.save(OUT)
    print("menu.png 176x222 written")


# ---------------------------------------------------------------------------
# Home menu (/nds) — slate-blue panel, gold frame, "NASCER DO SOL" title
# and a 3x3 grid of cards. The glyph has the same 176x222 size as the generic
# menu, but is used only on the `nds` screen: the other screens keep
# the site skin (menu.png), without inheriting the home cards.
# ---------------------------------------------------------------------------

HOME_SLATE_TOP = (74, 91, 123)
HOME_SLATE_BOTTOM = (48, 62, 90)
HOME_CARD_TOP = (83, 103, 138)
HOME_CARD_BOTTOM = (60, 78, 110)
HOME_CARD_EDGE = (30, 40, 59)
HOME_CARD_LINE = (112, 132, 164)
HOME_GOLD = (242, 185, 67)
HOME_GOLD_LIGHT = (255, 224, 122)
HOME_GOLD_DARK = (172, 108, 31)
HOME_INK = (22, 28, 44)
HOME_LABEL = (255, 226, 138)
HOME_STRIP = (190, 180, 158)

HOME_TITLE = "NASCER DO SOL"
HOME_CARDS = [
    ["PERFIL", "PLACAR", "CORAÇÕES"],
    ["LOJA", "COINS", "BAÚ VIRTUAL"],
    ["NOTIFICAÇÕES", "VOICEMOBILE", "PETS"],
]

# 3x5 bitmap font (I has 1 column), drawn in whole pixels to look crisp in
# Minecraft's GUI. `scale` enlarges the pixel block; `max_width` never cuts the
# text, only squeezes it horizontally when it exceeds the card width.
PIXEL_GLYPHS = {
    "A": ("010", "101", "111", "101", "101"),
    "B": ("110", "101", "110", "101", "110"),
    "C": ("011", "100", "100", "100", "011"),
    "D": ("110", "101", "101", "101", "110"),
    "E": ("111", "100", "110", "100", "111"),
    "F": ("111", "100", "110", "100", "100"),
    "G": ("011", "100", "101", "101", "011"),
    "H": ("101", "101", "111", "101", "101"),
    "I": ("1", "1", "1", "1", "1"),
    "J": ("001", "001", "001", "101", "010"),
    "K": ("101", "101", "110", "101", "101"),
    "L": ("100", "100", "100", "100", "111"),
    "M": ("101", "111", "111", "101", "101"),
    "N": ("101", "111", "101", "101", "101"),
    "O": ("010", "101", "101", "101", "010"),
    "P": ("110", "101", "110", "100", "100"),
    "Q": ("010", "101", "101", "111", "011"),
    "R": ("110", "101", "110", "101", "101"),
    "S": ("011", "100", "010", "001", "110"),
    "T": ("111", "010", "010", "010", "010"),
    "U": ("101", "101", "101", "101", "111"),
    "V": ("101", "101", "101", "101", "010"),
    "W": ("101", "101", "111", "111", "101"),
    "X": ("101", "101", "010", "101", "101"),
    "Y": ("101", "101", "010", "010", "010"),
    "Z": ("111", "001", "010", "100", "111"),
    "0": ("111", "101", "101", "101", "111"),
    "1": ("010", "110", "010", "010", "111"),
    "2": ("110", "001", "010", "100", "111"),
    "3": ("110", "001", "010", "001", "110"),
    " ": ("00", "00", "00", "00", "00"),
}


def _glyph_rows(ch):
    if ch in PIXEL_GLYPHS:
        return PIXEL_GLYPHS[ch]
    base = {
        "Ç": "C",
        "Õ": "O",
        "Ú": "U",
        "Á": "A",
        "É": "E",
        "Í": "I",
        "Ó": "O",
        "Â": "A",
        "Ê": "E",
        "Ô": "O",
    }.get(ch)
    if base is None:
        return PIXEL_GLYPHS[" "]
    rows = PIXEL_GLYPHS[base]
    wide = len(rows[0])
    if ch == "Ç":
        return rows + ("010"[-wide:] if wide >= 3 else "0",)
    # Accent on top: an extra row with the stroke.
    accent = "010"[-wide:] if wide >= 3 else "0"
    if ch == "Õ":
        accent = "101"[-wide:] if wide >= 3 else "0"
    return (accent,) + rows


def _mask_text(text, scale=1, max_width=None):
    """1-bit mask of the pixel text, without padding and optionally squeezed."""
    glyphs = [_glyph_rows(ch) for ch in text]
    advances = []
    for ch, rows in zip(text, glyphs):
        w = len(rows[0])
        advances.append(w + (2 if ch == " " else 1))
    width = max(1, sum(advances) - (2 if text.endswith(" ") else 1))
    height = max(len(rows) for rows in glyphs)
    mask = Image.new("L", (width, height), 0)
    px = mask.load()
    x = 0
    for ch, rows, adv in zip(text, glyphs, advances):
        gw = len(rows[0])
        for gy, row in enumerate(rows):
            for gx, bit in enumerate(row):
                if bit == "1":
                    px[x + gx, height - len(rows) + gy] = 255
        x += adv
    sx, sy = scale if isinstance(scale, tuple) else (scale, scale)
    if sx != 1 or sy != 1:
        mask = mask.resize((mask.width * sx, mask.height * sy), Image.NEAREST)
    if max_width is not None and mask.width > max_width:
        # Only the width shrinks: preserving height keeps the letters readable.
        mask = mask.resize((max_width, mask.height), Image.NEAREST)
        mask = mask.point(lambda a: 255 if a >= 128 else 0)
    box = mask.getbbox()
    if box:
        mask = mask.crop(box)
    return mask



# 5x7 font for the large title (only the letters in "NASCER DO SOL"): the
# title has room in the header for twice the pixels, so it uses the normal alphabet.
TITLE_GLYPHS = {
    "N": ("10001", "11001", "10101", "10011", "10001", "10001", "10001"),
    "A": ("01110", "10001", "10001", "11111", "10001", "10001", "10001"),
    "S": ("01111", "10000", "10000", "01110", "00001", "00001", "11110"),
    "C": ("01111", "10000", "10000", "10000", "10000", "10000", "01111"),
    "E": ("11111", "10000", "10000", "11110", "10000", "10000", "11111"),
    "R": ("11110", "10001", "10001", "11110", "10100", "10010", "10001"),
    "D": ("11110", "10001", "10001", "10001", "10001", "10001", "11110"),
    "O": ("01110", "10001", "10001", "10001", "10001", "10001", "01110"),
    "L": ("10000", "10000", "10000", "10000", "10000", "10000", "11111"),
    " ": ("000", "000", "000", "000", "000", "000", "000"),
}


def _title_mask(text, scale):
    rows_list = [TITLE_GLYPHS.get(ch, TITLE_GLYPHS[" "]) for ch in text]
    advances = [len(rows[0]) + (2 if ch == " " else 1)
                for ch, rows in zip(text, rows_list)]
    width = sum(advances) - 1
    mask = Image.new("L", (width, 7), 0)
    px = mask.load()
    x = 0
    for ch, rows, adv in zip(text, rows_list, advances):
        for gy, row in enumerate(rows):
            for gx, bit in enumerate(row):
                if bit == "1":
                    px[x + gx, gy] = 255
        x += adv
    mask = mask.resize((width * scale, 7 * scale), Image.NEAREST)
    box = mask.getbbox()
    return mask.crop(box) if box else mask

def _blit_mask(img, mask, x, y, color):
    layer = Image.new("RGBA", mask.size, color[:3] + (0,))
    alpha = mask.point(lambda a: (a * color[3]) // 255 if len(color) > 3 else a)
    layer.putalpha(alpha)
    img.alpha_composite(layer, (x, y))


def home_text(img, cx, y, text, size, color, max_width=None, outline=True):
    mask = _mask_text(text, size, max_width=max_width)
    x = cx - mask.width // 2
    if outline:
        for dx, dy in [(-1, 0), (1, 0), (0, -1), (0, 1), (1, 1)]:
            _blit_mask(img, mask, x + dx, y + dy, HOME_INK + (255,))
    _blit_mask(img, mask, x, y, color + (255,))
    return mask.width, mask.height


def _gold_bracket(draw, x0, y0, x1, y1, arm, thick, s):
    """Gold L-shaped bracket in the four corners of a rectangle."""
    g = HOME_GOLD + (255,)
    gd = HOME_GOLD_DARK + (255,)
    for x, y, sx, sy in [(x0, y0, 1, 1), (x1, y0, -1, 1), (x0, y1, 1, -1), (x1, y1, -1, -1)]:
        ax = x + sx * arm * s
        ay = y + sy * arm * s
        draw.rectangle(
            (min(x, ax), min(y, y + sy * thick * s), max(x, ax), max(y, y + sy * thick * s)),
            fill=g,
        )
        draw.rectangle(
            (min(x, x + sx * thick * s), min(y, ay), max(x, x + sx * thick * s), max(y, ay)),
            fill=g,
        )
        # short highlight in the corner
        draw.rectangle(
            (min(x, x + sx * thick * s), min(y, y + sy * thick * s),
             max(x, x + sx * thick * s), max(y, y + sy * thick * s)),
            fill=HOME_GOLD_LIGHT + (255,),
        )
        # inner shadow of the L
        draw.point((x + sx * 2 * s, y + sy * thick * s), fill=gd)


def draw_home():
    s = SCALE
    w, h = W * s, H * s
    img = gradient((w, h), HOME_SLATE_TOP, HOME_SLATE_BOTTOM)

    # Soft glow at the top (sunlight) and a light vignette at the edges.
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(glow).ellipse(
        (-80 * s, -110 * s, 230 * s, 130 * s), fill=(255, 206, 120, 38)
    )
    glow = glow.filter(ImageFilter.GaussianBlur(16 * s))
    img.alpha_composite(glow)

    over = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    od = ImageDraw.Draw(over)

    # Home header: slightly darker strip, with a gold line below.
    od.rectangle((0, 0, w - 1, 16 * s), fill=(35, 46, 70, 150))
    od.rectangle((0, 16 * s, w - 1, 17 * s), fill=HOME_GOLD_DARK + (220,))
    od.rectangle((0, 17 * s, w - 1, 18 * s - 1), fill=HOME_INK + (230,))

    # 3x3 cards: each card takes 3 columns x 2 slot rows (52x34 px),
    # and the clickable item sits in the top slot, centered on the middle column.
    for row in range(3):
        for col in range(3):
            x0 = 8 + 54 * col
            y0 = 18 + 36 * row
            x1 = x0 + 52
            y1 = y0 + 33
            card = gradient(
                ((x1 - x0 + 1) * s, (y1 - y0 + 1) * s),
                HOME_CARD_TOP,
                HOME_CARD_BOTTOM,
            )
            mask = rounded_mask(card.size, 2 * s)
            img.paste(card, (x0 * s, y0 * s), mask)
            od.rounded_rectangle(
                (x0 * s, y0 * s, x1 * s, y1 * s),
                radius=2 * s,
                outline=HOME_CARD_EDGE + (255,),
                width=1 * s,
            )
            od.line(
                ((x0 + 2) * s, (y0 + 1) * s, (x1 - 2) * s, (y0 + 1) * s),
                fill=HOME_CARD_LINE + (170,),
                width=s,
            )
            # Dark label strip, like a small plate at the bottom of the card.
            od.rounded_rectangle(
                ((x0 + 3) * s, (y0 + 19) * s, (x1 - 3) * s, (y1 - 2) * s),
                radius=2 * s,
                fill=(27, 38, 58, 225),
            )
            od.line(
                ((x0 + 7) * s, (y0 + 20) * s, (x1 - 7) * s, (y0 + 20) * s),
                fill=HOME_GOLD_DARK + (150,),
                width=s,
            )

    img.alpha_composite(over)

    draw = ImageDraw.Draw(img, "RGBA")

    # Outer gold frame: large brackets in the 4 corners + thin line.
    draw.rounded_rectangle(
        (0, 0, w - 1, h - 1), radius=4 * s, outline=HOME_INK + (255,), width=2 * s
    )
    draw.rounded_rectangle(
        (2 * s, 2 * s, w - 3 * s, h - 3 * s),
        radius=3 * s,
        outline=HOME_GOLD_DARK + (180,),
        width=s,
    )
    _gold_bracket(draw, 4 * s, 4 * s, (W - 5) * s, (H - 5) * s, 9, 3, s)

    # Smaller brackets on each card.
    for row in range(3):
        for col in range(3):
            x0 = 8 + 54 * col
            y0 = 18 + 36 * row
            x1 = x0 + 52
            y1 = y0 + 33
            for x, y, sx, sy in [
                (x0 + 1, y0 + 1, 1, 1), (x1 - 1, y0 + 1, -1, 1),
                (x0 + 1, y1 - 1, 1, -1), (x1 - 1, y1 - 1, -1, -1),
            ]:
                arm, thick = 6, 2
                ax = x + sx * arm
                ay = y + sy * arm
                draw.rectangle(
                    (min(x * s, ax * s), min(y * s, y * s + sy * thick * s),
                     max(x * s, ax * s), max(y * s, y * s + sy * thick * s)),
                    fill=HOME_GOLD + (255,),
                )
                draw.rectangle(
                    (min(x * s, x * s + sx * thick * s), min(y * s, ay * s),
                     max(x * s, x * s + sx * thick * s), max(y * s, ay * s)),
                    fill=HOME_GOLD + (255,),
                )
                draw.point(
                    (min(x * s, x * s + sx * thick * s), min(y * s, y * s + sy * thick * s)),
                    fill=HOME_GOLD_LIGHT + (255,),
                )

    # Player inventory: subtle cells so the vanilla slots do not look like
    # holes in the panel; the "Inventory" strip stays readable.
    inv = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    idraw = ImageDraw.Draw(inv)
    for row in [140, 158, 176, 198]:
        for col in range(9):
            cx = (8 + 18 * col) * s
            cy = row * s
            idraw.rounded_rectangle(
                (cx, cy, cx + 15 * s, cy + 15 * s),
                radius=2 * s,
                fill=(0, 0, 0, 62),
                outline=(255, 255, 255, 20),
                width=s,
            )
    idraw.rounded_rectangle(
        (6 * s, 125 * s, 70 * s, 137 * s),
        radius=3 * s,
        fill=HOME_STRIP + (255,),
    )
    idraw.rectangle((6 * s, 125 * s, 70 * s, 126 * s), fill=HOME_GOLD_DARK + (160,))
    # Gold line before the footer.
    idraw.line((10 * s, 216 * s, (W - 10) * s, 216 * s), fill=HOME_GOLD_DARK + (130,), width=s)
    img.alpha_composite(inv)

    # Rounded clip of the outer corners.
    rounded = rounded_mask((w, h), 4 * s)
    img.putalpha(Image.composite(img.getchannel("A"), Image.new("L", (w, h), 0), rounded))

    img = img.resize((W, H), Image.LANCZOS)

    # Blocky gold title, in the header.
    tm = _title_mask(HOME_TITLE, 2)
    tx = (W - tm.width) // 2
    ty = 1
    # 3D shadow (orange/dark) and outline
    for dx, dy, col in [
        (-1, 0, HOME_INK), (1, 0, HOME_INK), (0, -1, HOME_INK), (0, 1, HOME_INK),
        (1, 2, HOME_GOLD_DARK), (2, 2, HOME_GOLD_DARK),
    ]:
        _blit_mask(img, tm, tx + dx, ty + dy, col + (255,))
    _blit_mask(img, tm, tx, ty, HOME_GOLD_LIGHT + (255,))
    # top highlight
    hi = tm.copy()
    hpx = hi.load()
    for yy in range(hi.height):
        for xx in range(hi.width):
            if yy > hi.height // 2:
                hpx[xx, yy] = 0
    _blit_mask(img, hi, tx, ty, (255, 247, 196) + (255,))

    # Card labels, centered on the bottom plate.
    for row in range(3):
        for col in range(3):
            x0 = 8 + 54 * col
            y0 = 18 + 36 * row
            cx = x0 + 26
            label = HOME_CARDS[row][col]
            mask = _mask_text(label, scale=1, max_width=46)
            lx = cx - mask.width // 2
            ly = y0 + 21 + (14 - mask.height) // 2
            for dx, dy in [(-1, 0), (1, 0), (0, -1), (0, 1), (1, 1)]:
                _blit_mask(img, mask, lx + dx, ly + dy, HOME_INK + (255,))
            _blit_mask(img, mask, lx, ly, HOME_LABEL + (255,))

    img.save(HOME_OUT)
    print("nds_home.png 176x222 written")


# ---------------------------------------------------------------------------
# Admin skin (/ndsa and admin_* screens) — the same slate-blue panel and gold
# frame as the home, but WITHOUT a baked title: the admin screens carry dynamic
# breadcrumbs drawn by the plugin in the header. The content area is a uniform
# 6x9 grid of slate wells so any admin layout (lists, doors, pickers) reads as
# part of the same surface.
# ---------------------------------------------------------------------------

def draw_admin():
    s = SCALE
    w, h = W * s, H * s
    img = gradient((w, h), HOME_SLATE_TOP, HOME_SLATE_BOTTOM)

    # Soft warm glow at the top, matching the home panel.
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(glow).ellipse(
        (-80 * s, -110 * s, 230 * s, 130 * s), fill=(255, 206, 120, 34)
    )
    glow = glow.filter(ImageFilter.GaussianBlur(16 * s))
    img.alpha_composite(glow)

    over = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    od = ImageDraw.Draw(over)

    # Header strip: dark slate with the gold line below; the sensitive title is
    # drawn by the client on top of this strip.
    od.rectangle((0, 0, w - 1, 16 * s), fill=(29, 39, 60, 212))
    od.rectangle((0, 16 * s, w - 1, 17 * s), fill=HOME_GOLD_DARK + (225,))
    od.rectangle((0, 17 * s, w - 1, 18 * s - 1), fill=HOME_INK + (230,))
    od.rectangle((10 * s, 16 * s, 78 * s, 17 * s - 1), fill=HOME_GOLD + (170,))

    # Six chest rows: one slate well per slot, centered in the vanilla grid.
    for row in [18, 36, 54, 72, 90, 108]:
        for col in range(9):
            x0 = (8 + 18 * col) * s
            y0 = row * s
            od.rounded_rectangle(
                (x0, y0, x0 + 15 * s, y0 + 15 * s),
                radius=2 * s,
                fill=(25, 35, 54, 92),
                outline=HOME_CARD_LINE + (58,),
                width=s,
            )
            od.line(
                (x0 + 2 * s, y0 + 1 * s, x0 + 13 * s, y0 + 1 * s),
                fill=HOME_CARD_LINE + (90,),
                width=s,
            )
    img.alpha_composite(over)

    draw = ImageDraw.Draw(img, "RGBA")

    # Outer frame: dark border, thin gold line and the four large brackets.
    draw.rounded_rectangle(
        (0, 0, w - 1, h - 1), radius=4 * s, outline=HOME_INK + (255,), width=2 * s
    )
    draw.rounded_rectangle(
        (2 * s, 2 * s, w - 3 * s, h - 3 * s),
        radius=3 * s,
        outline=HOME_GOLD_DARK + (180,),
        width=s,
    )
    _gold_bracket(draw, 4 * s, 4 * s, (W - 5) * s, (H - 5) * s, 9, 3, s)

    # Player inventory: subtle cells and the readable "Inventory" pill.
    inv = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    idraw = ImageDraw.Draw(inv)
    for row in [140, 158, 176, 198]:
        for col in range(9):
            cx = (8 + 18 * col) * s
            cy = row * s
            idraw.rounded_rectangle(
                (cx, cy, cx + 15 * s, cy + 15 * s),
                radius=2 * s,
                fill=(0, 0, 0, 62),
                outline=(255, 255, 255, 20),
                width=s,
            )
    idraw.rounded_rectangle(
        (6 * s, 125 * s, 70 * s, 137 * s),
        radius=3 * s,
        fill=HOME_STRIP + (255,),
    )
    idraw.rectangle((6 * s, 125 * s, 70 * s, 126 * s), fill=HOME_GOLD_DARK + (160,))
    idraw.line((10 * s, 216 * s, (W - 10) * s, 216 * s), fill=HOME_GOLD_DARK + (130,), width=s)
    img.alpha_composite(inv)

    # Rounded clip of the outer corners.
    rounded = rounded_mask((w, h), 4 * s)
    img.putalpha(Image.composite(img.getchannel("A"), Image.new("L", (w, h), 0), rounded))

    img = img.resize((W, H), Image.LANCZOS)
    img.save(ADMIN_OUT)
    print("admin.png 176x222 written")


# ---------------------------------------------------------------------------
# Logo glyph (U+E011) and coin glyph (U+E010) — the two characters the TAB
# config uses outside the menu screens: the logo sits in the tab-list header
# and in the sidebar title, the coin inline with the balance on the belowname
# and on the sidebar.
#
# They live in this same font (`nascerdosol:gui`) because TAB addresses them
# through `<font:nascerdosol:gui>`. Both are drawn here so the pack the deploy
# generates always carries them: before, `gui.json` was hand-edited on the
# server and a deploy of `gui-pack` wiped the providers, leaving the TAB lines
# with missing glyphs.
# ---------------------------------------------------------------------------

LOGO_OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/logo.png")

# The logo is 140x32 and the provider renders it at height 32, so the PNG is
# drawn at exactly the size it appears: no resample, no blur. Horizontal lockup
# (sun + wordmark) because a stacked one would be cropped by the tab header.
LOGO_W, LOGO_H = 140, 32


def draw_logo():
    s = 4
    img = Image.new("RGBA", (LOGO_W * s, LOGO_H * s), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img, "RGBA")

    # Sun disc with a warm gradient, matching the site's logo.svg.
    cx, cy, r = 17 * s, 16 * s, 12 * s
    for step in range(r, 0, -1):
        t = 1 - step / r
        col = (
            round(255 + (176 - 255) * t),
            round(232 + (108 - 232) * t),
            round(154 + (31 - 154) * t),
            255,
        )
        draw.ellipse((cx - step, cy - step, cx + step, cy + step), fill=col)
    draw.ellipse((cx - r, cy - r, cx + r, cy + r),
                 outline=HOME_GOLD_LIGHT + (255,), width=max(1, s // 2))

    # Rays, same five of logo.svg.
    for dx, dy in [(0, -1), (-1, -1), (1, -1), (-1, 0), (1, 0)]:
        draw.line(
            (cx + dx * 15 * s, cy + dy * 15 * s, cx + dx * 18 * s, cy + dy * 18 * s),
            fill=HOME_GOLD + (255,), width=max(1, s // 2))

    # Horizon blocks under the sun.
    draw.rectangle((4 * s, 24 * s, 33 * s, 30 * s), fill=(14, 23, 38, 255))
    for bx, bw, bh in [(5, 6, 3), (12, 5, 5), (18, 6, 2), (25, 4, 4), (30, 4, 2)]:
        draw.rectangle((bx * s, (30 - bh) * s, (bx + bw) * s, 30 * s),
                       fill=(46, 74, 104, 255))
    draw.rectangle((4 * s, 24 * s, 33 * s, 25 * s), fill=HOME_GOLD + (110,))

    # Wordmark, same 5x7 pixel font as the home skin. `_mask_text` works in its
    # own scale, so the multiplier is `pixel scale * canvas scale`.
    for text, ty, scale, color, max_w in [
        ("NASCER DO SOL", 4, 2 * s, HOME_GOLD_LIGHT, 100 * s),
        ("MINECRAFT SERVER", 21, 1 * s, (185, 199, 218), 100 * s),
    ]:
        mask = _mask_text(text, scale=scale, max_width=max_w)
        _blit_mask(img, mask, 38 * s, ty * s, color + (255,))

    img = img.resize((LOGO_W, LOGO_H), Image.LANCZOS)
    img.save(LOGO_OUT)
    print("logo.png %dx%d written" % (LOGO_W, LOGO_H))




if __name__ == "__main__":
    main()
    draw_home()
    draw_admin()
    draw_logo()
