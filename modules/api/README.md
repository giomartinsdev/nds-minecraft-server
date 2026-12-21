# minecraft-api — the brain of the Minecraft server menus

A Go + Postgres service that serves **inventory menus** to a Minecraft plugin.
The plugin is a dumb renderer; this is where the menu exists.

```
/nascerdosol  ──▶  plugin  ──▶  GET  /v1/screens/main?uuid=…&name=…
                                    └─▶ plugin draws the slots
                  click   ──▶  POST /v1/click  {screen, slot, key, player}
                                    └─▶ result: message, close, or another menu
```

## Why the menu is data, not code

The plugin has no cache, no voting rules, no idea what a candidate is. It asks for
the menu, draws what arrived and returns the click. All curation — what appears,
in which slot, with which text and what the click does — lives in this service's
tables:

| table | what it is |
|---|---|
| `screens` | one menu (or template): id, title, size (9–54), renderer |
| `screen_items` | one item per slot: material, name, lore, glow, banner patterns, action |
| `elections` | one voting topic: title, deadline (`ends_at`), suspense (`hide_results`) |
| `candidates` | who is running **in each election** |
| `votes` | one vote per voter **per election** (PK `(election_slug, voter_uuid)`) |
| `wallets` | one balance per player (`CHECK (balance >= 0)`) |
| `shop_listings` | one item in custody: opaque payload + `qty` + `unit_price` |
| `sales` | every purchase, with the payload delivered and the refund flag |
| `daily_claims` | one row per player **per day** (PK `(player_uuid, claim_date)`) |

A new menu is an `INSERT`. Changing a text is an `UPDATE`. None of it needs a new
jar on the server — which is what makes the configurable generic menu work without
inventing a scripting language.

## Layout

```
internal/
  shared/
    cqrs/     in-process command/query bus + domain events
    errs/     the only errors that cross layer boundaries (not found, forbidden, denied)
    ids/      slug generation for elections
    pgxdb/    the pgx subset a repository needs + short ids
    ui/       screens, items, actions, the HTTP bodies, formatting helpers
  postgres/   schema.sql + seed.sql (embedded) and Migrate
  domain/
    menu/     the screen kernel: render, click, placeholders, screen-id routing
    election/ elections, candidates, votes, suspense, deadline
    shop/     NDSCoins: wallets, listings, purchases, refunds, Forbes, daily
    statistics/ the profile and the three detail lists
    voice/    the Voice Mobile proxy (DVC + Simple Voice Chat)
  httpapi/    the HTTP boundary: /v1 routes, key check, error mapping
main.go       composition root (`compose()`)
```

There is **no `store` package**: each domain owns its repository, and the kernel
owns the screen repository. `main.compose()` is the only place that knows every
module, so reading it tells you the whole feature set.

## The contract

Every response that opens a menu carries the **whole menu**, never an id. That is
what keeps the plugin stateless: a server restart leaves nobody stuck on a stale
menu, and an edit in the database applies to the next click of every player.

```http
GET /v1/screens/{id}?uuid=<uuid>&name=<name>[&admin=true]     # X-Api-Key
→ {"screen":"main","title":"&6☀ &e&lNascer do Sol","size":27,
   "items":[{"slot":10,"key":"main.elections","material":"EMERALD",
             "name":"&a&lVotação","lore":[…],"amount":1,"glow":false},
            {"slot":10,"key":"election.cand.cand_41","material":"PLAYER_HEAD",
             "name":"&f&lBia","lore":[…],"glow":true,
             "head":{"name":"Bia","uuid":"…"}}]}

POST /v1/click                                   # X-Api-Key
{"screen":"election:mayor","key":"election.cand.cand_41",
 "player":{"uuid":"…","name":"Alex"},"admin":false}
→ {"ok":true,"message":"&aVoto em &fBia&a registrado!","close":false,"open":{…}}

# answer to a chat prompt (name of a new election)
POST /v1/click
{"screen":"admin","prompt":"election_title","text":"Eleições para síndico",
 "player":{…},"admin":true}
→ {"ok":true,"message":"&aVotação criada…","open":{…}}

# compensation for a delivery that failed after the purchase committed
POST /v1/sales/{saleId}/refund                   # X-Api-Key
→ {"ok":true,"message":"&aVenda estornada: …"}

# compensation for a removal whose delivery failed (full inventory)
# `caller` is the player the listing belongs to; the API refuses a caller that
# is not the seller, so this route can never touch somebody else's item.
POST /v1/listings/{listingId}/restore?caller={uuid}   # X-Api-Key
→ {"ok":true,"message":"&eA mochila não tinha espaço: …"}

# compensation for a listing whose item never left the seller's inventory
# `taken` can never exceed what the listing promised: an over-report is refused
# instead of inflating custody.
POST /v1/listings/{listingId}/cancel?caller={uuid}    # X-Api-Key
{"taken":60}
→ {"ok":true,"message":"&eO anúncio foi ajustado: …"}

GET /healthz                                     # public, for the probe
```

