#!/usr/bin/env python3
"""Gera o pack JAVA (CraftEngine) dos baús melhorados, pipe e wrench.

Mesmo contrato do mounts-pack: para cada item customizado existem TRÊS arquivos
em `resourcepack/assets/ndschestsimprovements/`:

    items/<id>.json       definição do item_model (1.21.4+)
    models/item/<id>.json modelo 3D/item
    textures/item/<id>.png textura/ícone (também usada no pack Bedrock)

O namespace TEM que ser `ndschestsimprovements`: é o que
`new NamespacedKey(plugin, id)` produz a partir do nome do plugin no Paper.

Arte original inspirada no visual do Iron Chests (baús metálicos por tier,
com tampa, cantoneiras e trava) e do plugin Pipes (tubos finos com flanges).
Nenhum asset de terceiros é copiado: os modelos e texturas são gerados aqui de
forma determinística. Além dos itens de mão, o script gera os modelos de bloco
usados pelo ItemDisplay dos baús melhorados e as peças do pipe (núcleo e braço).
"""
import json
import os
import shutil
import struct
import zlib

HERE = os.path.dirname(os.path.abspath(__file__))
NS = "ndschestsimprovements"
ASSETS = os.path.join(HERE, "resourcepack", "assets", NS)
PACK_VERSION = "1.1"

# id, nome, paleta (base, dark, light, accent, latch), CMD
ITEMS = [
    ("chest_copper", "Baú de Cobre",
     ((184, 115, 66), (92, 52, 30), (244, 184, 124), (198, 126, 62), (226, 190, 128)), 7001),
    ("chest_iron", "Baú de Ferro",
     ((168, 175, 184), (74, 80, 90), (238, 243, 247), (140, 149, 160), (206, 214, 222)), 7002),
    ("chest_gold", "Baú de Ouro",
     ((247, 207, 64), (134, 91, 16), (255, 244, 174), (211, 157, 27), (255, 229, 112)), 7003),
    ("chest_diamond", "Baú de Diamante",
     ((78, 218, 226), (22, 104, 122), (218, 255, 255), (42, 168, 190), (162, 245, 250)), 7004),
    ("chest_netherite", "Baú de Netherita",
     ((72, 63, 75), (22, 18, 25), (146, 134, 154), (93, 62, 108), (118, 102, 128)), 7005),
    ("pipe", "Pipe", None, 7006),
    ("wrench", "Wrench", None, 7007),
]

PIPE_PALETTE = ((198, 122, 64), (104, 58, 30), (250, 194, 132), (126, 84, 46))
WRENCH_PALETTE = ((200, 60, 60), (90, 20, 20), (250, 200, 200))

# direções: nome, dx, dy, dz, rotação Y em graus, rotação Z em graus
PIPE_DIRS = [
    ("NORTH", 0, 0, -1, 90.0, 0.0),
    ("SOUTH", 0, 0, 1, -90.0, 0.0),
    ("EAST", 1, 0, 0, 0.0, 0.0),
    ("WEST", -1, 0, 0, 180.0, 0.0),
    ("UP", 0, 1, 0, 0.0, 90.0),
    ("DOWN", 0, -1, 0, 0.0, -90.0),
]


def png_bytes(pixels):
    """pixels: list of N rows of N (r,g,b,a) tuples (N=16)."""
    size = len(pixels)
    raw = b""
    for row in pixels:
        raw += b"\x00" + b"".join(bytes(px) for px in row)

    def chunk(kind, data):
        return (struct.pack(">I", len(data)) + kind + data +
                struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF))

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) +
            chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


def clamp(v):
    return max(0, min(255, int(v)))


def shade(c, amount):
    return (clamp(c[0] + amount), clamp(c[1] + amount), clamp(c[2] + amount), 255)


def rgba(c):
    return (clamp(c[0]), clamp(c[1]), clamp(c[2]), 255)


