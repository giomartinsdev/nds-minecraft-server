#!/usr/bin/env python3
"""Monta o pack Bedrock dos ícones do menu (o `/nds` no celular).

## Por que este pack existe

O pack que o cliente **Java** baixa é o do CraftEngine, e ele é formato Java:
`assets/nascerdosol/items/<id>.json` + `models/item/<id>.json` + o componente
`minecraft:item_model`. O Geyser **não converte** pack de Java para Bedrock
("Geyser does not convert resource packs from the Java Edition format into the
Bedrock edition format", wiki oficial). Sem este pack, todo `item_model` é
descartado no celular e o botão do formulário cai no fallback: a textura vanilla
do material. Quando esse material não tem textura no Bedrock (`heart_of_the_sea`,
`bell`), o cliente desenha a textura faltando — o cubo roxo e preto.

## O que ele empacota

Os mesmos PNGs que o artistas fez para a prancha (`gui-pack/`), 32x32, agora em
`textures/items/<nome>.png` — o caminho que o `FormImage.Type.PATH` do Cumulus
resolve. Cada textura também entra no `textures/item_texture.json` (atlas de
itens) para o caso de o cliente resolver pelo atlas em vez do arquivo.

`backpack` está incluído de propósito: é um ícone do pack como os outros, e
quem abrir a mochila no celular tem que ver a arte, não o material cru.

## Os dois mecanismos (e por que não são o mesmo)

- **Botão de formulário** (`/nds`) — o Cumulus manda um path de textura
  (`FormImage.Type.PATH`). Não há item Java atrás: basta o PNG estar em
  `textures/items/<nome>.png`. É o caso dos 36 ícones de botão.
- **Item real de inventário** — a mochila é `CHEST` + `item_model`. O Bedrock
  não conhece `item_model`, então o Geyser precisa de um **mapping**
  (`custom_mappings/nds-ui.json`) dizendo "este item Java + este modelo = este
  item Bedrock". Sem ele a mochila vira um baú comum, sem nenhum erro.

Por isso a saída são dois arquivos: `nds-ui.mcpack` (texturas) e `nds-ui.json`
(mapping, só para os itens de `ITEM_MODELS`). Mapear `minecraft:chest` não
afeta os baús do jogo: o Geyser casa por `item_model`.

## Como o plugin usa

`Portal.texture(material, model)` mapeia o `model` do item
(`icons/coracao_zumbi`) para `textures/items/coracao_zumbi`, que é exatamente
o que este pack instala — e dá prioridade a ele sobre o material. Sem o
`model`, o mapa por material continua valendo (ícones vanilla).

## Gerar e publicar

    python3 build_bedrock_ui_pack.py --out /tmp/bedrock-ui
    # -> nds-ui.mcpack      (+ manifest.json, item_texture.json)
    # -> nds-ui.json        (mapping do Geyser)

O `.mcpack` vai para `plugins/Geyser-Spigot/packs/` e o `nds-ui.json` para
`plugins/Geyser-Spigot/custom_mappings/`. Depois:

    /geyser reload

Mapping e pack novo só entram no próximo join de cada jogador; o `/geyser
reload` só garante que o servidor já os conhece. O initContainer
`bedrock-ui-pack` do Deployment faz as duas cópias em todo boot.

**Suba `PACK_VERSION` a cada mudança de conteúdo.** O cliente Bedrock guarda o
pack por UUID+versão: mesma versão, ele reaproveita o cache e o jogador
continua vendo o conteúdo anterior.
"""

import argparse
import json
import os
import sys
import uuid
import zipfile

# Namespace estável: mudar isto faz o cliente tratar como outro pack (e
# re-baixar do zero), o que é o que queremos se o conteúdo mudar de owner.
PACK_UUID_NS = uuid.UUID("b3f0c1a2-7d64-4e18-9a51-2c6e8f4d1b07")
PACK_NAME = "NDS UI"
# 1.0.0 = os 37 ícones do menu. 1.1.0 = a mochila (item real, não botão).
# 1.2.0 = a seta de próxima página (avancar) da paginação.
# 1.3.0 = os cinco ícones novos da home canary (perfil, bau_virtual,
#         notificacoes, voice, pets).
PACK_VERSION = [1, 3, 0]

HERE = os.path.dirname(os.path.abspath(__file__))
# A prancha do artista é a fonte única: o pack Java e este saem do mesmo PNG.
ICONS_DIR = os.path.normpath(
    os.path.join(HERE, "..", "gui-pack", "assets", "nascerdosol", "textures", "item", "icons")
)
# O ícone do próprio pack (a tela do cliente): o coração central, que é o
# símbolo do menu.
PACK_ICON = "coracao_central.png"