The sidebar's aggregate is one route and one request for the whole screen:

```http
GET /v1/wallets?uuid=<uuid>&uuid=<uuid>          # X-Api-Key
→ {"wallets":[{"uuid":"…","name":"Alex","balance":1234},
               {"uuid":"…","name":"","balance":0}]}
```

The answer is ordered like the query, and a player with no wallet row comes
back with `balance: 0` — nobody is missing, so the sidebar draws a line for
everybody online. The aggregate is cached in Redis for `balance.TTL` (5s) and
dropped the instant a coin moves; without `REDIS_URL` the route reads Postgres
directly, which is the documented degraded mode.

The inbox has one JSON read behind the chest screen. It is the data a future SSE
will stream — same watermark, same window, same events:

```http
GET /v1/inbox?uuid=<uuid>                         # X-Api-Key
→ {"count":3,"since":"2026-11-08T…","events":[
     {"id":"buy:…","kind":"buy","at":"…","title":"DIAMOND",
      "detail":"Você comprou 2x por 100 NDSC de Bia","material":"DIAMOND"}]}
```

The kinds are `sale`, `buy`, `welcome`, `mission`, `daily`, `pix_in`, `pix_out`
and `poll`. They are DERIVED from the tables that already recorded the event, so
the route never writes and never moves the watermark: only the chest's "Marcar
como lidas" click does.

The purchase and the removal answers carry the key of their own compensation:

```jsonc
// buy: the item AND the sale it belongs to
{"ok":true,"message":"&aCompra concluída: …","announce":"&e&lAlex&r&e comprou …",
 "item":{"material":"GUNPOWDER","name":"Gunpowder","data":"<opaque>","amount":4},
 "sale_id":"sale_0fa1c35f"}

// remove: the item AND the listing it belongs to
{"ok":true,"message":"&aAnúncio removido: …",
 "item":{"material":"GUNPOWDER","name":"Gunpowder","data":"<opaque>","amount":64},
 "listing_id":"list_ecdf10b1"}
```

// list: the item leaves the hand only AFTER the row exists
{"ok":true,"message":"&aAnúncio criado: …","open":{…},
 "take_held":true,"listing_id":"list_ecdf10b1"}
```

`item.data` is an opaque plugin-produced serialization of **one unit** (the plugin
stores a base64 `ItemStack`, amount `1`; a quantity of 64 is 64 copies). The API
never parses it — it stores the bytes and hands them back untouched, so an
enchantment, a custom name or durability cannot be lost in translation. `sale_id`
and `listing_id` exist because the delivery happens in the plugin: only it knows
whether the inventory has room, and when it does not it must be able to name the
transaction it is undoing.

`take_held` is the mirror image: the listing is created from the payload the
plugin sent, and only afterwards does the plugin remove the stack. If the stack is
gone by then (dropped, in a chest, death during the round trip), the answer's
`listing_id` lets the plugin report how many units really left — the `cancel`
route trims the listing to that number, or removes it when zero did.

Both `slot` **and** `key` on a click: the candidate list is reordered on every
vote, so slot 11 may be Bia now and Caio later. `key` is the stable identifier. If
only the slot arrives it is used; if both arrive, the key wins.

Identifiers — screen ids, item keys, action types, tables — are English because
they are code. Player-facing text in the database stays Portuguese because it is
the server's language.

## NDSHearts persistence: a mirror, not a second truth

The heart catalog, ownership, progress and cooldowns live in the `NDSHearts`
plugin — it is the only side that sees a mob die or a player get hit. These
routes exist for ONE reason: the game server can run outside the cluster
(EnxadaHost) and cannot reach the in-cluster Postgres. They are a dumb upsert
mirror of the plugin's three tables, and the menu never reads them; the
collection portrait keeps arriving in every request.

```http
GET    /v1/nds-hearts/owners                            → {"owners":[{…}]}
PUT    /v1/nds-hearts/owners/{kind}      {"owner":"…"}  → 204
DELETE /v1/nds-hearts/owners/{kind}?owner=<uuid>        → {"deleted":true}
DELETE /v1/nds-hearts/owners?owner=<uuid>               → {"deleted":3}

GET    /v1/nds-hearts/progress/{uuid}                   → {"progress":[{…}]}
PUT    /v1/nds-hearts/progress/{uuid}/{kind} {"progress":7} → 204
DELETE /v1/nds-hearts/progress/{uuid}/{kind}            → 204
DELETE /v1/nds-hearts/progress/{uuid}                   → 204

