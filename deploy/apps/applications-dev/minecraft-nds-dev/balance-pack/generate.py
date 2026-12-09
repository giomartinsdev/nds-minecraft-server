#!/usr/bin/env python3
"""Generate the NDS villager-balance datapack.

Source of truth for the numbers is the dicts below. The vanilla trade
definitions are read from a server jar's extracted `data/minecraft` tree
(`VANILLA_DATA`), then the changed files are written next to this script so
they can be reviewed in git. `build.py` zips them and writes the ConfigMap.

Run from the repo root:

    VANILLA_DATA=/path/to/paperx/data/minecraft \
        python3 k8s/apps/applications-dev/minecraft-nds-dev/balance-pack/generate.py
"""
from __future__ import annotations

import json
import os
from pathlib import Path

ROOT = Path(__file__).resolve().parent
VANILLA = Path(os.environ.get("VANILLA_DATA", "")).expanduser()
OUT = ROOT / "data" / "minecraft"

if not VANILLA.is_dir():
    raise SystemExit("set VANILLA_DATA to an extracted data/minecraft directory")


def read(rel: str) -> dict:
    return json.loads((VANILLA / rel).read_text())


def write(rel: str, data: dict) -> None:
    p = OUT / rel
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n")


def trade(prof: str, level: int | None, name: str, *, emeralds: int | None = None,
          count: int | None = None, uses: int | None = None,
          xp: int | None = None) -> None:
    rel = f"villager_trade/{prof}/{level}/{name}.json" if level else \
        f"villager_trade/{prof}/{name}.json"
    d = read(rel)
    if emeralds is not None and d.get("wants", {}).get("id") == "minecraft:emerald":
        d["wants"]["count"] = emeralds
    if count is not None and d.get("wants", {}).get("id") != "minecraft:emerald":
        d["wants"]["count"] = count
    if uses is not None:
        d["max_uses"] = uses
    if xp is not None:
        d["xp"] = xp
    write(rel, d)


# --------------------------------------------------------------------------
# Sell-to-villager: emeralds are harder to print. `count` is how many units
# the player hands over per emerald; `uses` is the restock limit.
# --------------------------------------------------------------------------
sell = {
    # iron/gold/diamond are the classic money printers; make them 3-8x worse.
    ("smith", 2, "iron_ingot_emerald"): (16, 8),
    ("armorer", 3, "diamond_emerald"): (8, 6),
    ("weaponsmith", 4, "diamond_emerald"): (8, 6),
    ("toolsmith", 4, "diamond_emerald"): (8, 6),
    ("cleric", 2, "gold_ingot_emerald"): (12, 8),
    ("cleric", 4, "glass_bottle_emerald"): (32, 8),
    ("cleric", 5, "nether_wart_emerald"): (32, 8),
    # paper/books/coal/string are farmable; slow the loop down.
    ("librarian", 1, "paper_emerald"): (32, 8),
    ("librarian", 2, "book_emerald"): (8, 8),
    ("librarian", 3, "ink_sac_emerald"): (8, 8),
    ("cartographer", 1, "paper_emerald"): (32, 8),
    ("cartographer", 2, "glass_pane_emerald"): (16, 8),
    ("cartographer", 3, "compass_emerald"): (4, 8),
    ("fletcher", 2, "flint_emerald"): (32, 8),
    ("fletcher", 3, "string_emerald"): (24, 8),
    ("fletcher", 4, "feather_emerald"): (32, 8),
    ("fisherman", 1, "string_emerald"): (24, 8),
    ("toolsmith", 3, "flint_emerald"): (32, 8),
    ("leatherworker", 2, "flint_emerald"): (32, 8),
    ("smith", 1, "coal_emerald"): (24, 8),
    ("fisherman", 1, "coal_emerald"): (24, 8),
    ("butcher", 2, "coal_emerald"): (24, 8),
    ("mason", 2, "stone_emerald"): (32, 8),
    ("mason", 4, "quartz_emerald"): (24, 8),
    ("cleric", 3, "rabbit_foot_emerald"): (4, 8),
    ("cleric", 4, "turtle_scute_emerald"): (8, 8),
    ("leatherworker", 4, "turtle_scute_emerald"): (8, 8),
}
for (prof, level, name), (count, uses) in sell.items():
    trade(prof, level, name, count=count, uses=uses)

