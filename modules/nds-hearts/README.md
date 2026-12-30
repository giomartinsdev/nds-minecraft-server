# NDSHearts

A heart is **ownership**, not an item. If the player has it, they have it — always
active, no equipping. Each heart is worth **+1 health heart** (2 HP) and brings
creative effects; `iron` is the exception at +3.

```
kill the mob -> chance roll -> ownership in Postgres, one owner per kind
  ↓
+2 HP per heart + passives, on join/respawn/world change
  ↓
donate through the collection, or sell the VOUCHER in the shop and the buyer uses it
  ↓
kill another player -> does NOT steal anything
die to mob/lava/fall -> may return 1 to the pool (never the last one)
1 in every 16 drops comes out shiny (✦ cosmetic, permanent)
```

`/hearts` and `/ndshearts` no longer exist: the collection opens from the `/nds`
menu button (`NDSUI` plugin), and the admin side is the **Corações** tab of
`/ndsa` (or `/ndsa coracoes dar|tirar <jogador> <kind|tudo>`).

## Single ownership across the whole world

`kind` is the **primary key** of the owners table. A heart belongs to one player
at a time, and there is no path in the game that creates a second copy:

- PvE acquisition only works if the heart is **free**;
- PvP transfers nothing: killing a player does not steal a heart;
- admin (`/ndsa coracoes dar`) transfers ownership from whoever had it;
- the collection lets you **donate** a heart of yours to another online player.

Donating or selling spends one of the **5 trades of the current ownership**. At
5/5 the heart can only be released ("abrir mão"). A heart returned to the pool
starts at **0/5** for whoever conquers it next: the counter belongs to the
ownership cycle, not to the heart's lifetime, because there is no crafting path
anymore.

## What lives in each place

| place | what it stores | why |
|---|---|---|
| `nds_hearts_owners` | `kind` → `owner` | the "one owner per heart" rule is a constraint |
| `nds_hearts_transfers` | `kind` → trades in the current ownership | reset to 0 when the heart returns to the pool |
| `nds_hearts_progress` | `(uuid, kind)` → progress | killing 150 skeletons is progress, not ownership |
| `nds_hearts_cooldowns` | `(uuid, ability)` → ready at (epoch ms) | relog and restart do not give the button back |
| `config.yml` | catalog (icon, life, effects, encounter) | adding a heart is one section, no Java |
| `shiny.yml` | kinds that already came out shiny | cosmetic, does not change ownership or the API schema |

## Where ownership is stored

The plugin is still the owner of the rule; the storage is chosen in this order:

1. **HTTP API** (`storage.api-url` + `storage.api-key`): the game server may run
   outside the cluster and does not resolve the internal Postgres. The
   `/v1/nds-hearts/*` routes of `minecraft-api` are a **dumb** mirror of the three
   tables — the jar is still what decides ownership, progress and cooldown. The
   schema is applied by the API boot. This is the mode of the restored server.
2. **Direct Postgres** (`storage.database-url`): the mode of dev in Kubernetes,
   which still comes from `NDS_HEARTS_DATABASE_URL`.
3. **memory**: with neither of the two, the game works but ownership is lost on
   restart.

The `NDS_HEARTS_API_URL`, `NDS_HEARTS_API_KEY` and `NDS_HEARTS_DATABASE_*`
variables override `config.yml`. In API mode, join loads the player's progress and
cooldowns; using an ability does not make a request on the game thread.

## Catalog model

```yaml
hearts:
  creeper:
    name: "<gradient:#4ade80:#166534>Coração de Creeper</gradient>"
    icon: CREEPER_HEAD
    hearts: 1                 # 1 = +2 HP; iron uses 3
    acquire:
      type: encounter         # each kill rolls `chance`
      entity: CREEPER
      chance: 0.0005          # 1 in 2,000 kills
      source: wild            # ignores spawner/egg/summon; `any` allows them
    passive:                  # what it does ALWAYS
      - explosive_end         # plugin ability (see list below)
    on_hit:                   # when YOU hit
      - type: explosion
        chance: 0.2
        power: 1.6
    on_crit:                  # when the hit is a critical
      - type: explosion
        chance: 0.35
        power: 2.4
    on_damaged:               # when YOU take damage
      - type: dodge
        chance: 0.25
```