GET    /v1/nds-hearts/cooldowns/{uuid}                  → {"cooldowns":[{…}]}
GET    /v1/nds-hearts/cooldowns/{uuid}/{ability}        → {"ready_at":0}
PUT    /v1/nds-hearts/cooldowns/{uuid}/{ability} {"ready_at":…} → 204
```

Every write is idempotent: `put` is an upsert and the guarded delete names the
owner in the `WHERE`. Repeating one after a timeout cannot duplicate a heart or
remove it from a player who is not its owner. There is no PvP transfer route:
killing another player never moves a heart. The
schema lives in `internal/postgres/schema.sql` and is applied by the API's boot.

## Elections: one list, one template

An election is a **row**, not a screen. The screen of every election is the same
template:

| screen id | what opens |
|---|---|
| `elections` | list of topics (renderer `elections`) |
| `election:<slug>` | one election (template `election` + `elections.slug`) |
| `admin` | admin panel (renderer `admin`) |
| `admin:election:<slug>` | controls of one election (template `admin_election`) |

The suffix after `:` only says **which** election to fill; the screen that exists
in `screens` is always `election` / `admin_election`. Registering a new election
therefore needs no new screen — neither in the database nor in the jar.

- **Anyone can run** by clicking the nether star. It is idempotent: a second click
  says "you are already a candidate" instead of creating two heads.
- **One vote per player, per election.** There is no counter column: the total is
  `count(*)` on read. Changing a vote is an UPSERT on `votes` (the PK is
  `(election_slug, voter_uuid)`), so the vote returns to the previous candidate by
  itself.
- **The player can remove the vote** (click on the barrier) and stay with no vote
  at all. Removing is a `DELETE`; the count drops with no manual fix.
- **You cannot vote for yourself**, for a candidate of another election, nor after
  the deadline. A candidate that left the list is refused with a message (the old
  item may survive in the client).
- **The head you voted for glows.** It is feedback that needs no screen opened, and
  the lore also shows "Seu voto atual".

### Deadline and suspense

`elections.ends_at` (NULL = no deadline) is the end. `Ended()` is **derived from
the clock** on read, not a flag somebody must flip at midnight: after the deadline
the API refuses new votes and shows the countdown as "encerrada". The admin sets 1
day, 7 days, removes the deadline, closes now or reopens.

`elections.hide_results` is suspense: it hides the count from **everybody**
(including the admin's player menu, because a player menu is a player menu).
Hiding the number and still ordering by votes would give the result away — the top
head is the most voted — so with suspense the order falls back to the name. When
the election **ends** the result is revealed: suspense is for "who won?", not for
hiding the past.

## Renderers

`screens.renderer` decides how the screen is assembled:

| renderer | behaviour |
|---|---|
| `static` | only what is in `screen_items` |
| `elections` | fixed items + one item per election, in `config->'list_slots'` |
| `election` | fixed items + one `PLAYER_HEAD` per candidate, most voted first (or by name, with suspense), in `config->'candidate_slots'` |
| `admin` | fixed items + one item per election, in `config->'list_slots'` |
| `admin_election` | the controls of one election; the state-dependent ones (hide/show, close/reopen) are drawn by the service — the database stores the slot, not the item |
| `profile` | the viewer's head in `config->'head_slot'` (default 13); the categories are normal items whose lore uses `{st_*}` |
| `profile_mobs`, `profile_blocks`, `profile_items` | `static` + the axis list, in `config->'list_slots'` (default: the middle rows). The list arrives on the **click**, not from the database |
| `voice`, `voice_groups`, `voice_group` | the Voice Mobile screens; the state comes from the plugin (see below) |
| `shop` | market list (`shop`) or one shelf (`shop:<uuid>`): listings, wallet, chest, daily | 
| `forbes` | one row per wallet, richest first |
| `rank_*` | one scoreboard axis, in `config->'list_slots'`, paginated. The rows come from the `player_stats` cache, except `rank_professions`, which comes from the professions plugin on the click |
| `rank_guilds` | the guild hub (static) |
| `rank_guild_*` | the same ten axes summed per guild; `rank_guild_professions:<guild id>` is the per-person view of one guild |

An unknown renderer does **not** take the menu down: whatever the database holds is
drawn and the log says what was left out. A typo in one screen cannot erase the
others.

Banner items may also carry `patterns`, an array of `{ "pattern": "...",
"color": "..." }` values using Bukkit `PatternType` and `DyeColor` names. The API
transports these values unchanged; the plugin applies them to `BannerMeta` and
turns an invalid item into the normal per-slot barrier fallback.

### The profile does not read the database

The `profile` screen is the only one whose main content does **not** come from
Postgres. The statistics belong to the world, which belongs to the Paper server:
the API cannot know how many blocks the player mined. So the **plugin** reads
Paper and sends the numbers in the request itself.

That has three design consequences:

- **Nothing is stored.** The number is always the one from the instant of the
  click; there is no copy that can go stale waiting for a sync.
- **The items in the database are the skeleton.** Slot, material, name and lore
  live in `screen_items`; the service only replaces the `{st_*}`. Changing a
  category is an `INSERT`.
- **Only the profile screens pay the cost.** The plugin reads the statistics when
  the requested screen is `profile` or starts with `profile_`, because scanning
  materials and mobs is not free.

### The detail screens (profile_mobs / profile_blocks / profile_items)

A total alone tells no story: "2,216 mobs" does not say whether the player hunts
endermen or cows. Clicking a category opens the **list**, largest first.

The list does **not** travel in the `GET` query: ~50 names per axis do not fit in
a URL without inventing a format. It rides the `stats` object of `POST /v1/click`:

```json
{"player":{"uuid":"...","name":"..."},"screen":"profile","key":"profile.mobs",
 "stats":{"mobs_killed":2216,
          "mobs":[{"name":"Enderman","count":1794},{"name":"Zombie","count":300}]}}