# Wool/dye are farmable in bulk.
for name in ("white", "black", "brown", "gray"):
    trade("shepherd", 1, f"{name}_wool_emerald", count=24, uses=8)
for level in (2, 3, 4):
    for p in sorted((VANILLA / f"villager_trade/shepherd/{level}").glob("*_dye_emerald.json")):
        trade("shepherd", level, p.stem, count=24, uses=8)

# --------------------------------------------------------------------------
# Buy-from-villager: gear (especially diamond) is the expensive part.
# `emeralds` is the price; `uses` limits how many restocks per day.
# --------------------------------------------------------------------------
buy = {
    # stone tools: still the early-game option, but not one emerald.
    ("toolsmith", 1, "emerald_stone_axe"): (3, 12),
    ("toolsmith", 1, "emerald_stone_hoe"): (3, 12),
    ("toolsmith", 1, "emerald_stone_pickaxe"): (3, 12),
    ("toolsmith", 1, "emerald_stone_shovel"): (3, 12),
    # iron tools: a real investment.
    ("toolsmith", 3, "emerald_enchanted_iron_axe"): (16, 2),
    ("toolsmith", 3, "emerald_enchanted_iron_pickaxe"): (24, 2),
    ("toolsmith", 3, "emerald_enchanted_iron_shovel"): (12, 2),
    ("toolsmith", 3, "emerald_diamond_hoe"): (32, 1),
    # diamond tools: end-game, one per restock.
    ("toolsmith", 4, "emerald_enchanted_diamond_axe"): (48, 1),
    ("toolsmith", 4, "emerald_enchanted_diamond_shovel"): (32, 1),
    ("toolsmith", 5, "emerald_enchanted_diamond_pickaxe"): (64, 1),
    # iron/chainmail armor.
    ("armorer", 1, "emerald_iron_boots"): (16, 2),
    ("armorer", 1, "emerald_iron_chestplate"): (32, 2),
    ("armorer", 1, "emerald_iron_helmet"): (16, 2),
    ("armorer", 1, "emerald_iron_leggings"): (24, 2),
    ("armorer", 2, "emerald_chainmail_boots"): (12, 4),
    ("armorer", 2, "emerald_chainmail_leggings"): (16, 4),
    ("armorer", 3, "emerald_chainmail_chestplate"): (24, 4),
    ("armorer", 3, "emerald_chainmail_helmet"): (16, 4),
    ("armorer", 3, "emerald_shield"): (20, 4),
    # diamond armor: the sink the user asked for.
    ("armorer", 4, "emerald_enchanted_diamond_boots"): (48, 1),
    ("armorer", 4, "emerald_enchanted_diamond_leggings"): (64, 1),
    ("armorer", 5, "emerald_enchanted_diamond_chestplate"): (80, 1),
    ("armorer", 5, "emerald_enchanted_diamond_helmet"): (48, 1),
    # weapons.
    ("weaponsmith", 1, "emerald_enchanted_iron_sword"): (24, 2),
    ("weaponsmith", 1, "emerald_iron_axe"): (16, 2),
    ("weaponsmith", 4, "emerald_enchanted_diamond_axe"): (48, 1),
    ("weaponsmith", 5, "emerald_enchanted_diamond_sword"): (48, 1),
    # ranged.
    ("fletcher", 2, "emerald_bow"): (12, 4),
    ("fletcher", 3, "emerald_crossbow"): (24, 2),
    ("fletcher", 4, "emerald_enchanted_bow"): (32, 1),
    ("fletcher", 5, "emerald_enchanted_crossbow"): (40, 1),
    ("fisherman", 3, "emerald_enchanted_fishing_rod"): (24, 2),
    ("shepherd", 1, "emerald_shears"): (8, 4),
    # leather.
    ("leatherworker", 1, "emerald_dyed_leather_chestplate"): (24, 4),
    ("leatherworker", 1, "emerald_dyed_leather_leggings"): (16, 4),
    ("leatherworker", 2, "emerald_dyed_leather_boots"): (12, 4),
    ("leatherworker", 2, "emerald_dyed_leather_helmet"): (16, 4),
    ("leatherworker", 3, "emerald_dyed_leather_chestplate"): (24, 4),
    ("leatherworker", 4, "emerald_dyed_leather_horse_armor"): (20, 2),
    ("leatherworker", 5, "emerald_saddle"): (40, 1),
    # consumables that matter.
    ("cleric", 4, "emerald_ender_pearl"): (16, 4),
    ("cleric", 5, "emerald_experience_bottle"): (8, 4),
    ("farmer", 5, "emerald_golden_carrot"): (8, 4),
    ("farmer", 5, "emerald_glistening_melon_slice"): (8, 4),
}
for (prof, level, name), (emeralds, uses) in buy.items():
    trade(prof, level, name, emeralds=emeralds, uses=uses)

