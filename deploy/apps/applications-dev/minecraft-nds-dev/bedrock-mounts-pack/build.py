#!/usr/bin/env python3
"""Monta o pack Bedrock e o mapping do Geyser para as montarias.

## Por que existem DOIS artefatos

O pack Java (CraftEngine) usa `minecraft:item_model`, que o Bedrock não
conhece, e o Geyser **não converte** pack Java para Bedrock. No celular, então:

- `nds-mounts.mcpack` — as texturas 16x16 no atlas de itens, instalado em
  `plugins/Geyser-Spigot/packs/`;
- `nds-mounts.json` — o mapping `custom_mappings`, que ensina o Geyser a trocar
  o item Java (material + `item_model` + CMD) pelo item Bedrock.

Sem o mapping, a sela de ouro no celular é uma sela comum; sem o pack, o item
some na textura faltando.

## Como o Java identifica o item

`NDSCommon` aplica `item_model = ndscommon:<id>` e um `custom_model_data`
estável. O mapping casa pelo MODELO, o mesmo critério da mochila do `/nds` — o
CMD fica como segunda chave para um cliente que só entenda o vocabulário v1.

## Gerar e publicar

    python3 build.py
    # -> dist/nds-mounts.mcpack
    # -> dist/nds-mounts.json

O initContainer `bedrock-mounts-pack` copia os dois em todo boot. **Suba
PACK_VERSION a cada mudança de conteúdo**: o cliente Bedrock guarda por
UUID+versão e reaproveita o cache.
"""

import json
import os
import shutil
import uuid
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
JAVA_PACK = os.path.join(HERE, "..", "mounts-pack")
TEXTURES = os.path.join(JAVA_PACK, "assets", "ndscommon", "textures", "item")
DIST = os.path.join(HERE, "dist")

PACK_UUID_NS = uuid.UUID("2f7a9c33-51d8-4b6e-9c04-7a1e5b3d8e21")
PACK_NAME = "NDS Montarias"
PACK_VERSION = [1, 0, 0]

# (id no pack, material Java base, nome exibido no Bedrock).
ITEMS = [
    ("gold_saddle", "minecraft:saddle", "Sela de Ouro"),
    ("diamond_saddle", "minecraft:saddle", "Sela de Diamante"),
    ("supreme_apple", "minecraft:apple", "Maçã Dourada Suprema"),
    ("golden_seed", "minecraft:wheat_seeds", "Semente de Ouro"),
    ("golden_wheat", "minecraft:wheat", "Trigo Dourado"),
    ("golden_bone", "minecraft:bone", "Osso Dourado"),
    ("golden_honeycomb", "minecraft:honeycomb", "Favo Dourado"),
    ("golden_kelp", "minecraft:seagrass", "Alga Dourada"),
    ("star_membrane", "minecraft:phantom_membrane", "Membrana Estelar"),
]


def build():
    os.makedirs(DIST, exist_ok=True)
    build_dir = os.path.join(DIST, "pack")
    if os.path.isdir(build_dir):
        shutil.rmtree(build_dir)
    items_dir = os.path.join(build_dir, "textures", "items")
    os.makedirs(items_dir, exist_ok=True)

    manifest = {
        "format_version": 2,
        "header": {
            "name": PACK_NAME,
            "description": "Selas e itens de doma do Nascer do Sol.",
            "uuid": str(uuid.uuid5(PACK_UUID_NS, "header")),
            "version": PACK_VERSION,
            "min_engine_version": [1, 21, 0],
        },
        "modules": [
            {
                "type": "resources",
                "uuid": str(uuid.uuid5(PACK_UUID_NS, "resources")),
                "version": PACK_VERSION,
            }
        ],
    }
    with open(os.path.join(build_dir, "manifest.json"), "w") as handle:
        json.dump(manifest, handle, indent=2, ensure_ascii=False)
        handle.write("\n")

    texture_data = {}
    for item_id, _, _ in ITEMS:
        source = os.path.join(TEXTURES, item_id + ".png")
        if not os.path.isfile(source):
            raise SystemExit(f"textura ausente: {source}")
        shutil.copyfile(source, os.path.join(items_dir, item_id + ".png"))
        texture_data[f"nds.{item_id}"] = {"textures": [f"textures/items/{item_id}"]}

    with open(os.path.join(build_dir, "textures", "item_texture.json"), "w") as handle:
        json.dump(
            {
                "resource_pack_name": "nds_mounts",
                "texture_name": "atlas.items",
                "texture_data": texture_data,
            },
            handle,
            indent=2,
        )
        handle.write("\n")

    mcpack = os.path.join(DIST, "nds-mounts.mcpack")
    with zipfile.ZipFile(mcpack, "w", zipfile.ZIP_DEFLATED) as archive:
        for root, _, files in os.walk(build_dir):
            for name in sorted(files):
                path = os.path.join(root, name)
                archive.write(path, os.path.relpath(path, build_dir))

    mapping = {"format_version": 2, "items": {}}
    for item_id, material, display in ITEMS:
        mapping["items"].setdefault(material, []).append(
            {
                "type": "definition",
                "model": f"ndscommon:{item_id}",
                "bedrock_identifier": f"nds:{item_id}",
                "display_name": display,
                "bedrock_options": {
                    "icon": f"nds.{item_id}",
                    "creative_category": "items",
                },
            }
        )

    mapping_path = os.path.join(DIST, "nds-mounts.json")
    with open(mapping_path, "w") as handle:
        json.dump(mapping, handle, indent=2, ensure_ascii=False)
        handle.write("\n")

    # A árvore intermediária não precisa ir para o git: o initContainer copia o
    # `.mcpack` (que já é o zip) e o mapping. Deixar `dist/pack/` para trás
    # sujaria o status com dezenas de arquivos que ninguém lê.
    shutil.rmtree(build_dir, ignore_errors=True)

    print(f"{mcpack}: {os.path.getsize(mcpack)} bytes")
    print(f"{mapping_path}: {os.path.getsize(mapping_path)} bytes")


if __name__ == "__main__":
    build()
