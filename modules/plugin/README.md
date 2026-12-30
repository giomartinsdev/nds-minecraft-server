# NascerDoSol — the Minecraft server plugin

A Paper 26.3 plugin that **knows nothing** about what it draws. It asks for the
menu from [`minecraft-api`](../api), draws the slots and returns the
click.

The practical consequence: changing a text, an item, a slot or a poll's data is
an `UPDATE` in Postgres — not a jar rebuild nor a server restart.

## What it does

There are four commands. `/nds`, `/craude` and `/guild` are for players; `/ndsa`
is for whoever has `nascerdosol.admin`. `/hidearmor` belongs to the separate
`HideArmor` plugin. `/nds` and `/ndsa` open the same surface: native form on
Bedrock, chest with the website skin on Java.
Guilds live in the `/nds` screens; `/guild` is just the chat shortcut.

| | |
|---|---|
| `/nds` | opens the configured root menu. Does not accept an argument |
| `/ndsa` | opens the admin hub |
| `/ndsa recarregar` | re-reads `config.yml` |
| `/ndsa stats [jogador]` | logs a player's statistics |
| `/ndsa teste` | asks for the menu, builds the inventory and logs slot by slot — diagnosis without a player |
| `/ndsa codec` | round trip of an enchanted item's payload — what only works with a live server |
| `/craude <pergunta>` | asks the server assistant. Charges `craude.cost` (2) NDSCoins before calling the API and refunds if it fails. The answer is neutral and comes from the server's real sources (configs and datapacks), with a public line `Craude » @<jogador> perguntou: <pergunta> — <resposta>`. While the API is answering, the player receives a private tell every 5s that Craude is still thinking |
| `/guild <tag> <mensagem>` | sends a line to the chat of the guild that owns the tag. Only a member can speak (admin too); the author sees their own echo and the other members receive it through the feed |

### The guild tag in TAB

Guilds do not have their own chat menu: creating, inviting, choosing the tag and
viewing the ranking are screens inside `/nds`, and `/guild <tag> <mensagem>` sends
the line without opening a chest. The only thing a chest does not draw is the TAB
line, and that is what the placeholder exists for.

`%ndsguilds_tag%` (PlaceholderAPI) shows the tag the player chose to display on
their profile. `GuildTagCache` fetches `GET /v1/guilds/tags?colors=1` every
minute — it is the only public part of the association: neither guild, nor role,
nor member list, nor conversation. `colors=1` is explicit so that an old plugin,
which does not translate the color code, keeps receiving the raw tag; the expansion
translates `&c` to `§c` before drawing. **The color belongs to the guild**
(`guilds.color`): the owner or a co-leader paints it, and all members who show the
tag receive the same code. An admin tag does not belong to a guild and always comes
out white — see
[`docs/minecraft/guildas-tag-cor.md`](../../docs/minecraft/guildas-tag-cor.md).
Whoever did not choose a tag receives an empty string, never `null` (a null
placeholder is drawn raw in TAB). Without PlaceholderAPI the expansion is not
registered and the rest of the plugin works the same.

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.GuildTagCheck
```

### Live notifications

The server has no push channel: the plugin asks. Every three seconds it sends the
entire **online** roster in one request (`POST /v1/notifications`, a batch like the
wallet's) and receives what happened since the last notice it showed. The cursor —
"up to here I have already notified" — lives in `NotificationFeed`'s memory, not in
a table: the route is pure read and never marks the inbox as read.

The notice appears in the **action bar** (`&8[&e✦&8] título detalhe`) with a short
sound, one at a time, in a per-player queue. The sidebar gets the line
"Novidades: N" when the inbox badge is not zero. The types are the same as the
inbox's (sale, purchase, Pix, mission, daily, welcome, poll ended) plus admin
notices and guild invites.

The **Notificações** screen of `/nds` opens directly on the player's recent
notifications, newest first, read-only; there is no per-type preference switch
and every event the feed delivers is shown. The admin sends a notice in `/ndsa` →
**Avisos**, to everyone or to one player; the text is asked through a prompt (an
anvil on Java, the next chat line on Bedrock) and stored in `notices`, so whoever
was offline sees it later in the inbox. Guild chat lines also travel through the
feed and are drawn on the Action Bar.

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.NotificationCheck
```