```

Contract rules:

- The plugin **builds and sorts** the ranking (count desc, name asc on ties). The
  API draws what it received — it does not know how many mobs exist.
- Each row carries `icon` (a game material): a spawn egg for a mob
  (`ENDERMAN_SPAWN_EGG`), the block itself (`STONE`) or the item (`BREAD`). It
  comes from the plugin because only it has `Material`/`EntityType`; the API keeps
  no table of ~800 names. Without `icon` the API draws `BARRIER`.
- The API drops a row with `count <= 0` or a blank name.
- Opening `profile_mobs` straight from a URL works, but with no names: the API has
  nowhere to get them and shows "Nada registrado" instead of an empty screen.
- The click target is resolved by **key** (`profile.mobs`, `profile.blocks`,
  `profile.items`), not by slot — moving the category cannot break it.
- The list is cut by the number of free `list_slots` and never overlaps a button.

### The scoreboard (ranks / rank_*)

The Placar is the one place that ranks EVERYONE, including players who are
offline. The API cannot read the world, so each profile render upserts that
player's row into `player_stats` — the scoreboard is as fresh as the last profile
each player opened, and the screen's lore says so.

Ten axes: `rank_playtime`, `rank_mobs`, `rank_blocks`, `rank_items`,
`rank_deaths`, `rank_distance` and `rank_pvp` read one column of the cache; the
axis name becomes a column in ONE map (`axisColumns`), so a renamed axis fails
loudly instead of ranking everybody by the wrong column. Distances are printed
with `FormatDistance` ("1.2 km") instead of the raw centimetres.

The other three do not come from the cache. `rank_hearts` reads
`nds_hearts_owners` (the plugin mirrors ownership on every change) and the
NDSCoins door opens the same `forbes` screen as the balance hub: a wallet is a
fact, not a profile snapshot, so a player who never opened the profile still
counts. `rank_professions` is the exception below.

`rank_professions` is the exception: level and XP live in the `NDSProfessions`
plugin, and the ranking (up to 180 rows) does not fit in a GET query. It rides the
BODY of the click, exactly like the detail lists — so the screen opens from the
Placar hub's button and shows the honest empty notice when opened straight from a
URL. It is the only place a player can see everyone's profession: the professions
hub no longer has that list.

### The guild scoreboard (rank_guilds / rank_guild_*)

The guild Placar mirrors the player one axis for axis — the same ten axes, one
`rank_guild_*` screen each, all reached through the `rank_guilds` hub. A guild's
number is the SUM of its members. Each axis is summed per player first, so ONE
statement serves a cached column (`player_stats`), a count
(`nds_hearts_owners`) and a balance (`wallets`); the axis name becomes a query
in ONE map (`axisSources`), the guild twin of `axisColumns`.

`rank_guild_professions` is the twin of `rank_professions`: the plugin sends the
ranking in the click body and the screen sums the LEVELS ("Nível somado"),
because a level is not comparable to an XP amount. A guild with nobody in the
ranking appears with 0 and the lore still says how many members sent a portrait
("Com profissão: 3 de 13"). Clicking a guild row opens the per-person view of
the same axis (`rank_guild_professions:<guild id>`); "Ver por pessoa" flips
between the two. Without a portrait the screen says so instead of drawing zeros.

## Voice Mobile

The voice tab is a **proxy** for commands nobody gets right: `/dvc start`,
`/dvc stop`, `/dvc group join <id> <password>`. A player on a phone has no Simple
Voice Chat in the client and gets them wrong even more often — and is exactly who
depends on the Discord bridge.

- Session, groups, password and members live in Simple Voice Chat's memory. The
  plugin reads them through that API and sends a snapshot with the request — the
  same route the profile statistics take. The database stores no voice state: a
  copy would lie on the first restart.
- The API returns a `command` and the **plugin** dispatches it as the player,
  going through every permission and plugin of the server. `start`/`stop` are the
  DVC's; leaving is `dvc group leave` (the DVC is what keeps the group-to-bot link
  up to date). Joining has two paths because Simple Voice Chat's own
  `/voicechat join` starts with `checkNoVoicechat` (`isCompatible`): it refuses
  any client without the mod, so a Bedrock/DVC player never reaches `joinGroup`.
  A player with the mod gets `voicechat join <uuid>`; a DVC-only player gets
  `dvc group join <friendly id> [password]`, the only path the bridge accepts.
  The friendly id is not derivable from the UUID, so the plugin reads it from the
  DVC's `GroupManager.groupFriendlyIds` and sends it in the snapshot as `dvcId`;
  without it the API refuses honestly instead of returning a command that cannot
  work. The raw `/dvc group list` and `/dvc group info` helpers are also exposed
  for players who want the DVC's own IDs and output.
- The home (`nds`) has the **Voice Mobile** door at slot 40, opening `voice`.
  The module switch hides that row when `voice` is off; the row and its icon stay
  in the database for when it returns.
- After a command that changes voice state (`start`/`stop`/`leave`/join) the
  plugin reopens the current voice screen one second later with a fresh
  snapshot (`voice.refresh`), so the screen shows the new state instead of the
  one rendered before the command ran. The raw list/info helpers only print in
  chat and leave the screen alone.
- A group password is asked for in chat and **never reaches the API** as a stored
  value: the plugin sends the command and Simple Voice Chat (or the DVC on the
  bridge path) compares.
- The DVC bot limit appears **nowhere**: it is the size of the `bots` list in
  `config.yml` and changes without a deploy. Hard-coding "3" would lie the next
  day; the DVC is the one that refuses, with its own message.
- `voice_groups` answers 404 when voice is unavailable — there is no group screen
  to show.

### The client matters as much as the bridge

The snapshot carries the player's **own client**, read straight from Simple Voice
Chat: `mod` is `isInstalled()` (the mod is in the client) and `connected` is
`isConnected()` (that mod already handshook). Without them every player saw the
same "start the Discord bridge", including the ones who already had audio — which
is what "the menu does not recognise the mod" looked like.

- `mod` and `connected` **replace** the start button with `voice.mod`
  ("Mod detectado"). Telling somebody with audio to set up audio is a lie the
  screen used to tell.
- Installed-but-not-connected is a real state: the mod is there and a blocked UDP
  port kept it from talking. The lore says which of the two it is, instead of
  sending the player to look for a bug in the menu.
- The click runs **no command**. It is a report, not a promise, and
  `voice.mod` is a `message` action for that reason.

### The bridge is a dependency, not code

`/dvc start` only exists when `voicechat-discord` is installed. The plugin was
always able to talk to it; the server simply never had it, so the screen sat on
"a ponte do Discord não está instalada" forever.

- The jar (3.2.2, `paper`, declares `26.3`) is downloaded **inside the plugin
  image** with a pinned `sha256`, because the final stage is busybox and a stale
  CDN file must fail the build, not the voice server.
- The initContainer copies it to `plugins/voicechat-discord.jar` and rewrites
  `plugins/voicechat-discord/config.yml` from the `dvc-config` ConfigMap every
  boot, the same way it rewrites the NascerDoSol config.
- `DVC_BOT_TOKEN` and `DVC_VOICE_CHANNEL` come from the `minecraft` Secret
  (`optional: true`), so the pod boots before they exist and the DVC logs
  "missing token property" instead of taking the game down. Fill them with
  `k8s/bootstrap/minecraft-dvc-secret.sh`.
- `voice_dvc_install.feature` guards that wiring by reading the real manifests:
  the jar reaching the volume, the config being generated, the token never being
  in git.

### One voice server, not two

The restored volume also carried **PlasmoVoice** next to Simple Voice Chat: two
voice servers, both speaking the voice protocol, and nothing in the menu using
the second. The initContainer removes `PlasmoVoice*.jar`, `pv-addon-groups*.jar`
and their data folders on every boot — a hand-written `rm` would come back with
the next restore.

## NDSCoins: the market, the Forbes, the welcome bonus and the missions

The server currency. Players put items up for sale, anybody can buy, and every
purchase is announced in chat. The model is small on purpose:

| screen id | what opens |
|---|---|
| `ndscoin` | the root: balance, the Pix door, the five daily missions and the four weekly missions |
| `shop` | the market: one row per item, plus "my shop", the selling chest and the sorts |
| `shop:<uuid>` | one player's shelf (template `shop` + the seller uuid) |
| `forbes` | everybody's balance, richest first (door in the `ranks` Placar) |

One template draws both the market and a shelf — the same trick as elections, so
a new seller never needs a new screen.

### Where money comes from

- **First join** — `POST /v1/players/joined` credits exactly 100 NDSCoins once
  per player. The primary key of `welcome_bonuses` is the rule: a replayed event
  or a second replica inserts nothing and pays nothing.
- **Daily missions** — five missions are drawn from a pool of twenty-three by a
  hash of the server's date, so every replica shows the same five without storing
  the choice. Progress is `now - baseline`, where the baseline is the player's
  lifetime statistic on the first online poll of the day (login, midnight, or
  the first screen open for an older plugin). Rewards are credited automatically
  on the live feed poll (`POST /v1/notifications`), gated by the
  `mission_claims` primary key; the `ndscoin_claim` click stays as an idempotent
  fallback. The rotation has **no PvP**: killing players was replaced by fishing
  (`Pool` in `internal/domain/ndscoin/model.go`), and rewards were cut to ~40%.
  The cut is dated (`rewardCutover`), so a day that already started keeps its
  frozen table — a nerf never reaches backwards into a day in progress.
- **Weekly missions** — four harder, better-paying missions (one per metric at
  most) drawn by a hash of the Monday week start in Brazil. They use their own
  baselines and claims (`mission_week_baselines`, `mission_week_claims`), count
  the whole Monday–Sunday week, and are paid automatically by the same feed
  poll. They show up in the inbox and the statement like any other reward.
- **Sales** — a tax leaves circulation on every sale. The rate is 5% by default
  and the admin can change it in game (the `ndsa` central writes
  `server_settings.shop.tax_percent`); the buyer pays the listing total, the
  seller receives `total - floor(total * rate / 100)`, and a refund returns the
  buyer's full payment (the tax comes back with it). Each sale stores the tax it
  paid, so changing the rate never rewrites the past.

### Money and item never diverge

Every operation that touches custody is **one Postgres transaction**:

- **List** — the plugin takes the item out of the hand, serializes it and sends the
  bytes with the price answer; the API writes `item_data` + `qty` + `unit_price`.
- **Buy** — `BEGIN; lock the listing FOR UPDATE; debit the buyer; credit the
  seller; write the sale; decrement (or delete) the listing; COMMIT`. All of it or
  none of it.
- **Remove** — the row is locked, deleted and the payload returned in the same
  transaction. Remove and buy cannot both win: whoever gets the lock first wins,
  the other re-reads and finds nothing.

Three guards, in layers, because this is the part that must never lose money:

1. `UPDATE ... WHERE balance >= total` — the common refusal is a clean
   `ok:false`, not an exception.
2. `CHECK (balance >= 0)` on `wallets` — a future bug that forgets the `WHERE`
   fails at COMMIT instead of minting a negative wallet.
3. `FOR UPDATE` on the listing — two buyers of the last unit cannot both read
   `qty: 1`. Tested (`shop.feature`, two goroutines).

A fourth guard protects the multiplication itself: `total = qty × unit_price` is
computed only after checking it fits in an `int64`. Without it a large price times
a large quantity wraps to a **negative** total, and `balance >= total` is true for
every wallet — the database `CHECK` would refuse the credit, but by luck, not by
design. The unit price also has an explicit ceiling (`shop.MaxUnitPrice`, one
billion) so a typo cannot create a number nobody can pay.

Buying asks **how many units** (1..qty), so a shelf of 192 gunpowder can serve
several buyers. The lore shows quantity, unit price and the listing total.

### The item is an opaque payload

`shop_listings.item_data` is what the plugin serialized — the API never parses it.
Parsing NBT here would mean both sides agreeing on a serializer, and any
disagreement silently hands the buyer a different item (an enchantment, a custom
name, durability gone). The payload is a template of **one** unit; `qty` is the
truth, so selling 4 of 10 decrements the number and never edits the bytes.

The delivery travels back in the click result (`item`), because only the plugin
knows whether the inventory has room.

### The one gap, and its compensation

Delivery happens after the purchase commits. If it fails there — the player
disconnected between the click and the item — the money moved and the payload left
the shelf without reaching anybody. `POST /v1/sales/{id}/refund` undoes it: buyer
refunded, seller debited, payload back on the seller's shelf, sale marked
`refunded_at` — one transaction, and the sale id **is** the idempotency key, so a
retried call cannot pay twice.

If the seller already spent the coins the refund is **refused** and nothing is
undone: undoing half would mint coins for the buyer. The sale row stays as the
record of what is owed.

### Daily coin

10 NDSCoins per real day, collected by clicking the wallet row in the shop: there
is no separate button, so the balance line is the way to earn one. `daily_claims`
has `(player_uuid, claim_date)` as primary key — two simultaneous clicks race on
that key and only one inserts, so there is no window between "already claimed?"
and "credit". The date is computed in `America/Sao_Paulo`, never from the
client's clock.

### Forbes

`wallets` ordered by `balance DESC, lower(player_name) ASC`. The name is the
tiebreak so two equal balances never swap places between reads — a ranking that
shuffles under the player's eye looks like a bug.

## Back and Close

Every screen has **Close** (action `close`). Every screen but `main` has **Back**,
and Back goes up **one level**:

| screen | Back goes to |
|---|---|
| `elections`, `profile`, `admin`, `voice` | `main` |
| `election:<slug>` | `elections` |
| `admin:election:<slug>` | `admin` |
| `profile_mobs`, `profile_blocks`, `profile_items` | `profile` |
| `voice_groups` | `voice` |
| `voice_group:<uuid>` | `voice_groups` |

The home screen has no Back because there is nowhere to go back to — a button that
reloads the same screen looks like a defect. Jumping straight to the home screen
from a deep one would erase the path: whoever is adjusting an election wants to
return to the election list.

## Actions and keys

`screen_items.action` is JSON:

```json
{"type":"open","screen":"election:mayor"}   opens another menu
{"type":"close"}                            closes
{"type":"message","text":"&7hi"}            sends a chat message
{"type":"command","text":"dvc start"}       the plugin runs it as the player
{"type":"vote","candidate":"cand_x"}        votes for the candidate
{"type":"election_signup"}                  signs the clicker up as a candidate
{"type":"vote_clear"}                       removes the player's vote
{"type":"admin_create"}                     asks for the name of a new election in chat
{"type":"admin_toggle_results"}             turns suspense on/off
{"type":"admin_status"}                     closes or reopens, depending on the state
{"type":"admin_set_end","text":"24h"}       sets the deadline (empty removes it)
{"type":"admin_close_now"}                  closes now
{"type":"admin_reopen"}                     removes the deadline and reopens
{"type":"noop"}                             nothing (answers "Slot vazio.")
```

**Derived** items (candidate heads, election rows, the state controls of the
panel, voice groups) do not exist in `screen_items`: the click on them is
recognized by the `key`, which carries the target (`election.cand.<id>`,
`election.item.<slug>`, `admin.item.<slug>`, `voice.item.<uuid>`) or the action
(`admin_election.hide`, `admin_election.status`, `voice.start`). A derived item
**wins** over the static one in the same slot — that is how the panel swaps
"Encerrar" for "Reabrir" without duplicating.

Every `admin_*` action requires `admin: true`. Reading an admin screen without the
flag is **403**; the action without the flag is `ok:false` with "permissão".

## Placeholders

In `name` and `lore`, replaced per player at render time:

| placeholder | becomes |
|---|---|
| `{player}` | the viewer's name |
| `{my_vote}` | the candidate this player voted for in that election (or "ninguém ainda") |
| `{deadline}` | "Termina em 23h 59m" or "Votação encerrada." |
| `{deadline_admin}` | the deadline spelled out with the date, for the panel |
| `{election}` | the election title, colour-stripped |
| `{results}` | "visível" or "escondida" |
| `{total_elections}` | how many topics exist |
| `{st_play_time}` | play time, e.g. "18h 2m" |
| `{st_mobs}` | mobs killed, with thousands: "2.216" |
| `{st_blocks}` | blocks mined: "10.750" |
| `{st_items}` | items used: "16.966" |
| `{st_deaths}` | deaths |
| `{st_distance}` | distance walked: "23.3 km" |
| `{st_top_mob}` | "Mais morto: Enderman (1.794)" or empty |
| `{st_top_block}` | "Mais minerado: Stone (3.647)" or empty |
| `{st_pvp}` | players taken down by you (PVP), with thousands |

### PVP has no list

The game records `player_kills` as a **total** but does not record *which* player
was killed: `killed`/`killed_by` only have the mob type. That is why "Jogadores
mortos" is a category with a number and no detail screen — the list would show the
same total again. Clicking it explains that instead of opening an empty screen.

The `{st_*}` come from the **plugin**, not from a query: they arrive in the query
of `GET /v1/screens/profile` (prefix `st_`) and in the `stats` object of
`POST /v1/click`. A missing key becomes zero — an older plugin opens the profile
with zeros, never with an error.

It is plain string replacement, not a template engine: the database is edited by
non-programmers, and a template engine would open the door to a screen executing
something. The queries only run when an item actually uses a placeholder.

## Inside: event-driven CQRS

There are only two messages on the bus:

| message | handler |
|---|---|
| `menu.RenderQuery` | `kernel.Render` |
| `menu.ClickCommand` | `kernel.Click` |

A **module** plugs into the kernel and contributes renderers, action handlers,
prompt handlers, key resolvers and placeholder values:

```go
type Module interface {
    Name() string
    Renderers() map[string]Renderer
    Actions() map[string]ActionHandler
    Prompts() map[string]ActionHandler
    ResolveKey(ctx, key, req) (ui.Action, bool)
    Placeholders(ctx, req) (map[string]string, error)
}
```

A command handler returns `cqrs.Outcome{Result, Events}`. The bus publishes the
events **after** the handler succeeds and **synchronously**; a failing subscriber
is logged and never fails the command (an audit log must not break a vote), and a
failed handler publishes nothing, so a subscriber never observes a half-applied
change.

The kernel hands each module a `Request.Render(ctx, screenID)` callback, so a
module redraws the screen the click came from without owning a second copy of the
kernel's rules (placeholders, slot merge, admin check).

Poll events: `poll.created`, `poll.updated`, `poll.option_added`,
`poll.vote_cast`.

## Schema and seed

`schema.sql` and `seed.sql` are embedded (`go:embed`) and applied on boot,
idempotently: `CREATE TABLE IF NOT EXISTS` plus `ON CONFLICT DO NOTHING`, so two
replicas starting together do not fight and a restart never undoes curation done
in the database.

There is no separate migration file on purpose: the service has only just gone
live, so the database is recreated from this pair instead of being patched.
Versioned migrations start from the schema above.

## The old election, and `ops/transpose-elections.sql`

Polls replaced the elections feature (players signed up as candidates; now the
owner defines the options). The old tables `elections`, `candidates` and `votes`
are still there and nothing reads them — but they are **not dropped on boot**.
They used to be, which was fine while they only held test data; production had a
real election with 29 votes when polls shipped, and a boot would have thrown
them away.

The transposition is a one-off script the operator runs **after** the new API
has booted once (the boot is what creates `polls`):

```bash
kubectl -n persistence exec -i <postgres-pod> -- \
  psql -U minecraft -d minecraft -v ON_ERROR_STOP=1 \
  < apps/minecraft-api/ops/transpose-elections.sql