# The wandering trader's enchanted iron pickaxe was 1 emerald.
trade("wandering_trader", None, "emerald_enchanted_iron_pickaxe", emeralds=32, uses=1)

# ## Gear: cap the enchant roll, not just the price
#
# Every `emerald_enchanted_*` trade uses `enchant_with_levels` with power
# 5..19 and `#minecraft:on_traded_equipment` (= every non-treasure
# enchantment). Power 19 can produce Efficiency V, Fortune III or Silk Touch
# — a maxed-out tool sold by a villager. The price alone does not stop that.
#
# Two changes: the power range drops to 1..4 (level I, occasionally II), and
# the pool is replaced below with the same non-rare list used for the books.
# The `filtered` modifier that follows the enchant is harmless: an item with
# at least one enchantment still passes.
_gear = list(buy) + [("wandering_trader", None, "emerald_enchanted_iron_pickaxe")]
for prof, level, name in _gear:
    rel = f"villager_trade/{prof}/{level}/{name}.json" if level else \
        f"villager_trade/{prof}/{name}.json"
    # Read the file `trade()` just WROTE, not the vanilla source: reading the
    # source here would discard the price/uses changes and re-emit vanilla.
    d = json.loads((OUT / rel).read_text())
    for modifier in d.get("given_item_modifier", []):
        if modifier.get("type") == "minecraft:enchant_with_levels":
            modifier["levels"] = {"type": "minecraft:uniform", "min": 1, "max": 4}
    write(rel, d)

# --------------------------------------------------------------------------
# Tags: `replace: true` so vanilla/D&T entries don't merge back in.
# Remove the two trades that turn renewable blocks into emeralds, and replace
# every librarian book slot with a fixed, non-rare, level-capped book.
# --------------------------------------------------------------------------
def tag(rel: str, values: list[str]) -> None:
    write(f"tags/{rel}", {"replace": True, "values": values})


armorer3 = read("tags/villager_trade/armorer/level_3.json")["values"]
tag("villager_trade/armorer/level_3.json",
    [v for v in armorer3 if v != "minecraft:armorer/3/lava_bucket_emerald"])

fletcher1 = read("tags/villager_trade/fletcher/level_1.json")["values"]
tag("villager_trade/fletcher/level_1.json",
    [v for v in fletcher1 if v != "minecraft:fletcher/1/stick_emerald"])