### The wallet sign

`POST /v1/wallets/adjust` takes a **signed** amount: positive credits, negative
charges. The first version of `/craude` passed the cost as it came, so every
question *credited* 5 NDSCoins — the message said `(-5)` and the API log recorded
`"amount":5`. Nothing in the compiler catches a flipped sign, and a balance going
up by five at a time does not draw attention.

That is why `ApiClient` exposes `charge` (owner of the minus sign) and `refund`,
and `WalletSignCheck` pins the format on the wire: `charge` sends `-5`, `refund`
sends `+5`, a positive `adjust` sends `+5`.

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.WalletSignCheck
```

### `/craude` answers from real server sources

The plugin no longer calls the AI gateway and does not keep any key. It charges,
calls `POST /v1/craude/ask` on the API and relays the neutral answer that comes
back. The API reads the current configs and datapacks through the Enxada panel, in
read-only mode, and only answers with what it finds in the sources; without
evidence, the answer is `Não encontrei essa informação nas fontes atuais do servidor.`

The public line is a server broadcast (Adventure, `Server.broadcast`), **not** the
`say` command: the panel console rejects `§` and the command would also go through
the chat formatter. Cost, cooldown, balance and error remain private to the caller.
The plugin only has `craude.enabled`, `craude.cost` and `craude.cooldown-seconds`
in `config.yml`.

`CraudeBroadcastCheck` pins the line contract: neutral prefix `Craude »`, question
and answer together on the same line, a single line, size cut, removal of old
labels and no persona or dialogue:

```
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
```

Architecture, sources, limits and API variables:
[`docs/minecraft/craude.md`](../../docs/minecraft/craude.md).


`/nds` ignoring an argument was a bug: the line was read as a subcommand and, when
it did not match any, it opened the player's own menu anyway — so `/nds @p` seemed
to do something and did not. Now it answers `Uso: /nds`.

Whoever has the `nascerdosol.admin` permission (OP by default) also sees the
configuration panel inside the menu. That is the **only** business rule that lives
in the plugin: it checks `player.hasPermission(...)` and sends `admin: true` on the
read and on the click. The API refuses the panel without the flag (403 on the
read, permission message on the action) — Paper decides who is admin, not the
client.

## The backpack

A craftable item that opens the **virtual chest** directly, without going through
`/nds`:

```
leather leather leather
leather  chest  leather
leather leather leather
```

That is 8 leather + 1 chest. The result is a `Mochila NDS` (stack 1) with the
`gui-pack` icon; right-click opens the same virtual chest as the menu, so the
content is shared with `/nds -> Baú virtual`.

The item's identity is a key in the **PersistentDataContainer**
(`nascerdosol:backpack`), not the name: a renamed chest or one with the same
`item_model` opens nothing. The recipe is registered at runtime by `Backpack`
(survives a world reset and a fresh install); the icon is the trio
`textures/item/icons/backpack.png` + `items/icons/backpack.json` +
`models/item/icons/backpack.json` in `gui-pack`.

## The surface: the same screen on Bedrock and Java

The entry screens (`nds`, `ndsa`, `nds_shop`) are not a second menu: they are the
same `GET /v1/screens/<id>` as the chest screens. The `screens`/`screen_items`
tables remain the source of truth, the click still goes to `POST /v1/click` and the
actions (`open`, `command`, `message`, `close`) remain the same. What changes is
only HOW the screen arrives:

- **Bedrock** (Floodgate present): a Cumulus `SimpleForm`, with a title, text and a
  native button with an icon per item. Floodgate already bundles Cumulus; the
  plugin installs nothing.
- **Java**: the same chest as always, dressed by the website skin (below) — the
  header becomes the top bar and each item becomes a card in the grid.

One layout rule: **slot 4 is the header**, not a button. The name becomes the
subtitle and the lore becomes the form text. Every other real item is a button, in
slot order; glass is decoration and never becomes a button.

### The website skin (resource pack)

The "website" look is not a webview — Minecraft does not have one. It is the
UltimateGUI technique: a **font glyph** the size of the chest window (176x222)
placed in the inventory title. In the current client (26.3), as in 1.21.8, the
title is drawn before the icons, so the art acts as the background and the items
appear on top, in their usual positions. In 1.21.4 — which only enters via
ViaVersion — the order is reversed and the art would cover the icons; if that
matters, the way out is a variant of the art without the cards.

The files live in `k8s/apps/applications-dev/minecraft-nds-dev/gui-pack/`
(`make_gui.py` draws the PNG) and are copied by an initContainer to
`plugins/CraftEngine/resources/nds-gui/`, which CraftEngine already merges into the
server's single pack — no new download for the player.

The title is assembled in `Renderer.title`:

| character | what it does |
|---|---|
| `U+E001` | -8px space: cancels the title's 8px indent |
| `U+E000` | the 176x222 PNG, white (chest title is gray and would tint the art) |
| `U+E002` | -165px space: returns the cursor inside the header |

The skin only enters a 54-slot inventory and only for a Java client with the pack.
Bedrock does not convert Java font glyphs, and the `SimpleForm` is its native look.

### Item icons (item models)

The drawings for the heart and the controls (shop, back, close, ranking,
professions, NDSCoin, form) are **item models**, not glyphs: the API sends `model`
on the item (`icons/coracao_zumbi`), `Renderer` applies `minecraft:item_model` and
the pack resolves `assets/nascerdosol/items/<model>.json` →
`models/item/<model>.json` → `textures/item/<model>.png`. The material remains the
fallback for whoever plays without the pack and on Bedrock; the admin who changes
the icon in the editor erases the model, so their choice wins.

### Why not JSON UI

JSON UI is the resource pack layer that styles forms (`server_form`), not a data
transport: it cannot fetch a ranking, poll or shop. The form delivers the data;
JSON UI can only add the "skin" on top. The surface uses the native form on Bedrock
and the chest skin on Java; a JSON UI theme can come in later without touching the
plugin.

### Floodgate is optional

Cumulus classes are `provided` and are only loaded when
`Bukkit.getPluginManager().getPlugin("floodgate")` exists and the player is
Floodgate. Without the jar, `PortalSurfaces.isBedrock` is always false and everyone
opens the chest with the skin; the rest of the plugin works the same.

Every text or number the API needs — a poll name, a shop price, an order
quantity, a player's message — is asked **in an anvil**: the API returns a
`prompt`, the plugin closes the menu and opens the rename field. The player writes
and takes the result item to confirm; closing the window cancels. The text comes
back in a click with `prompt`/`text`. On Bedrock, where the container becomes a
form, the answer remains the next chat line (`PromptListener`).

`/ndsa teste` exists because most errors sit between "the API returned JSON" and
"the client drew the item": a material that does not exist in this version, a head
with an invalid UUID, a chest size outside the list. That path used to only be
exercised by a player clicking — and there is no player at 3am.

`/ndsa stats [jogador]` reads the statistics and logs a line with the numbers and
how long the read took. It exists to check the profile contract against the world's
`stats/<uuid>.json` file without needing a player clicking. It accepts an offline
player's name (the source is the world file).

## The shop item: who delivers it, and why here

The NDSCoins shop is the only flow where the plugin **changes the inventory**.
Everything else (text, item, price, balance) is data the API tells it to draw; the
item in custody is different: the database stores the bytes, but only Paper knows
whether the backpack has room.

The contract (`Dto.ItemPayload`) is an **opaque** `data` in base64 with **one**
unit, plus `amount` as the separate quantity. No "material + name": an enchanted
sword, a renamed item, a potion with a custom effect live in NBT, and any contract
of fixed fields would lose all of that. The API never reads `data` — it stores and
returns it.

**List** (`take_held`). The API creates the listing and asks the plugin to take the
stack it serialized out of the hand, **before** the message and the broadcast. The
payload to be removed is the one that was sent, not the one in the hand at the
moment of the response: the player may have swapped items during the round trip.
Without this step the seller would keep the item in hand **and** the listing in the
shop — an item out of nowhere.

**Buy / remove** (`item`). The API has already taken the item out of custody, so
the plugin is the **last** step and the only one that can fail. Two rules:

1. `Delivery.fits` measures the room **before** anything, counting a partial stack
   of the same item (63 gunpowder fit 1 more, not 0). Without room, nothing is
   added and compensation happens on the spot.
2. If room is still missing (another plugin filled it in the middle), what went in
   is **taken back out** and the player ends up exactly as before.

Compensation uses the key the response brought: `sale_id` → `POST
/v1/sales/{id}/refund` (the purchase is undone and the money comes back);
`listing_id` → `POST /v1/listings/{id}/restore?caller={uuid}` (the listing goes
back to the shop). Both are idempotent, so a network retry does not pay anyone
twice, and `caller` makes the API refuse a report about somebody else's listing.
**The sale broadcast only goes out after the item is actually in the inventory** —
announcing a purchase that is being refunded would be a lie in everyone's chat.

**List without the item leaving.** The reverse path exists: the listing is born in
the API and only afterwards does the plugin take the stack. If it is no longer in
the backpack (dropped on the ground, stored in a chest, death in the middle of the
round trip), `takeHeld` scans the 36 slots, removes what exists and reports in
`POST /v1/listings/{id}/cancel?caller={uuid}` **how many units actually left**. The
API adjusts the listing to that number, or removes it if it was zero — without
that the seller would keep the item **and** the sale, and the shop would promise an
item that never existed. The API also refuses a number **larger** than the listing:
the report is a claim, and accepting 192 units for a listing of 1 would invent
custody.

## The virtual chest: lock, journal and the 409

The chest (and the shelf) saves the entire inventory on close, with an
**optimistic version**: the save carries the version the plugin read on open and
the API refuses an old version with **409**. If the save does not reach the API
(network, 500, 409, server shutting down), the snapshot goes to an **on-disk
journal** and the container stays **locked** until that journal is reapplied on the
next open.

The rule that prevents locking forever: **the lock lives exactly as long as the
journal exists.** A save that reaches the API deletes the journal and releases the
lock. Therefore a lock **without** a journal protects nothing — the next open
discards it and proceeds (self-healing, no admin). That was what was missing: in
Bedrock's double-close, the first close failed (409), wrote the journal and locked;
the quit save applied the snapshot and deleted the journal, **but the in-memory
lock stayed**. The player read "fale com um admin" forever, with no file for the
admin to find.

Two exceptions that keep blocking on purpose:

1. **No journal on disk** (the disk also failed to write): there is nothing to
   reapply, opening would show the API's old state and silently lose the changes.
   This lock never releases by itself; only a later save that succeeds or a staff
   unlock.
2. **409 with different content** on replay: it is not "already applied", it is a
   real item conflict. It stays locked and waits for a human decision (compare what
   the API has with what the journal asks for). A 409 with **identical** content is
   adopted: the snapshot is already in the API, so discard the journal and release
   the lock.

To unlock, `ndsa pendentes` lists the locked containers and `ndsa destravar
<uuid> [bau|prateleira] confirmar` discards the journal and releases the lock. Use
the **UUID**: unlocking by name only resolves by looking at the journal files, so
an orphan lock (no journal) is not found by name.

`ChestLockCheck` pins the rules above (lock with journal, orphan lock healing, lock
without journal never goes away by itself, release on success, scope per container
and per player):

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.ChestLockCheck
```

