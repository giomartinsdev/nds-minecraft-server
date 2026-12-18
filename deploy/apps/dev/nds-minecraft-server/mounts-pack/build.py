#!/usr/bin/env python3
"""Empacota o pack JAVA das montarias num zip para inspeção/entrega manual.

## O que este pack é

`pack.yml` + `assets/ndscommon/` no formato de um pack do CraftEngine. O
initContainer `mounts-pack` monta a árvore no PVC a partir do ConfigMap
(kustomization.yaml) e o CraftEngine mescla os assets no pacote único que ele
já hospeda, então o jogador Java não baixa nada a mais.

## Os três arquivos por item

O componente `minecraft:item_model` (Paper 26.3) aponta para a DEFINIÇÃO:

    assets/ndscommon/items/<id>.json       {"model":{"type":"minecraft:model","model":"ndscommon:item/<id>"}}
    assets/ndscommon/models/item/<id>.json {"parent":"minecraft:item/generated","textures":{"layer0":"ndscommon:item/<id>"}}
    assets/ndscommon/textures/item/<id>.png

Faltar qualquer um dos três é o cubo roxo no cliente que tem o pack. Depois de
gerar, `python3 check.py` compara os ids do `Items.java` com os três arquivos e
com o mapping do Geyser.

## Gerar

    python3 build.py            # -> dist/nds-mounts.zip
    python3 check.py            # -> confere os dois packs

O PNG de origem é 1024x1024 com fundo transparente; esta pasta guarda a versão
16x16 (o tamanho de um item vanilla) já reduzida. Trocar a arte é trocar o PNG
e rodar de novo.
"""

import os
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
DIST = os.path.join(HERE, "dist")
OUT = os.path.join(DIST, "nds-mounts.zip")


def main():
    os.makedirs(DIST, exist_ok=True)
    with zipfile.ZipFile(OUT, "w", zipfile.ZIP_DEFLATED) as archive:
        for root, _, files in os.walk(HERE):
            if os.path.abspath(root).startswith(os.path.abspath(DIST)):
                continue
            for name in sorted(files):
                if not name.endswith((".json", ".yml", ".png")):
                    continue
                path = os.path.join(root, name)
                archive.write(path, os.path.relpath(path, HERE))
    size = os.path.getsize(OUT)
    print(f"{OUT}: {size} bytes")


if __name__ == "__main__":
    main()