# weight >= 5 in 26.3: the non-rare enchantments. Mending is weight 2 and is
# deliberately absent. Every book is capped at level II; efficiency V/IV/III
# cannot be bought from a villager.
CORE = ["protection", "efficiency", "sharpness", "unbreaking", "power", "piercing"]
OTHER = ["fire_protection", "feather_falling", "projectile_protection", "smite",
         "bane_of_arthropods", "knockback", "loyalty", "quick_charge",
         "density", "lunge"]

# The same non-rare list closes the gear hole: `enchant_with_levels` on a
# purchased tool/armor rolls from `#minecraft:on_traded_equipment`, which by
# default is every non-treasure enchantment (Silk Touch, Fortune, Looting...).
# With `replace: true`, the pool is exactly the books' list.
tag("enchantment/on_traded_equipment.json",
    [f"minecraft:{ench}" for ench in CORE + OTHER])


def book_trade(level: int, ench: str, ench_level: int) -> str:
    name = f"nds_book_{ench}_{ench_level}"
    price = 16 if ench in CORE else 12
    if ench_level == 2:
        price *= 2
    write(f"villager_trade/librarian/{level}/{name}.json", {
        "additional_wants": {"id": "minecraft:book"},
        "gives": {
            "id": "minecraft:enchanted_book",
            "components": {
                # Em 26.3 o componente é um mapa direto encantamento→nível.
                # `{"levels": {...}}` (o formato antigo de ItemEnchantments) faz
                # o registry abortar o boot: "Not a number".
                "minecraft:stored_enchantments": {
                    f"minecraft:{ench}": ench_level
                }
            },
        },
        "max_uses": 2 if ench_level == 1 else 1,
        "reputation_discount": 0.1,
        "wants": {"count": price, "id": "minecraft:emerald"},
        "xp": 5 if ench_level == 1 else 10,
    })
    return f"minecraft:librarian/{level}/{name}"


books: dict[int, list[str]] = {level: [] for level in range(1, 6)}
for ench in CORE:
    books[1].append(book_trade(1, ench, 1))
for ench in OTHER:
    books[2].append(book_trade(2, ench, 1))
for ench in CORE + OTHER:
    books[3].append(book_trade(3, ench, 1))
for ench in CORE:
    books[3].append(book_trade(3, ench, 2))
for ench in CORE + OTHER:
    books[4].append(book_trade(4, ench, 2))
for ench in CORE:
    books[5].append(book_trade(5, ench, 2))

tag("villager_trade/librarian/level_1.json", [
    "minecraft:librarian/1/paper_emerald",
    "minecraft:librarian/1/emerald_bookshelf",
    *books[1],
])
tag("villager_trade/librarian/level_2.json", [
    "minecraft:librarian/2/book_emerald",
    "minecraft:librarian/2/emerald_lantern",
    *books[2],
])
tag("villager_trade/librarian/level_3.json", [
    "minecraft:librarian/3/ink_sac_emerald",
    "minecraft:librarian/3/emerald_glass",
    *books[3],
])
tag("villager_trade/librarian/level_4.json", [
    "minecraft:librarian/4/writable_book_emerald",
    "minecraft:librarian/4/emerald_clock",
    "minecraft:librarian/4/emerald_compass",
    *books[4],
])
tag("villager_trade/librarian/level_5.json", [
    "minecraft:librarian/5/emerald_yellow_candle",
    "minecraft:librarian/5/emerald_red_candle",
    *books[5],
])

(ROOT / "pack.mcmeta").write_text(json.dumps({
    "pack": {
        "description": "NDS balance: villager trades, libros e economia",
        # Em 26.3 o `pack_format` escalar foi substituído por
        # `min_format`/`max_format` (o parser recusa um pack_format > 81 sem
        # eles). Os packs do servidor usam exatamente este par.
        "min_format": 121,
        "max_format": 121,
    }
}, indent=2) + "\n")

print(f"ok: {sum(1 for _ in (OUT.parent).rglob('*.json'))} json files in {OUT.parent}")