## Out-of-order responses

Each request receives a sequence number per player, and the newest response
commands the screen — without that two quick clicks draw the old click's menu on
top of the new one. But **only navigation** is discarded when a response arrives
late. The API has already recorded what it answered, so a late purchase still
delivers the item, a late `take_held` still takes the stack and a delivery failure
still calls the refund. Ignoring the whole response would lose the item from custody
with nobody to refund it.

## Statistics: who reads them, and why it is fast

The profile statistics are **not** in the database. Paper owns the world, and the
API cannot read `stats/<uuid>.json`; so the plugin reads and sends the numbers in
the same request that asks for the screen (`st_*` in the query) or in the click body
(`stats`). There is no stored copy that can go stale.

The detail that matters is the cost. The profile needs the total mined and the most
mined block, and Bukkit has no "top N" nor total: only a sub-statistic per material.
A naive scan (~1,200 materials, discovering an invalid key via an exception)
measured **7 to 10 seconds** blocking the main thread — the game freezes for
everyone. In addition, on the **offline** path each `getStatistic` re-reads the disk
file (~3.5 ms).

The defenses, in `Stats.java`:

- **Keys validated once.** The list of materials/types that accept
  `MINE_BLOCK`/`USE_ITEM`/`KILL_ENTITY` is built on the first call and reused;
  afterwards there is no exception on the hot path.
