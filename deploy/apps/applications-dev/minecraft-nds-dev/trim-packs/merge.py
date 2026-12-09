#!/usr/bin/env python3
"""Monta os packs de trim (elytra, escudos, espadas, lanças) em UM datapack e
DOIS resource packs do CraftEngine.

## Por que não copiar os zips como vieram

Os quatro packs mexem nos MESMOS dois arquivos do vanilla:

  * `assets/minecraft/atlases/items.json` — a lista de sprites do atlas de
    itens. Quem chegar por último apaga o atlas dos outros, e os trims dos
    outros itens viram textura quebrada.
  * `data/minecraft/tags/item/trimmable_armor.json` — o tag que diz o que a
    bancada de smithing aceita. Elytra, espadas e lanças cada um escreve o seu,
    e só o último sobreviveria.

Então o script faz a UNIÃO dos dois e copia o resto como está. O resto não
colide: conferido com `find | sort | uniq -d` nos quatro zips — só esses dois.

## Por que no boot, e não no git

São ~2.800 arquivos / ~12 MB de modelos e texturas. ConfigMap tem teto de
1 MiB e o volume é PVC: commitar isso incha o repositório e não cabe no
manifesto. Os zips do Modrinth são versionados e imutáveis (a URL carrega o
hash da versão), então baixar no boot é reproduzível e fica em cache no PVC.

## Saída

  /data/world/datapacks/nds_trims.zip         (data/, carregado pelo Paper)
  /data/.datapacks/nds_trims.zip              (stash, sobrevive a reset)
  /data/plugins/CraftEngine/resources/nds-trims-mc      (assets/minecraft)
  /data/plugins/CraftEngine/resources/nds-trims-kspack  (assets/kspack)

Os dois packs do CraftEngine existem porque `pack.yml` declara UM `namespace`;
separar garante que `assets/minecraft` e `assets/kspack` entram cada um no seu.
O CraftEngine mescla os dois no pack único que ele já hospeda.
"""

import json
import os
import shutil
import subprocess
import sys
import urllib.request
import zipfile

# Versões fixas (26.3). Trocar aqui é subir a versão dos quatro de uma vez.
SOURCES = [
    ("goats_elytra_trims",
     "https://cdn.modrinth.com/data/hq6P7QbI/versions/Jb2R9BTO/goats_elytra_trims.zip"),
    ("ks_tiered_shields",
     "https://cdn.modrinth.com/data/uTtoJYEu/versions/KoQhJ49z/ks_tiered_shields_26.3.zip"),
    ("sword_trims",
     "https://cdn.modrinth.com/data/7FeSRrUo/versions/lfTSz69m/sword_trims_26.3.zip"),
    ("ks_spear_trims",
     "https://cdn.modrinth.com/data/VPX1zQWE/versions/qlZt6yqC/ks_spear_trims_26.3.zip"),
]

TAG = "data/minecraft/tags/item/trimmable_armor.json"
ATLAS = "assets/minecraft/atlases/items.json"

# Formato de data pack do Paper 26.3 (o mesmo que Terralith/nds_balance usam).
PACK_FORMAT = 121


def download(name, url, cache):
    os.makedirs(cache, exist_ok=True)
    path = os.path.join(cache, name + ".zip")
    if os.path.isfile(path) and zipfile.is_zipfile(path):
        return path
    tmp = path + ".tmp"
    print(f"baixando {name}...", flush=True)
    with urllib.request.urlopen(url, timeout=90) as response, open(tmp, "wb") as out:
        shutil.copyfileobj(response, out)
    if not zipfile.is_zipfile(tmp):
        os.remove(tmp)
        raise RuntimeError(f"download nao e um zip valido: {url}")
    os.replace(tmp, path)
    return path


def collect(paths):
    """Le os quatro zips e devolve (arquivos de data, arquivos de assets)."""
    tag_values = []
    atlas_sources = []
    data, assets = {}, {}
    for path in paths:
        with zipfile.ZipFile(path) as zf:
            for info in zf.infolist():
                name = info.filename
                if info.is_dir():
                    continue
                raw = zf.read(name)
                if name == TAG:
                    for value in json.loads(raw).get("values", []):
                        if value not in tag_values:
                            tag_values.append(value)
                elif name == ATLAS:
                    for source in json.loads(raw).get("sources", []):
                        if source not in atlas_sources:
                            atlas_sources.append(source)
                elif name.startswith("data/"):
                    data[name] = raw
                elif name.startswith("assets/"):
                    assets[name] = raw
    data[TAG] = json.dumps({"values": tag_values}, indent=2).encode()
    data["pack.mcmeta"] = json.dumps(
        {"pack": {"description": "NDS trims: elytra, escudos, espadas e lancas",
                  "min_format": PACK_FORMAT, "max_format": PACK_FORMAT}},
        indent=2).encode()

    # O atlas do pack de espadas lista texturas de picareta/machado/pá/mace que
    # só existem nos packs vizinhos (picaxe-trims, axe-trims, ...). Referenciar
    # um PNG que não veio faz o cliente logar sprite faltando; como aqui só
    # instalamos espada e lança, poda o que não existe.
    for source in atlas_sources:
        if source.get("type") != "minecraft:paletted_permutations":
            continue
        kept = []
        for texture in source.get("textures", []):
            namespace, _, path = texture.partition(":")
            if not path:
                namespace, path = "minecraft", namespace
            if namespace == "minecraft" or f"assets/{namespace}/textures/{path}.png" in assets:
                kept.append(texture)
            else:
                print(f"atlas: pulando textura ausente {texture}", flush=True)
        source["textures"] = kept

    assets[ATLAS] = json.dumps({"sources": atlas_sources}, indent=2).encode()
    return data, assets


