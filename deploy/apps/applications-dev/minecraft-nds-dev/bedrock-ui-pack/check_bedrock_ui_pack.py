#!/usr/bin/env python3
"""Confere que todo ícone que o menu pode pedir existe no pack Bedrock.

O defeito que este teste persegue é silencioso: um `model` cujo PNG não está no
pack vira **cubo roxo e preto** no celular (a textura faltando), não um erro.
Aconteceu com `heart_of_the_sea` e `bell` no mapa por material, e aconteceria de
novo se a prancha ganhasse um ícone que ninguém empacotou.

## O que ele compara

1. todo `icons/<file>` referenciado no código (API Go, plugin Java, seed SQL)
   tem `textures/items/<file>.png` dentro do `.mcpack`;
2. todo PNG da prancha está no `.mcpack` (o inverso: nada ficou de fora);
3. `backpack` está lá — o ícone da mochila, que é fácil de esquecer porque
   não é um `coracao_*`.

## Rodar

    python3 build_bedrock_ui_pack.py --out dist
    python3 check_bedrock_ui_pack.py dist/nds-ui.mcpack

Sai com código 1 e a lista dos que faltam, para dar para colar no chat.
"""

import argparse
import json
import os
import re
import subprocess
import sys
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
# bedrock-ui-pack → minecraft-nds-dev → applications-dev → apps → k8s → raiz
REPO = os.path.normpath(os.path.join(HERE, "..", "..", "..", "..", ".."))
ICONS_DIR = os.path.normpath(
    os.path.join(HERE, "..", "gui-pack", "assets", "nascerdosol", "textures", "item", "icons")
)
# Onde o menu pode nomear um ícone. Os três cobrem fontes diferentes: a API
# decide o `model` (Go), o plugin o traduz em path (Java) e o seed escreve as
# linhas do menu (SQL).
SOURCES = [
    "apps/minecraft-api/internal",
    "apps/minecraft-plugin/src",
    "apps/minecraft-api/internal/postgres/seed.sql",
]
MODEL_RE = re.compile(r"icons/[a-z0-9_]+")


def referenced():
    """{nome do arquivo} que o código pode pedir como `icons/<nome>`."""
    out = set()
    for rel in SOURCES:
        path = os.path.join(REPO, rel)
        if not os.path.exists(path):
            continue
        files = [path] if os.path.isfile(path) else []
        if os.path.isdir(path):
            for root, _, names in os.walk(path):
                for name in names:
                    if name.endswith((".go", ".java", ".sql")):
                        files.append(os.path.join(root, name))
        for f in files:
            with open(f, encoding="utf-8", errors="replace") as fh:
                for m in MODEL_RE.findall(fh.read()):
                    out.add(m[len("icons/"):])
    return out


def shipped(pack_path):
    with zipfile.ZipFile(pack_path) as zf:
        names = zf.namelist()
    return {n[len("textures/items/"):-len(".png")]
            for n in names if n.startswith("textures/items/") and n.endswith(".png")}


def bench():
    if not os.path.isdir(ICONS_DIR):
        raise SystemExit(f"não achei a prancha em {ICONS_DIR}")
    return {n[:-len(".png")] for n in os.listdir(ICONS_DIR) if n.endswith(".png")}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("pack", nargs="?",
                    default=os.path.join(HERE, "dist", "nds-ui.mcpack"))
    args = ap.parse_args()
    if not os.path.exists(args.pack):
        raise SystemExit(f"pack não encontrado: {args.pack} (rode build_bedrock_ui_pack.py)")

    have = shipped(args.pack)
    want = referenced()
    board = bench()

    missing = sorted(want - have)
    absent = sorted(board - have)
    extra = sorted(have - board - {"pack_icon"})

    problems = []
    # `pack_icon` é o ícone do pacote (não é um botão) e não vem da prancha.
    if missing:
        problems.append("o plugin pode pedir mas o pack não tem: " + ", ".join(missing))
    if absent:
        problems.append("está na prancha mas não no pack: " + ", ".join(absent))
    if "backpack" not in have:
        problems.append("o ícone da mochila (backpack) não está no pack")
    if extra:
        problems.append("no pack sem estar na prancha: " + ", ".join(extra))

    # O outro lado do pack: o mapeamento do Geyser. Um item real com ícone no
    # pack e sem definição aqui vira o item vanilla no celular (a mochila
    # apareceria como um baú comum, sem erro nenhum).
    mapping_path = os.path.join(os.path.dirname(args.pack), "nds-ui.json")
    if os.path.exists(mapping_path):
        with open(mapping_path, encoding="utf-8") as fh:
            mapping = json.load(fh)
        mapped = set()
        for base, defs in (mapping.get("items") or {}).items():
            for d in defs:
                if d.get("model", "").startswith("nascerdosol:icons/"):
                    mapped.add(d["model"][len("nascerdosol:icons/"):])
                # A chave do atlas tem que existir no item_texture.json, senão
                # o item fica sem ícone (e o Geyser não avisa).
                icon = (d.get("bedrock_options") or {}).get("icon")
                if icon and icon not in {f"nds.{n}" for n in have}:
                    problems.append(f"mapping aponta para um ícone fora do atlas: {icon} ({base})")
        for name in sorted(reals()):
            if name not in mapped:
                problems.append(f"item real sem definição no Geyser: {name}")
        if mapped - have:
            problems.append("mapping para ícone ausente no pack: " + ", ".join(sorted(mapped - have)))
    elif reals():
        problems.append(f"item real sem mapeamento do Geyser (esperado {mapping_path})")

    if problems:
        for p in problems:
            print("FALHOU:", p)
        return 1

    print(f"ok: {len(have)} texturas, {len(want)} nomes referenciados no código, "
          f"{len(board)} na prancha")
    return 0


def reals():
    """Nomes de itens reais (inventário) que o pack mapeia — vêm do builder."""
    sys.path.insert(0, HERE)
    import build_bedrock_ui_pack as b  # noqa: PLC0415

    return set(b.ITEM_MODELS)


if __name__ == "__main__":
    sys.exit(main())