- **One pass per axis.** Total, highlight AND ranking come from the same scan: each
  material/type is already visited, so the detail list comes for free.
- **Only the profile screens pay.** `statsIfNeeded` only reads when the screen is
  `perfil` or starts with `perfil_` (the three detail ones).

Measured afterwards: **89 ms** on the first call (builds the cache) and **~5 ms** on
the following ones, with the same numbers as the file.

`PLAY_ONE_MINUTE` is **not** minutes: it is ticks (20/s). The plugin converts to
seconds; multiplying by 60 would turn 18h into 3 years. And `USE_ITEM` is not
"block placed" — Bukkit does not have that statistic —, which is why the category
is called "Itens usados": the number includes bucket, food and seed.

### The detail rankings

Clicking a category opens the list from largest to smallest. The one that **builds
and sorts** the ranking is the plugin, not the API: only Paper knows how many mob
types exist, and sorting there would be re-sorting a list that could already come
ready.

- The three lists (`mobs`, `blocks`, `items`) travel in the `stats` object of the
  **click body**, not in the query — a list of ~50 names per axis does not fit in a
  URL.
- Order: descending count, **ascending name on ties**. Breaking ties by enum order
  would make the menu "swap places" by itself between opens.
- Each row carries `icon`: **spawn egg** for a mob, the material itself for a block
  and item. The game only has a head for five mobs (zombie, creeper, skeleton,
  piglin, dragon), so the egg is the only icon that exists for all of them — and it
  shows the mob's face, instead of the Steve head the list used before.