def metal_panel(base, dark, light, accent):
    """16x16 painel metálico com moldura, rebites e brilho sutil."""
    px = [[None] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            c = base
            # gradiente diagonal suave (aço escovado)
            delta = ((x * 3 + y * 5) % 11) - 5
            c = (clamp(base[0] + delta), clamp(base[1] + delta), clamp(base[2] + delta))
            # moldura escura de 1px
            if x == 0 or x == 15 or y == 0 or y == 15:
                c = dark
            # bisel superior/esquerdo claro
            elif x == 1 or y == 1:
                c = light
            elif x == 14 or y == 14:
                c = tuple(clamp(v - 18) for v in base)
            # faixa de metal/accent no topo e base
            elif y in (3, 12):
                c = accent
            elif y == 4:
                c = light
            elif y == 11:
                c = dark
            # rebites nos cantos internos
            elif (x, y) in ((2, 2), (13, 2), (2, 13), (13, 13)):
                c = light
            # parafusos com sombra
            elif (x, y) in ((3, 2), (14, 2), (3, 13), (14, 13),
                            (2, 3), (13, 3), (2, 14), (13, 14)):
                c = dark
            px[y][x] = rgba(c)
    return px


def chest_front(base, dark, light, accent, latch):
    px = metal_panel(base, dark, light, accent)
    # placa central da trava (o elemento 3D da trava fica por cima)
    for y in range(6, 12):
        for x in range(6, 10):
            if x in (6, 9) or y in (6, 11):
                px[y][x] = rgba(dark)
            else:
                px[y][x] = rgba(latch)
    # detalhe de fechadura
    px[8][7] = rgba(dark)
    px[8][8] = rgba(dark)
    px[9][7] = rgba(dark)
    px[9][8] = rgba(dark)
    px[7][7] = rgba(light)
    # brilho vertical no centro-esquerda
    for y in range(5, 11):
        px[y][5] = shade(px[y][5], 12)
    return px


def chest_top(base, dark, light, accent):
    px = metal_panel(base, dark, light, accent)
    # cruz/reforço central e brilho no topo
    for i in range(3, 13):
        px[7][i] = rgba(accent)
        px[8][i] = rgba(light)
    for i in range(4, 12):
        px[i][7] = rgba(accent)
        px[i][8] = rgba(dark)
    for x, y in ((3, 3), (12, 3), (3, 12), (12, 12)):
        px[y][x] = rgba(light)
    return px


def chest_latch(base, dark, light, accent, latch):
    px = [[None] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            c = latch
            if x in (0, 15) or y in (0, 15):
                c = dark
            elif x in (1, 2) or y == 1:
                c = light
            elif x == 14 or y == 14:
                c = accent
            elif x in (7, 8) and y in (5, 6, 9, 10):
                c = dark
            elif x in (7, 8) and y in (7, 8):
                c = dark
            px[y][x] = rgba(c)
    return px


def chest_icon(base, dark, light, accent, latch):
    """Ícone 16x16 de baú para inventário/Bedrock."""
    px = [[(0, 0, 0, 0)] * 16 for _ in range(16)]
    for y in range(2, 14):
        for x in range(1, 15):
            if y == 2:
                c = light if 2 <= x <= 13 else (0, 0, 0, 0)
            else:
                c = base
            if y in (1, 14) or x in (0, 15):
                c = dark
            if y == 6:
                c = dark
            elif y == 7:
                c = light
            if x in (1, 14):
                c = dark
            if (x, y) in ((2, 3), (13, 3), (2, 11), (13, 11)):
                c = light
            if y in (2, 13) and 1 <= x <= 14:
                c = dark
            if x in (1, 14) and 1 <= y <= 14:
                c = dark
            px[y][x] = rgba(c)
    # tampa superior mais clara
    for x in range(2, 14):
        px[2][x] = rgba(light)
        px[3][x] = rgba(base)
        px[4][x] = rgba(accent)
        px[5][x] = rgba(base)
    # corpo
    for y in range(8, 13):
        for x in range(2, 14):
            px[y][x] = rgba(base if (x + y) % 5 else accent)
    # base escura e trava central
    for x in range(1, 15):
        px[13][x] = rgba(dark)
        px[1][x] = rgba(dark) if x not in (1, 14) else (0, 0, 0, 0)
    for y in range(6, 10):
        for x in range(7, 9):
            px[y][x] = rgba(latch if y not in (7,) else light)
    px[8][7] = rgba(dark)
    px[8][8] = rgba(dark)
    # contorno transparente
    for y in range(16):
        for x in range(16):
            if px[y][x][3] and (x == 0 or x == 15 or y == 0 or y == 15):
                px[y][x] = (0, 0, 0, 0)
    return px


def pipe_pixels(base, dark, light, accent):
    px = [[None] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            c = base
            delta = ((x * 7 + y * 3) % 9) - 4
            c = (clamp(base[0] + delta), clamp(base[1] + delta), clamp(base[2] + delta))
            if y in (0, 15) or x in (0, 15):
                c = dark
            elif y in (1, 14):
                c = light
            elif y in (4, 11):
                c = accent
            elif y == 5:
                c = light
            elif y == 10:
                c = dark
            elif x in (7, 8):
                c = light if x == 7 else base
            px[y][x] = rgba(c)
    return px


def pipe_icon(base, dark, light, accent):
    px = [[(0, 0, 0, 0)] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            in_h = 5 <= y <= 10 and 1 <= x <= 14
            in_v = 5 <= x <= 10 and 1 <= y <= 14
            if not (in_h or in_v):
                continue
            c = base
            if in_h:
                if y in (5, 10):
                    c = dark
                elif y == 6:
                    c = light
                elif y in (8,):
                    c = accent
            if in_v:
                if x in (5, 10):
                    c = dark
                elif x == 6:
                    c = light
                elif x == 8:
                    c = accent
            # miolo mais claro
            if 7 <= x <= 8 and 7 <= y <= 8:
                c = light
            # flanges nas pontas
            if x in (1, 14) and 4 <= y <= 11:
                c = accent if y not in (4, 11) else dark
            if y in (1, 14) and 4 <= x <= 11:
                c = accent if x not in (4, 11) else dark
            px[y][x] = rgba(c)
    return px


def wrench_pixels(base, dark, light):
    px = [[(0, 0, 0, 0)] * 16 for _ in range(16)]

    def put(x, y, c):
        if 0 <= x < 16 and 0 <= y < 16:
            px[y][x] = rgba(c)

    # cabo diagonal grosso com contorno
    for t in range(2, 11):
        for w in (-1, 0, 1):
            x = t + w
            y = 12 - t + w // 2
            put(x, y, light if w == 0 else base)
            put(x + 1, y + 1, dark if w == 1 else base)
    # cabeça aberta
    for x in range(9, 14):
        for y in range(2, 7):
            if (x in (9, 13) and y in (3, 4, 5)) or (y in (2, 6) and 9 <= x <= 13):
                put(x, y, dark if (x in (9, 13) or y == 6) else base)
    for x in (10, 11, 12):
        put(x, 3, light)
    put(11, 4, (0, 0, 0, 0))
    put(12, 4, (0, 0, 0, 0))
    # detalhe do cabo
    for t in (4, 7):
        put(t, 12 - t, dark)
        put(t + 1, 13 - t, dark)
    return px


def face(texture, uv=(0, 0, 16, 16), cull=None):
    out = {"texture": texture, "uv": list(uv)}
    if cull:
        out["cullface"] = cull
    return out


def all_faces(texture="#all", cull=None):
    faces = {}
    for name in ("north", "south", "east", "west", "up", "down"):
        faces[name] = face(texture, cull=(name if name == cull else None))
    return faces


def box(from_, to_, faces):
    return {"from": list(from_), "to": list(to_), "faces": faces}


def chest_model(tier, double=False):
    textures = {
        "particle": f"{NS}:block/chest_{tier}_side",
        "side": f"{NS}:block/chest_{tier}_side",
        "front": f"{NS}:block/chest_{tier}_front",
        "top": f"{NS}:block/chest_{tier}_top",
        "latch": f"{NS}:block/chest_{tier}_latch",
    }
    body_faces = {
        "north": face("#front"),
        "south": face("#side"),
        "east": face("#side"),
        "west": face("#side"),
        "up": face("#top"),
        "down": face("#side"),
    }
    lid_faces = {
        "north": face("#front"),
        "south": face("#side"),
        "east": face("#side"),
        "west": face("#side"),
        "up": face("#top"),
        "down": face("#side"),
    }
    latch_faces = {
        "north": face("#latch"),
        "south": face("#latch"),
        "east": face("#latch"),
        "west": face("#latch"),
        "up": face("#latch"),
        "down": face("#latch"),
    }
    if double:
        # Modelo centrado no meio do baú duplo: largura 31px em X (-7.5..23.5).
        x0, x1 = -7.5, 23.5
        lx0, lx1 = -7.75, 23.75
        # faixa frontal (norte, z=0) continua no lado z menor
        body = box((x0, 0.0, 0.75), (x1, 10.2, 15.25), body_faces)
        lid = box((lx0, 10.2, 0.5), (lx1, 15.5, 15.5), lid_faces)
        latch = box((7.0, 7.4, 0.15), (9.0, 10.6, 1.35), latch_faces)
    else:
        body = box((0.75, 0.0, 0.75), (15.25, 10.2, 15.25), body_faces)
        lid = box((0.5, 10.2, 0.5), (15.5, 15.5, 15.5), lid_faces)
        latch = box((7.0, 7.4, 0.15), (9.0, 10.6, 1.35), latch_faces)
    return {
        "parent": "minecraft:block/block",
        "textures": textures,
        "elements": [body, lid, latch],
        "display": {
            "gui": {"rotation": [30, 225, 0], "translation": [0, 0, 0], "scale": [0.625, 0.625, 0.625]},
            "ground": {"rotation": [0, 0, 0], "translation": [0, 3, 0], "scale": [0.25, 0.25, 0.25]},
            "fixed": {"rotation": [0, 0, 0], "translation": [0, 0, 0], "scale": [0.5, 0.5, 0.5]},
            "thirdperson_righthand": {"rotation": [75, 45, 0], "translation": [0, 2.5, 0], "scale": [0.375, 0.375, 0.375]},
            "thirdperson_lefthand": {"rotation": [75, 45, 0], "translation": [0, 2.5, 0], "scale": [0.375, 0.375, 0.375]},
            "firstperson_righthand": {"rotation": [0, 45, 0], "translation": [0, 0, 0], "scale": [0.4, 0.4, 0.4]},
            "firstperson_lefthand": {"rotation": [0, 45, 0], "translation": [0, 0, 0], "scale": [0.4, 0.4, 0.4]},
        },
    }


def pipe_core_model():
    return {
        "parent": "minecraft:block/block",
        "textures": {"particle": f"{NS}:block/pipe", "all": f"{NS}:block/pipe"},
        "elements": [
            box((5, 5, 5), (11, 11, 11), all_faces("#all")),
        ],
    }


def pipe_arm_model(direction):
    """Um braço do pipe apontando para `direction` (coordenadas do modelo, centro em 8)."""
    if direction == "EAST":
        elems = [
            box((8, 5, 5), (14.25, 11, 11), all_faces("#all")),
            box((14.25, 3.25, 3.25), (16, 12.75, 12.75), all_faces("#all")),
        ]
    elif direction == "WEST":
        elems = [
            box((1.75, 5, 5), (8, 11, 11), all_faces("#all")),
            box((0, 3.25, 3.25), (1.75, 12.75, 12.75), all_faces("#all")),
        ]
    elif direction == "SOUTH":
        elems = [
            box((5, 5, 8), (11, 11, 14.25), all_faces("#all")),
            box((3.25, 3.25, 14.25), (12.75, 12.75, 16), all_faces("#all")),
        ]
    elif direction == "NORTH":
        elems = [
            box((5, 5, 1.75), (11, 11, 8), all_faces("#all")),
            box((3.25, 3.25, 0), (12.75, 12.75, 1.75), all_faces("#all")),
        ]
    elif direction == "UP":
        elems = [
            box((5, 8, 5), (11, 14.25, 11), all_faces("#all")),
            box((3.25, 14.25, 3.25), (12.75, 16, 12.75), all_faces("#all")),
        ]
    elif direction == "DOWN":
        elems = [
            box((5, 1.75, 5), (11, 8, 11), all_faces("#all")),
            box((3.25, 0, 3.25), (12.75, 1.75, 12.75), all_faces("#all")),
        ]
    else:
        raise ValueError(direction)
    return {
        "parent": "minecraft:block/block",
        "textures": {"particle": f"{NS}:block/pipe", "all": f"{NS}:block/pipe"},
        "elements": elems,
    }


def pipe_item_model():
    return {
        "parent": "minecraft:block/block",
        "textures": {"particle": f"{NS}:block/pipe", "all": f"{NS}:block/pipe"},
        "elements": [
            box((5, 5, 5), (11, 11, 11), all_faces("#all")),
            box((0, 5, 5), (8, 11, 11), all_faces("#all")),
            box((0, 3.25, 3.25), (1.75, 12.75, 12.75), all_faces("#all")),
            box((8, 5, 5), (16, 11, 11), all_faces("#all")),
            box((14.25, 3.25, 3.25), (16, 12.75, 12.75), all_faces("#all")),
            box((5, 5, 0), (11, 11, 8), all_faces("#all")),
            box((3.25, 3.25, 0), (12.75, 12.75, 1.75), all_faces("#all")),
            box((5, 5, 8), (11, 11, 16), all_faces("#all")),
            box((3.25, 3.25, 14.25), (12.75, 12.75, 16), all_faces("#all")),
        ],
        "display": {
            "gui": {"rotation": [30, 225, 0], "translation": [0, 0, 0], "scale": [0.625, 0.625, 0.625]},
            "ground": {"rotation": [0, 0, 0], "translation": [0, 3, 0], "scale": [0.25, 0.25, 0.25]},
            "fixed": {"rotation": [0, 0, 0], "translation": [0, 0, 0], "scale": [0.5, 0.5, 0.5]},
            "thirdperson_righthand": {"rotation": [75, 45, 0], "translation": [0, 2.5, 0], "scale": [0.375, 0.375, 0.375]},
            "thirdperson_lefthand": {"rotation": [75, 45, 0], "translation": [0, 2.5, 0], "scale": [0.375, 0.375, 0.375]},
            "firstperson_righthand": {"rotation": [0, 45, 0], "translation": [0, 0, 0], "scale": [0.4, 0.4, 0.4]},
            "firstperson_lefthand": {"rotation": [0, 45, 0], "translation": [0, 0, 0], "scale": [0.4, 0.4, 0.4]},
        },
    }


def write(path, content, binary=False):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    mode = "wb" if binary else "w"
    with open(path, mode) as f:
        f.write(content)


def write_json(path, obj):
    write(path, json.dumps(obj, indent=2, ensure_ascii=False) + "\n")


def item_def(item_id, model=None):
    model = model or f"item/{item_id}"
    write_json(os.path.join(ASSETS, "items", item_id + ".json"),
               {"model": {"type": "minecraft:model", "model": f"{NS}:{model}"}})


def main():
    if os.path.isdir(ASSETS):
        shutil.rmtree(ASSETS)
    write(os.path.join(HERE, "pack.yml"),
          "author: gio\nversion: " + PACK_VERSION +
          "\ndescription: NDS - baús melhorados, pipes e wrench\n"
          f"namespace: {NS}\nenable: true\n")

    for item_id, name, palette, cmd in ITEMS:
        if item_id.startswith("chest_"):
            tier = item_id[len("chest_"):]
            base, dark, light, accent, latch = palette
            write(os.path.join(ASSETS, "textures", "block", f"chest_{tier}_side.png"),
                  png_bytes(metal_panel(base, dark, light, accent)), binary=True)
            write(os.path.join(ASSETS, "textures", "block", f"chest_{tier}_front.png"),
                  png_bytes(chest_front(base, dark, light, accent, latch)), binary=True)
            write(os.path.join(ASSETS, "textures", "block", f"chest_{tier}_top.png"),
                  png_bytes(chest_top(base, dark, light, accent)), binary=True)
            write(os.path.join(ASSETS, "textures", "block", f"chest_{tier}_latch.png"),
                  png_bytes(chest_latch(base, dark, light, accent, latch)), binary=True)
            write(os.path.join(ASSETS, "textures", "item", item_id + ".png"),
                  png_bytes(chest_icon(base, dark, light, accent, latch)), binary=True)
            write_json(os.path.join(ASSETS, "models", "block", f"chest_{tier}.json"),
                       chest_model(tier))
            write_json(os.path.join(ASSETS, "models", "item", item_id + ".json"),
                       {"parent": f"{NS}:block/chest_{tier}"})
            item_def(item_id)
            double_id = f"chest_{tier}_double"
            write_json(os.path.join(ASSETS, "models", "block", double_id + ".json"),
                       chest_model(tier, double=True))
            write_json(os.path.join(ASSETS, "models", "item", double_id + ".json"),
                       {"parent": f"{NS}:block/{double_id}"})
            item_def(double_id)
        elif item_id == "pipe":
            base, dark, light, accent = PIPE_PALETTE
            write(os.path.join(ASSETS, "textures", "block", "pipe.png"),
                  png_bytes(pipe_pixels(base, dark, light, accent)), binary=True)
            write(os.path.join(ASSETS, "textures", "item", "pipe.png"),
                  png_bytes(pipe_icon(base, dark, light, accent)), binary=True)
            write_json(os.path.join(ASSETS, "models", "block", "pipe_core.json"), pipe_core_model())
            write_json(os.path.join(ASSETS, "models", "block", "pipe_item.json"), pipe_item_model())
            write_json(os.path.join(ASSETS, "models", "item", "pipe.json"),
                       {"parent": f"{NS}:block/pipe_item"})
            write_json(os.path.join(ASSETS, "models", "item", "pipe_core.json"),
                       {"parent": f"{NS}:block/pipe_core"})
            item_def("pipe")
            item_def("pipe_core")
            for direction, *_ in PIPE_DIRS:
                arm_id = f"pipe_arm_{direction.lower()}"
                write_json(os.path.join(ASSETS, "models", "block", arm_id + ".json"),
                           pipe_arm_model(direction))
                write_json(os.path.join(ASSETS, "models", "item", arm_id + ".json"),
                           {"parent": f"{NS}:block/{arm_id}"})
                item_def(arm_id)
        else:
            base, dark, light = WRENCH_PALETTE
            write(os.path.join(ASSETS, "textures", "item", "wrench.png"),
                  png_bytes(wrench_pixels(base, dark, light)), binary=True)
            write_json(os.path.join(ASSETS, "models", "item", "wrench.json"),
                       {"parent": "minecraft:item/generated",
                        "textures": {"layer0": f"{NS}:item/wrench"}})
            item_def("wrench")

    required = []
    for item_id, *_ in ITEMS:
        required += [f"items/{item_id}.json", f"models/item/{item_id}.json",
                     f"textures/item/{item_id}.png"]
    required += ["items/pipe_core.json", "models/item/pipe_core.json",
                 "models/block/pipe_core.json", "models/block/pipe_item.json",
                 "textures/block/pipe.png"]
    for direction, *_ in PIPE_DIRS:
        arm_id = f"pipe_arm_{direction.lower()}"
        required += [f"items/{arm_id}.json", f"models/item/{arm_id}.json",
                     f"models/block/{arm_id}.json"]
    for tier in ("copper", "iron", "gold", "diamond", "netherite"):
        double_id = f"chest_{tier}_double"
        required += [f"models/block/chest_{tier}.json",
                     f"models/block/{double_id}.json",
                     f"items/{double_id}.json",
                     f"models/item/{double_id}.json",
                     f"textures/block/chest_{tier}_side.png",
                     f"textures/block/chest_{tier}_front.png",
                     f"textures/block/chest_{tier}_top.png",
                     f"textures/block/chest_{tier}_latch.png"]
    for rel in required:
        path = os.path.join(ASSETS, rel)
        if not os.path.isfile(path):
            raise SystemExit(f"faltando {path}")
    print(f"{NS}: {len(ITEMS)} itens + modelos 3D e peças de pipe gerados em {HERE}")


if __name__ == "__main__":
    main()
