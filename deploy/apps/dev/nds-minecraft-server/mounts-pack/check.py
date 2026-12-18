#!/usr/bin/env python3
"""Confere a paridade entre o catálogo do jar e os dois packs.

## Por que este arquivo existe

O item do Java precisa de **três** arquivos no pack para não virar cubo roxo:
a textura, a definição (`items/<id>.json`, que o `item_model` referencia) e o
modelo (`models/item/<id>.json`). No celular o Geyser precisa do mapping e da
textura no atlas Bedrock. Nada disso é compilado junto: é fácil adicionar um
item no `Items.java`, esquecer um dos três arquivos e só descobrir quando um
jogador reclama.

Este script lê os ids direto do `Items.java` e falha se algum não estiver nos
packs, ou se um JSON apontar para o namespace errado.

## Uso

    python3 check.py

Roda depois de `build.py` (Java) e de `bedrock-mounts-pack/build.py` (Bedrock).
"""

import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
JAVA_SRC = os.path.join(
    HERE, "..", "..", "..", "..", "..", "modules", "common", "src", "main", "java",
    "dev", "giomartins", "minecraft", "ndscommon", "Items.java",
)
BEDROCK_DIST = os.path.join(HERE, "..", "bedrock-mounts-pack", "dist")


def item_ids():
    """Os ids do catálogo, na ordem em que aparecem no Items.java."""
    with open(JAVA_SRC, encoding="utf-8") as handle:
        source = handle.read()
    return re.findall(r"add\(map,\s*([A-Z_]+),", source)


def read_json(path):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def main():
    failures = []
    missing = []
    ids = item_ids()
    if not ids:
        print("erro: nenhum id encontrado no Items.java", file=sys.stderr)
        return 1

    for ident in ids:
        name = ident.lower()
        png = os.path.join(HERE, "assets", "ndscommon", "textures", "item", name + ".png")
        definition = os.path.join(HERE, "assets", "ndscommon", "items", name + ".json")
        model = os.path.join(HERE, "assets", "ndscommon", "models", "item", name + ".json")
        for path in (png, definition, model):
            if not os.path.isfile(path):
                missing.append(f"{name}: falta {os.path.relpath(path, HERE)}")
                continue
        if os.path.isfile(definition):
            got = read_json(definition).get("model", {}).get("model")
            if got != f"ndscommon:item/{name}":
                failures.append(f"{name}: definição aponta para {got!r}")
        if os.path.isfile(model):
            got = read_json(model).get("textures", {}).get("layer0")
            if got != f"ndscommon:item/{name}":
                failures.append(f"{name}: modelo aponta para {got!r}")

    bedrock_pack = os.path.join(BEDROCK_DIST, "nds-mounts.mcpack")
    mapping_path = os.path.join(BEDROCK_DIST, "nds-mounts.json")
    if not os.path.isfile(mapping_path) or not os.path.isfile(bedrock_pack):
        missing.append("Bedrock: rode `python3 ../bedrock-mounts-pack/build.py`")
    else:
        mapping = read_json(mapping_path)
        mapped = {
            entry.get("model")
            for entries in mapping.get("items", {}).values()
            for entry in entries
        }
        for ident in ids:
            name = ident.lower()
            if f"ndscommon:{name}" not in mapped:
                failures.append(f"{name}: sem entrada no mapping do Geyser")

    if missing:
        for line in missing:
            print(f"FALTA  {line}", file=sys.stderr)
    if failures:
        for line in failures:
            print(f"ERRO   {line}", file=sys.stderr)
    if missing or failures:
        return 1

    print(f"ok: {len(ids)} itens com textura, definição, modelo e mapping")
    return 0


if __name__ == "__main__":
    sys.exit(main())