- A world block may **not be an item**: the mined ranking stores what was broken, and
  `CARROTS` (the crop), `POTATOES`, `FIRE`, `KELP_PLANT` exist as `Material` but
  `new ItemStack` throws on them. `Materials.toItem` translates to what is left on
  harvest (`CARROT`, `POTATO`, `GLOW_BERRIES`) and uses `BARRIER` when there is no
  equivalent. Without that, **one** carrot in the ranking closed the entire screen —
  `Renderer.build` now also degrades a slot instead of bringing the menu down.
- A row with count zero is not sent; the API treats an empty list as "Nada
  registrado".
- The name comes from `pretty(enum)` (`ENDERMAN` → "Enderman") and is not
  translated: the name the player sees comes from the **client**, and translating
  it would require a table of ~800 names that ages with every version.
- **PVP only has the total.** `PLAYER_KILLS` counts players taken down, but Paper
  does not record *who* — so there is no PVP ranking, only the category with the
  number.


```
[NascerDoSol] slot 10 EMERALD                    "Enquete"
[NascerDoSol] slot 11 COMMAND_BLOCK              "Configurações de admin"
[NascerDoSol] slot 16 PLAYER_HEAD                "Meu perfil"
[NascerDoSol] slot 26 BARRIER                    "Fechar"
[NascerDoSol] OK: main (27 slots, 27 itens, 0 vazios)
```

## Build

```bash
mvn package        # → target/NascerDoSol.jar
```

