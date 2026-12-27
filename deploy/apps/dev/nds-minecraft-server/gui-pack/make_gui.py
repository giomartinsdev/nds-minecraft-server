#!/usr/bin/env python3
"""Desenha o fundo do menu NDS (resource pack) — o "site" dentro do baú.

## O que este arquivo gera

`assets/nascerdosol/textures/gui/menu.png` — 176x222, a JANELA INTEIRA de um
container de 54 slots (a área do baú + o inventário do jogador embaixo). É o
glyph que o plugin coloca no título do inventário.

`assets/nascerdosol/font/gui.json` (escrito à mão, não por este script) — o
provider de fonte que transforma esse PNG num caractere (`U+E000`) e define os
dois "espaços negativos" que alinham a imagem com a janela:

- `U+E001` = -8px: o título do container começa em x=8; sem isso a arte
  começaria 8px à direita da borda.
- `U+E002` = -165px: depois do glyph (176px + 1px de avanço) o cursor está em
  x=177; voltar 165 coloca o nome da página em x=12, dentro do cabeçalho.

`ascent: 13` põe o topo da imagem no topo da janela: a linha do título começa
em y=6 e a baseline em y=13, então `topo = 13 - 13 = 0`.

## Geometria (medida na generic_54.png da 1.21.8)

- janela: 176x222
- cabeçalho (desenhado aqui): 0..17; o título do jogo cai em y 6..13
- 6 fileiras do baú: y 18..123, passo 18, célula 16x16, x 8..167
- rótulo "Inventory" do vanilla: x=8, y=128..135 — o jogo desenha DEPOIS do
  glyph, então o pill claro em 125..137 (só atrás do texto, não a largura
  toda) existe pra ele ficar legível: #404040 sobre fundo claro
- inventário do jogador: 3 fileiras em 140/158/176 e a hotbar em 198
- rodapé: 214..221

## Por que células desenhadas

O glyph cobre a textura vanilla, então os quadradinhos de slot somem. As
células aqui seguem o grid exato do vanilla e são só um "card" escuro: o ícone
do item cai no centro e continua lendo bem.

Rode com Pillow: `/usr/bin/python3 make_gui.py`
"""

import os

from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/menu.png")
HOME_OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/nds_home.png")

W, H = 176, 222
HEADER = 18
CHEST = 126
SCALE = 4  # desenha em 4x e reduz: cantos e curvas ficam menos serrilhados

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

    # Corpo: brilho quente no topo, como o sol entrando pela esquerda. Um disco
    # borrado, não elipses concêntricas: as bordas em degrau de 60 elipses
    # viravam uma faixa diagonal visível atravessando o inventário.
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(glow).ellipse(
        (-120 * s, -90 * s, 150 * s, 110 * s), fill=AMBER + (44,)
    )
    glow = glow.filter(ImageFilter.GaussianBlur(14 * s))
    img.alpha_composite(glow)

    # Marca d'água: um arco de sol grande, quase invisível, atrás do conteúdo.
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

    # Tudo o que é translúcido vai numa camada própria: `ImageDraw` ESCREVE o
    # RGBA (não compõe), então desenhar `(0,0,0,46)` direto no PNG abriria um
    # buraco de 82% de transparência na célula em vez de escurecê-la.
    over = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    od = ImageDraw.Draw(over)
    cells(od, [18, 36, 54, 72, 90, 108, 140, 158, 176, 198])

    # Cabeçalho: faixa mais escura, separada por um fio âmbar.
    od.rectangle((0, 0, w - 1, (HEADER - 2) * s), fill=(12, 9, 7, 216))
    od.rectangle((0, (HEADER - 1) * s, w - 1, HEADER * s - 1), fill=LINE + (255,))
    od.rectangle((10 * s, (HEADER - 1) * s, 78 * s, HEADER * s - 1), fill=AMBER + (225,))

    # O rótulo "Inventory" (#404040, x=8, y=128) é desenhado PELO CLIENTE em
    # cima da arte. Em vez da faixa de largura total — que parecia uma barra
    # quebrada cortando o painel —, um pill curto atrás do texto, e só ele.
    od.rounded_rectangle(
        (6 * s, (CHEST - 1) * s, 70 * s, (CHEST + 11) * s),
        radius=3 * s,
        fill=STRIP + (255,),
    )
    od.rectangle((6 * s, (CHEST - 1) * s, 70 * s, CHEST * s - 1), fill=AMBER + (70,))

    # Barra vertical fina na margem esquerda: a "navegação" do site.
    od.rectangle((4 * s, (HEADER + 6) * s, 5 * s - 1, (CHEST - 8) * s), fill=AMBER + (46,))
    od.rectangle(
        (4 * s, (HEADER + 6) * s, 5 * s - 1, (HEADER + 28) * s), fill=AMBER + (190,)
    )

    # Rodapé: dois traços âmbar, como um site.
    od.rectangle((10 * s, (H - 7) * s, 34 * s, (H - 7) * s + 1 * s - 1), fill=AMBER + (46,))
    od.rectangle(
        ((W - 34) * s, (H - 7) * s, (W - 10) * s, (H - 7) * s + 1 * s - 1),
        fill=AMBER + (46,),
    )
    img.alpha_composite(over)

    # Cantos arredondados de verdade: o cabeçalho é um retângulo de largura
    # total, então sem esta máscara ele sairia pelos cantos do painel.
    rounded = rounded_mask((w, h), 4 * s)
    img.putalpha(Image.composite(img.getchannel("A"), Image.new("L", (w, h), 0), rounded))

    draw = ImageDraw.Draw(img, "RGBA")
    # Borda e brilho interno, por último, já dentro do recorte.
    draw.rounded_rectangle((0, 0, w - 1, h - 1), radius=4 * s, outline=LINE + (255,), width=1 * s)
    draw.line((2 * s, 1 * s, w - 2 * s, 1 * s), fill=(98, 72, 50, 255), width=1 * s)

    img = img.resize((W, H), Image.LANCZOS)
    img.save(OUT)
    print("menu.png 176x222 escrito")