Effect types: `fire`, `slow`, `poison`, `wither`, `levitation`,
`mining_fatigue`, `blindness`, `weakness`, `nausea`, `hunger`, `darkness`,
`glowing`, `explosion`, `knockback`, `damage`, `heal`, `lifesteal`, `dodge`,
`deflect`, `reflect_fire`, `thorns`, `ink`.

Potion passives: `resistance`, `fire_resistance`, `water_breathing`,
`dolphins_grace`, `night_vision`, `jump_boost`, `slow_falling`, `regeneration`,
`speed`, `haste`, `strength`, `saturation`, `absorption`, `health_boost`, `luck`.

Code passives: `climb` (sneaking), `no_hunger`, `arrow_hoard`,
`feather_boots`, `explosive_end`, `no_knockback`, `quiet_step`, `lava_walker`,
`slow_blood`, `group_speed`, `home_comfort`. An unknown field is ignored; a typo
becomes a console warning, not a broken boot. `ConfigCheck` requires **one passive
and one active** per heart.

Every heart in the default catalog is an **encounter**: ownership drops from the
mob that represents it, with a low chance per kill (the number is "1 in N" in the
collection). There are no heart recipes in the catalog anymore; `mob_kill`
(counter), `use_item` and `craft` are still accepted by the schema for
compatibility with old configs and vouchers already in inventory.

Spawner, egg and `/summon` **do not** roll for normal hearts (`source: wild`).
Hearts of mobs that do not exist in the overworld use `source: any`, which accepts
any origin — without that they would be dead content.

### Shiny

After a drop, a second roll (`shiny.chance`, default `1/16`) promotes that kind to
the shiny variant: ✦ in the name, its own announcement and aura. It is cosmetic,
permanent and global (ownership is single), stored in `shiny.yml`. It does not
change power, does not create extra ownership and does not require a new column
in the API.

## Each heart's button: one control per platform

Every heart has **one unique passive** (what it is) and **one unique cast** (what
you press). They are two triggers because they are two platforms:

| platform | control | event |
|---|---|---|
| PC (Java) | **F** key (Swap Off-Hand) | `PlayerSwapHandItemsEvent` |
| mobile/console (Bedrock via Geyser) | **3 sneaks** in 900ms | `PlayerToggleSneakEvent` |

The platform comes from the UUID: Floodgate gives every Bedrock player a UUID at
`00000000-0000-0000-0009-…`, the same prefix the server whitelist uses. Without
Floodgate, nobody matches the prefix and everyone is Java.

Why mobile got the gesture: the swap-hand button **does not exist in stable
Bedrock** — it is the "Off-hand Parity" experiment in 26.70 Preview, expected to
launch in 2027. The backup's Geyser (2.14) also no longer has
`emote-offhand-workaround`. Sneaking was what remained, and it exists on every
device.

Why PC **did not** get the gesture: brushing against shift while building fired a
heart by accident. One platform, one control. Each one uses what its client
actually provides.

On PC the event is only cancelled when a heart actually fires; on cooldown, the
hand swap happens normally.

The cooldown is per heart, in seconds in the YAML, persisted in
`nds_hearts_cooldowns` — relog and restart do not give the button back.

A dedicated button in the mobile HUD (its own visuals, next to sneaking) would
require a Bedrock UI pack + Geyser Extension; Geyser does not draw custom HUDs.

With more than one heart ready, it fires the first one in catalog order; the action
bar says which one it was. If all are on cooldown, it shows how much is left.

## Craftable hearts

There are two families. **Mob/PvE** ones are acquired by killing. **Craftable** ones
are acquired at the crafting table: the recipe lives in `config.yml` itself, so
changing the grid is editing YAML. Acquisition by "using a world material" was
retired — it was what prevented placing an amethyst block for decoration.

The item that comes out of the table is a `NETHER_STAR` with the `kind` stored in
the PDC (`HeartItems`). It only exists between the craft and the click: using the
item consumes it and becomes ownership — the effect remains ownership, not item. A
regular Wither `NETHER_STAR` matches nothing, because the PDC key is absent.