def write_zip(entries, path):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED) as zf:
        for name in sorted(entries):
            zf.writestr(name, entries[name])
    os.replace(tmp, path)


def write_pack(root, namespace, description, assets):
    tmp = root + ".tmp"
    if os.path.isdir(tmp):
        shutil.rmtree(tmp)
    os.makedirs(os.path.join(tmp, "resourcepack"))
    for name, raw in assets.items():
        dest = os.path.join(tmp, "resourcepack", *name.split("/"))
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        with open(dest, "wb") as out:
            out.write(raw)
    with open(os.path.join(tmp, "pack.yml"), "w", encoding="utf-8") as out:
        out.write("author: gio\nversion: '1.0'\n")
        # `json.dumps` produz um escalar YAML entre aspas — a descrição tem
        # dois-pontos e, sem aspas, o YAML leria como um mapa.
        out.write(f"description: {json.dumps(description, ensure_ascii=False)}\n")
        out.write(f"namespace: {namespace}\nenable: true\n")
    # Troca atômica: o pack antigo só some depois que o novo está pronto. Um
    # erro no meio (disco cheio, JSON estranho) deixa o servidor com o pack da
    # vez anterior em vez de sem pack nenhum.
    old = root + ".old"
    if os.path.isdir(old):
        shutil.rmtree(old)
    if os.path.isdir(root):
        os.rename(root, old)
    os.rename(tmp, root)
    if os.path.isdir(old):
        shutil.rmtree(old)
    return len(assets)


def chown(path):
    """O servidor roda como uid 1000; o initContainer, como root."""
    # `check=False` e stderr mudo: um chown negado (ex.: testando fora do
    # container) nao pode derrubar o boot nem encher o log.
    subprocess.run(["chown", "-R", "1000:1000", path],
                   check=False, stderr=subprocess.DEVNULL)


def main():
    root = sys.argv[1] if len(sys.argv) > 1 else "/"
    cache = os.path.join(root, "data/.trim-cache")
    rp_root = os.path.join(root, "data/plugins/CraftEngine/resources")

    try:
        paths = [download(name, url, cache) for name, url in SOURCES]
    except Exception as error:  # noqa: BLE001 - sem rede o servidor ainda sobe
        print(f"ERRO: nao baixei os packs de trim: {error}", file=sys.stderr)
        print("mantendo o pack anterior (se existir)", file=sys.stderr)
        return 0

    try:
        data, assets = collect(paths)

        data_out = os.path.join(root, "data/world/datapacks/nds_trims.zip")
        write_zip(data, data_out)
        write_zip(data, os.path.join(root, "data/.datapacks/nds_trims.zip"))
        print(f"datapack: {len(data)} arquivos em {data_out}", flush=True)

        vanilla = {n: b for n, b in assets.items() if n.startswith("assets/minecraft/")}
        kspack = {n: b for n, b in assets.items() if n.startswith("assets/kspack/")}
        write_pack(os.path.join(rp_root, "nds-trims-mc"), "minecraft",
                   "NDS trims: elytra", vanilla)
        write_pack(os.path.join(rp_root, "nds-trims-kspack"), "kspack",
                   "NDS trims: escudos, espadas e lancas", kspack)
        print(f"resource pack: {len(vanilla)} assets minecraft + "
              f"{len(kspack)} assets kspack", flush=True)
    except Exception as error:  # noqa: BLE001 - o boot nao pode depender do CDN
        print(f"ERRO: nao montei os packs de trim: {error}", file=sys.stderr)
        print("mantendo o pack anterior (se existir)", file=sys.stderr)
        return 0

    for path in (data_out, os.path.join(root, "data/.datapacks"),
                 os.path.join(rp_root, "nds-trims-mc"),
                 os.path.join(rp_root, "nds-trims-kspack")):
        chown(path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