```

It never deletes anything, keeps every vote with its timestamp, and is
idempotent (option ids are derived from the candidate id, so a second run maps
the same candidate to the same option). It prints the before/after count per
election; drop the old tables by hand once that looks right.

`time/tzdata` is embedded in the binary (`main.go`): the image is distroless and
has no system zones, so without it the admin panel dates would come out in UTC.

## Run locally

```bash
docker run -d --rm --name mcpg -p 15432:5432 \
  -e POSTGRES_PASSWORD=mc -e POSTGRES_USER=mc -e POSTGRES_DB=mc postgres:16-alpine

DATABASE_URL="postgres://mc:mc@127.0.0.1:15432/mc?sslmode=disable" \
API_KEY=dev HTTP_ADDR=:8099 go run .

curl -s -H "X-Api-Key: dev" \
  "http://127.0.0.1:8099/v1/screens/elections?uuid=11111111-1111-1111-1111-111111111111&name=Alex"
```

## Operation in the cluster

`k8s/apps/applications/minecraft-api/` — Deployment + ClusterIP Service, **no
Ingress**. The only consumer is the plugin, which runs in the `minecraft` pod
(namespace `applications`), from inside the cluster; publishing `/v1/click` on the
internet would let anyone vote in anyone's name (the API trusts the UUID and the
admin flag the plugin sends).

The other half of the pair is `k8s/apps/applications/minecraft/` (the Paper server
with the plugin). Bringing both up from a backup — world restore, first boot, how
to check — is the runbook
[`docs/minecraft-restore.md`](../../docs/minecraft-restore.md).

Secrets (once, on the host):

```bash
sudo install -m 700 k8s/bootstrap/minecraft-secret.sh /usr/local/sbin/
sudo minecraft-secret.sh     # creates role+database `minecraft` and the Secrets
```

The database lives in the `persistence` Postgres — there is no PVC of its own for
five small tables.

## Tests

The scenarios are Gherkin (`tests/features/*.feature`) running against a **real**
Postgres (testcontainers) and the real router (httptest). Without Docker the suite
is skipped.

```bash
go test -count=1 ./...
```

| file | covers |
|---|---|
| `menu.feature` | render, API key, 404, click by key, a new menu is an INSERT |
| `elections.feature` | main menu, election list, countdown, "coming soon" |
| `election.feature` | sign up, vote, change, remove, order, one vote per election |
| `admin.feature` | 403 without admin, suspense, deadline, close/reopen, create |
| `profile.feature` | profile categories, `{st_*}` formatting, per-player isolation |
| `profile_detail.feature` | ranking lists, icons, the empty-list notice, the cut by slot |
| `navigation.feature` | Back goes up one level from every screen |
| `voice.feature` | session, groups, commands, password prompt, 404 for a gone group |
| `shop.feature` | listings, purchase, removal, insufficient funds, no items, Forbes, the refund, two buyers racing for the last unit |
| `ndscoin.feature` | first-join bonus, dev bootstrap, the root screen, daily/weekly missions and automatic payouts, the statement |
| `tax.feature` | the default 5%, the admin changing the rate in `ndsa`, 0% exempt, invalid values refused, a past sale keeping its tax |

What the tests prove, and a fake would hide: the `UNIQUE (election_slug,
player_uuid)` that prevents two heads in one election, the UPSERT that moves the
vote instead of adding a row, the `DELETE` that removes without leaving trash, the
derived count that gives the vote back to the previous candidate, and — in the
market — that a refused purchase leaves every balance and every listing untouched,
that a purchase moves coins instead of creating them, that the payload comes back
byte for byte, and that a refund is idempotent.

The assertions read the **render**, never the table: a correct count in the
database that never reaches the head resolves nothing.

## Going further

- **New menu**: `INSERT INTO screens` + `INSERT INTO screen_items`. Tested
  (`menu.feature`, "um menu novo é só um INSERT").
- **New election**: click "Nova votação" in the panel (it asks for the name in
  chat) or `INSERT INTO elections`. No new screen. Tested in `admin.feature`.
- **Bigger screen**: `size` up to 54; candidates beyond the slots simply do not
  appear (paging would need state in the plugin).
- **Another renderer**: `static`, `elections`, `election`, `admin`,
  `admin_election`, `profile*`, `voice*`, `shop`, `forbes`. Anything else fits in
  `screen_items` without code.
- **Change the daily amount**: `shop.DailyAmount` in `internal/domain/shop`.
- **Change the listing limit**: `shop.MaxStack` (192 = three stacks).
- **Change the price ceiling**: `shop.MaxUnitPrice` (1 billion NDSCoins).