Ownership remains **single in the world**. `Recipes#onPrepare` empties the result
slot when the heart already has an owner, so nobody spends the recipe only to find
out afterwards that they cannot absorb it.

The grid appears in the **crafting table's recipe book**, not in the heart's lore:
`Bukkit.addRecipe` registers it on the server, but what the player sees in the book
is the player's discovery list — `Recipes#discover` calls `discoverRecipe` on
login.

| heart | passive | cast (F) | recipe |
|---|---|---|---|
| creeper | explodes on death | `burst`: short explosion around, 45s | 4× gunpowder, 4× blaze powder, 1× TNT |
| iron | is not pushed | `clam`: Resistance II and slowness, 40s | 4× netherite scrap, 5× iron block |
| traveler | Speed | `sprint`: speed boost, 40s | 8× ender eye, 1× compass |
| allay | 8-block Speed aura | `call_herd`: pulls dropped items, 25s | 4× amethyst shard, 2× note block, 2× feather, 1× jukebox |
| gardener | harvests and replants on its own | `bloom`: grows everything in radius 6, 60s | 4× golden apple, 4× gold block, 1× composter |
| librarian | +50% XP | `insight`: 30 XP, 45s | 4× bookshelf, 4× enchanted book, 1× enchanting table |
| engineer | explosions do not hurt | `charge`: charge that explodes in 3s, 40s | 4× TNT, 4× redstone block, 1× observer |
| prospector | luck in loot | `prospect`: visible ores glow 15s, 60s | 4× diamond block, 5× spyglass |
| harpoon | second wind below 4 ♥ | `harpoon`: pulls target from 4.5–20 blocks, 25s | 4× nautilus shell, 4× prismarine shard, 1× trident |
| sentinel | survives 1 fatal hit per day | `ward`: Resistance II in radius 5, 90s | 4× echo shard, 1× shield |
| necromancer | mobs killed nearby give more XP | `raise`: allied zombie for 30s, 120s | 1× wither skeleton skull, 1× bone, 1× Nether Star |
| return | regenerates near the bed | `anchor`: returns to the bed, 12h | 4× glowstone, 2× compass, 1× respawn anchor |

## One heart, one identity

`ConfigCheck` **rejects a repeated passive and a repeated cast**. Before, seven
hearts gave "no fall damage" and five gave slow falling — collecting felt like
getting the same heart again. Today there are 30 unique passives and 30 unique
casts for 30 hearts.

| heart | passive | cast (F) |
|---|---|---|
| creeper | explodes on death | short explosion around, 45s |
| iron | is not pushed | shell: Resistance II and slowness, 40s |
| wither | immune to poison/wither | curse: Wither around, 60s |
| dragon | slow falling | breath: cloud of breath on the ground, 45s |
| guardian | Resistance | shell: Resistance for the group, 40s |
| warden | night vision | scream: Darkness around, 45s |
| fire | immune to fire | sets fire ahead, 25s |
| strider | walks on lava | magma: burns those nearby, 40s |
| rabbit | jumps high | high jump, 12s |
| spider | **climbs walls while sneaking** | web: Slowness around, 35s |
| zombie | **no hunger** | bite: Poison and Slowness, 25s |
| skeleton | **bow without arrows** | volley of 3 arrows, 30s |
| enderman | absorption | 8-block blink, 20s |
| ghast | fall immunity | glide 5s, 30s |
| turtle | breathes in water | ground slam: pushes, 30s |
| slime | extra health | disappears for 3s (cannot attack), 30s |
| endermite | fast mining | jumps to the target, 15s |
| allay | 8-block Speed aura | pulls dropped items, 25s |
| squid | fast swimming | ink cloud, 35s |
| witch | regeneration | wail: Slowness and Nausea, 35s |
| fox | mobs lose you | plants into the ground: Resistance II 4s, 40s |
| traveler | Speed | group run: Speed II 5s, 40s |
| anchor | **regenerates near the bed** | **returns to the bed, 12h (only with a bed)** |

## Balancing

No 50% dodging or vanishing for 5s. Each number belongs to ONE heart: +2 HP, one
short effect, one flavor passive. The strength comes from combining several.
