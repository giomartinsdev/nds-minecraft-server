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

from PIL import Image, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "assets/nascerdosol/textures/gui/menu.png")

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


if __name__ == "__main__":
    main()