Java 25 (Paper 26.3's minimum). `paper-api` is `provided`: the server already has
the API, bundling a second copy throws `NoSuchMethodError` in the first plugin that
depends on another version.

## Publishing

A push to `apps/minecraft-plugin/**` triggers
`.github/workflows/minecraft-plugin-release.yml`, which:

1. builds the jar **inside** the `Dockerfile` (Maven stage) and checks it right
   there: `plugin.yml` present, main class present, `paper-api` **not** bundled — an
   invalid jar fails the build, instead of going up and `/nds` vanishing without
   explanation;
2. publishes the image to the cluster registry (`nascerdosol@sha256:...`), with the
   jar at `/NascerDoSol.jar` over a busybox;
3. writes the digest into `k8s/apps/applications/minecraft/deployment.yaml` via
   `.github/scripts/bump-digest.sh` — the same script as all the other images.

### Why an image, not a release asset

The original design was a GitHub release + `curl` in the initContainer. It broke on
a detail that only shows up when running: **the repository is private**, so
`releases/download/<tag>/NascerDoSol.jar` returns **404** to anyone without a token
(the API URL with `Accept: application/octet-stream` delivers, but would require a
long-lived PAT inside the cluster, for a 29 KB jar).

The image reuses what already exists: the same `build-push-cluster` (SSH tunnel to
the internal registry), the same `bump-digest.sh`, the same `registry-credentials`
the pods already declare. And the image digest plays the role of the file's sha256:
kubelet checks the manifest before the container exists, so there is no download to
truncate halfway — nor `sha256sum`, which busybox does not have.

## Install

The normal path is **automatic**: the `minecraft` Deployment has an initContainer
that copies the jar from the image to `/data/plugins/NascerDoSol/` and rewrites
`config.yml` with the Secret's `MC_API_KEY` on every boot. Publishing is `git push`
to `apps/minecraft-plugin/**`; the digest bump belongs to the workflow.

Manual (another server, without k8s), which is just what the initContainer does by
hand:

1. Build (or `docker run --rm nascerdosol:... cat /NascerDoSol.jar`):

   ```bash
   cd apps/minecraft-plugin && mvn package   # → target/NascerDoSol.jar
   ```

2. Copy the jar to `plugins/`.
3. Write `plugins/NascerDoSol/config.yml`:

```yaml
api-url: "http://minecraft-api.applications.svc.cluster.local:8099"
api-key: "o-mesmo-API_KEY-do-Secret-da-api"
root-screen: "nds"
timeout-seconds: 5
error-message: "&cO menu está indisponível agora."
permission-message: "&cVocê não tem permissão para isso."
```

If the game server runs **outside** the cluster (which is the provider's case),
replace `api-url` with the public host and use the production API key:

```yaml
api-url: "https://minecraft-api.giomartins.dev"
```

### Ranking of all players (`stats-sweep-minutes`)

The Placar reads `player_stats` in the API, and that table only learned about a
player when THEY opened their own profile. On a server with fifty players, the
ranking showed three.

With `stats-sweep-minutes: 15` the plugin reads the files that Paper **already
writes** (`world/players/stats/*.json` and `usercache.json`) and sends everyone's
portrait in a single batch. What matters to whoever operates it:

- it runs on an **asynchronous** thread and only reads files: it does not touch the
  tick, does not open a menu, does not talk to the game. Players do not feel it;
- the interval is measured on the **wall clock**, not in ticks: a server at 10 TPS
  keeps scanning every 15 real minutes, instead of stretching to 30;
- playtime is also wall-clock. `play_time` is incremented per TICK, so under lag it
  credited less time than the player was online. `PlaytimeClock` seeds once from
  `play_time/20` and starts counting the real session, stored in
  `plugins/NascerDoSol/playtime.json` (profile and Placar use the same source);
- if it fails, the worst case is a ranking from 15 minutes ago — the next cycle
  sends newer numbers;
- `0` turns it off (the code default: an old `config.yml` does not start sending
  requests by itself after swapping the jar).

It needs no pod, no PVC mounted elsewhere, nor RCON: the plugin is inside the server
and reads its own world.

`permission-message` only appears when the API answers **403** — the player clicked
"Configurações de admin" without having `nascerdosol.admin`. It exists separately
because `error-message` ("indisponível agora") would make the player try again
forever, when the problem is permission and will not go away.

4. Restart the server.

`api-key` **does not** go into git: in the cluster it comes from the `minecraft`
Secret (`MC_API_KEY`), and `config.yml` is rewritten on boot by the initContainer.
See `k8s/bootstrap/minecraft-secret.sh`.

## Closing the server (whitelist)

The server inherited `online-mode=false` and **whitelist off** from the old
provider: whoever has the address gets in. Restoring the world while restoring this
state is deliberate — changing the gate is an operations decision, not a migration
side effect. To close it, the path that works with `online-mode=false` is
NobleWhitelist (name-based; vanilla stores UUID and does not accept "add by name").

The package is not in the PVC yet, so the Deployment's `RCON_CMDS_STARTUP` does not
invoke it: a command pointing to a missing plugin logs an error on every boot
without doing anything. Closing is a one-time act, in this order:

```bash
# 1. download (Modrinth), inside the pod. The itzg image has `curl` and `jq`.
kubectl -n applications exec deploy/minecraft -c minecraft -- bash -c \
  'curl -fsSL -o /data/plugins/noble-whitelist.jar \
     "$(curl -fsSL https://api.modrinth.com/v2/project/noble-whitelist/version | jq -r ".[0].files[0].url")"'

# 2. restart so Paper loads the plugin
kubectl -n applications rollout restart deploy/minecraft
kubectl -n applications logs -f deploy/minecraft -c minecraft   # wait for "Done"

# 3. seed who is allowed in and turn it on. `on` is fail-closed: until it runs, the
#    server stays open — order matters.
kubectl -n applications exec deploy/minecraft -c minecraft -- rcon-cli "noblewl add name <Nick>"
kubectl -n applications exec deploy/minecraft -c minecraft -- rcon-cli "noblewl on"
```

After that, the state lives on the plugin's disk and survives a restart. So that a
future restore does not come up open, add the two lines to `RCON_CMDS_STARTUP`
(idempotent: the second boot logs "Entry already exists").

## How it draws

- **Text**: `&` codes from the database (`&6`, `&l`) become a Component via
  `LegacyComponentSerializer.legacyAmpersand()`. MiniMessage deliberately **not**:
  the database is editable by someone who has never opened the Adventure docs, and
  `&6` is what that person already knows from other plugins.
- **Material**: Bukkit name (`EMERALD`) or vanilla (`minecraft:emerald`). A typo
  becomes `BARRIER` — degrades **one** item, never the whole menu; the player can
  still click "fechar".
- **Glow**: `setEnchantmentGlintOverride`, which does not add a real enchant (no
  "+1 Sharpness" in the tooltip).
- **Head**: `PLAYER_HEAD` with a `PlayerProfile` from UUID + name. In offline-mode
  the UUID is derived from the name, so it does not need the auth server's network.
- **Slot**: size validated against `{9,18,27,36,45,54}` and a slot outside the size
  is ignored — the server does not blindly trust what arrives over the network.

## Why the plugin does not keep the current menu

Every click response that opens a menu brings the **whole menu**. The plugin has no
cache nor "current menu": it draws what arrived. A restart does not trap anyone in
an old menu, and the response to an old click does not overwrite a new screen (see
`Pending`).

## Threading

HTTP is asynchronous (`java.net.http.HttpClient`); the result returns to the main
thread with `runTask` before touching the inventory. Bukkit is not thread-safe:
opening an inventory off the main thread brings the server down with "Asynchronous
inventory access".

The next menu is opened **one tick later** than the click. Opening inside the
handler makes the client receive "closed, opened" at the same instant — the menu
blinks and the next click may land in the wrong inventory.

## Structure

| file | role |
|---|---|
| `NascerDoSolPlugin` | `/nds` and `/ndsa`, lifecycle, main-thread hop, admin permission |
| `ApiClient` | the only point that talks HTTP; no cache, no fallback |
| `Renderer` | `Dto.Render` → `Inventory` (the only place that knows how to draw) |
| `Backpack` | the craftable backpack: recipe, PDC and right-click that opens the chest |
| `MenuHolder` | each inventory's "who am I": screen + slot→key map |
| `MenuListener` | click/drag/leave; cancels vanilla behavior; seals `admin` |
| `PromptListener` | API prompt: anvil on Java, chat on Bedrock |
| `AnvilPrompt` | the anvil inventory: text field and confirm item |
| `Pending` | discards out-of-order responses; remembers the last screen |
| `Portal` | the portal surface: header (slot 4), buttons in order, Bedrock icons |
| `PortalSurfaces` | asks Floodgate whether the player is Bedrock and loads the form |
| `BedrockPortal` | the native form; loaded by reflection, only on a server with Floodgate |
| `Dto` | mirror of `apps/minecraft-api/internal/domain/model.go` |