# Itens reais (não botões de formulário) que levam um ícone da prancha.
# `nome no pack`: (item Java base, item_model que o plugin aplica, nome exibido).
#
# O botão de formulário NÃO entra aqui: ele manda um path de textura e não tem
# item Java nenhum atrás. Incluir só o que existe no inventário evita um
# mapeamento que nunca casaria.
ITEM_MODELS = {
    # Backpack.java: `new ItemStack(Material.CHEST)` + modelo da mochila.
    "backpack": ("minecraft:chest", "nascerdosol:icons/backpack", "Mochila NDS"),
}


def icons(icons_dir):
    """(nome, caminho) de cada PNG, ordenado — a ordem é estável no diff."""
    found = []
    for name in sorted(os.listdir(icons_dir)):
        if name.endswith(".png"):
            found.append((name[:-4], os.path.join(icons_dir, name)))
    return found


def build(icons_dir, outdir):
    entries = icons(icons_dir)
    if not entries:
        raise SystemExit(f"nenhum PNG em {icons_dir}")
    os.makedirs(outdir, exist_ok=True)

    manifest = {
        "format_version": 2,
        "header": {
            "name": PACK_NAME,
            "description": "Icones do menu NDS para jogadores Bedrock.",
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

    # O atlas de itens do Bedrock. A chave é livre (`nds.<nome>`), o valor é o
    # caminho que o cliente resolve — o mesmo que o plugin manda no formulário.
    texture_data = {
        f"nds.{name}": {"textures": [f"textures/items/{name}"]} for name, _ in entries
    }
    item_texture = {
        "resource_pack_name": "nds_ui",
        "texture_name": "atlas.items",
        "texture_data": texture_data,
    }

    pack_path = os.path.join(outdir, "nds-ui.mcpack")
    with zipfile.ZipFile(pack_path, "w", zipfile.ZIP_DEFLATED) as zf:
        zf.writestr("manifest.json", json.dumps(manifest, indent=2))
        zf.writestr("textures/item_texture.json", json.dumps(item_texture, indent=2))
        for name, path in entries:
            zf.write(path, f"textures/items/{name}.png")
        icon = os.path.join(icons_dir, PACK_ICON)
        if os.path.exists(icon):
            zf.write(icon, "pack_icon.png")

    # Espelha os JSONs fora do zip: é o que se inspeciona sem abrir o pacote.
    with open(os.path.join(outdir, "manifest.json"), "w") as fh:
        json.dump(manifest, fh, indent=2, ensure_ascii=False)
    with open(os.path.join(outdir, "item_texture.json"), "w") as fh:
        json.dump(item_texture, fh, indent=2, ensure_ascii=False)

    # ---- mapeamento do Geyser ---------------------------------------------
    # Só os itens REAIS precisam disto. O botão de formulário recebe um path de
    # textura (`FormImage.Type.PATH`) e resolve direto no pack; o item no
    # inventário chega ao Bedrock como o item Java + `item_model`, e é o
    # mapeamento que ensina o Geyser a trocar um pelo outro.
    #
    # Mapear `minecraft:chest` NÃO atinge todo baú: o Geyser casa por (item
    # Java + `item_model`), então só o baú com `nascerdosol:icons/backpack` —
    # a mochila — vira item customizado.
    mapping = {"format_version": 2, "items": {}}
    for name, _ in entries:
        defined = ITEM_MODELS.get(name)
        if defined is None:
            continue
        base, model, display = defined
        mapping["items"].setdefault(base, []).append(
            {
                "type": "definition",
                "model": model,
                "bedrock_identifier": f"nds:{name}",
                "display_name": display,
                # `icon` é a chave do atlas (`nds.<nome>`), não o path: é assim
                # que o Bedrock liga o `texture_data` acima ao item.
                "bedrock_options": {"icon": f"nds.{name}", "creative_category": "items"},
            }
        )
    mapping_path = os.path.join(outdir, "nds-ui.json")
    with open(mapping_path, "w") as fh:
        json.dump(mapping, fh, indent=2, ensure_ascii=False)

    print(f"ícones: {len(entries)}")
    print(f"pack:   {pack_path} ({os.path.getsize(pack_path) // 1024} KB)")
    print(f"mapping:{mapping_path} ({len(mapping['items'])} item(ns) Java)")
    print("nomes:  " + ", ".join(name for name, _ in entries))
    return 0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--icons", default=ICONS_DIR, help="diretório com os PNGs x32")
    ap.add_argument("--out", default=os.path.join(HERE, "dist"), help="destino")
    args = ap.parse_args()
    if not os.path.isdir(args.icons):
        raise SystemExit(f"não achei os ícones em {args.icons}")
    return build(args.icons, args.out)


if __name__ == "__main__":
    sys.exit(main())