# ---------------------------------------------------------------------------
# Menu inicial (/nds) — painel azul-ardósia, moldura dourada, título
# "NASCER DO SOL" e grade 3x3 de cards. O glyph tem o mesmo tamanho 176x222
# do menu genérico, mas é usado só na tela `nds`: as outras telas continuam
# com a pele de site (menu.png), sem herdar os cards da home.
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

# Fonte bitmap 3x5 (I tem 1 coluna), desenhada no pixel para ficar nítida no
# GUI do Minecraft. `scale` amplia o bloco de pixels; `max_width` nunca corta
# o texto, apenas aperta na horizontal quando passa da largura do card.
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
    # Acento em cima: uma linha extra com o traço.
    accent = "010"[-wide:] if wide >= 3 else "0"
    if ch == "Õ":
        accent = "101"[-wide:] if wide >= 3 else "0"
    return (accent,) + rows


def _mask_text(text, scale=1, max_width=None):
    """Máscara 1-bit do texto pixelado, sem padding e opcionalmente apertada."""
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
        # Só a largura encolhe: preservar a altura mantém as letras legíveis.
        mask = mask.resize((max_width, mask.height), Image.NEAREST)
        mask = mask.point(lambda a: 255 if a >= 128 else 0)
    box = mask.getbbox()
    if box:
        mask = mask.crop(box)
    return mask



# Fonte 5x7 do título grande (só as letras de "NASCER DO SOL"): o título tem
# espaço no cabeçalho para o dobro de pixels, então usa o alfabeto normal.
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
    """Cantoneira dourada em L nos quatro cantos de um retângulo."""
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
        # brilho curto no canto
        draw.rectangle(
            (min(x, x + sx * thick * s), min(y, y + sy * thick * s),
             max(x, x + sx * thick * s), max(y, y + sy * thick * s)),
            fill=HOME_GOLD_LIGHT + (255,),
        )
        # sombra interna do L
        draw.point((x + sx * 2 * s, y + sy * thick * s), fill=gd)


def draw_home():
    s = SCALE
    w, h = W * s, H * s
    img = gradient((w, h), HOME_SLATE_TOP, HOME_SLATE_BOTTOM)

    # Brilho suave no topo (luz do sol) e vinheta leve nas bordas.
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(glow).ellipse(
        (-80 * s, -110 * s, 230 * s, 130 * s), fill=(255, 206, 120, 38)
    )
    glow = glow.filter(ImageFilter.GaussianBlur(16 * s))
    img.alpha_composite(glow)

    over = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    od = ImageDraw.Draw(over)

    # Cabeçalho da home: faixa um pouco mais escura, com fio dourado embaixo.
    od.rectangle((0, 0, w - 1, 16 * s), fill=(35, 46, 70, 150))
    od.rectangle((0, 16 * s, w - 1, 17 * s), fill=HOME_GOLD_DARK + (220,))
    od.rectangle((0, 17 * s, w - 1, 18 * s - 1), fill=HOME_INK + (230,))

    # Cards 3x3: cada card ocupa 3 colunas x 2 fileiras de slots (52x34 px),
    # e o item clicável fica no slot de cima, centralizado na coluna do meio.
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
            # Faixa escura do rótulo, como uma plaquinha no pé do card.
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

    # Moldura dourada externa: cantoneiras grandes nos 4 cantos + fio fino.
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

    # Cantoneiras menores em cada card.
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

    # Inventário do jogador: células discretas para os slots vanilla não
    # parecerem buracos no painel; a faixa do "Inventory" continua legível.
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
    # Fio dourado antes do rodapé.
    idraw.line((10 * s, 216 * s, (W - 10) * s, 216 * s), fill=HOME_GOLD_DARK + (130,), width=s)
    img.alpha_composite(inv)

    # Recorte arredondado dos cantos externos.
    rounded = rounded_mask((w, h), 4 * s)
    img.putalpha(Image.composite(img.getchannel("A"), Image.new("L", (w, h), 0), rounded))

    img = img.resize((W, H), Image.LANCZOS)

    # Título dourado em bloco, no cabeçalho.
    tm = _title_mask(HOME_TITLE, 2)
    tx = (W - tm.width) // 2
    ty = 1
    # sombra 3D (laranja/escuro) e contorno
    for dx, dy, col in [
        (-1, 0, HOME_INK), (1, 0, HOME_INK), (0, -1, HOME_INK), (0, 1, HOME_INK),
        (1, 2, HOME_GOLD_DARK), (2, 2, HOME_GOLD_DARK),
    ]:
        _blit_mask(img, tm, tx + dx, ty + dy, col + (255,))
    _blit_mask(img, tm, tx, ty, HOME_GOLD_LIGHT + (255,))
    # brilho superior
    hi = tm.copy()
    hpx = hi.load()
    for yy in range(hi.height):
        for xx in range(hi.width):
            if yy > hi.height // 2:
                hpx[xx, yy] = 0
    _blit_mask(img, hi, tx, ty, (255, 247, 196) + (255,))

    # Rótulos dos cards, centralizados na plaquinha de baixo.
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
    print("nds_home.png 176x222 escrito")


if __name__ == "__main__":
    main()
    draw_home()
