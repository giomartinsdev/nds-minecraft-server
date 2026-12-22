> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.
>
> **Update:** the old election system, its migration script and its tests were
> removed from the project. Polls (`polls`/`poll_options`/`poll_votes`) are the
> only voting system today; this document keeps the record of the 2026-11-17
> release and the poll rules that still apply.

# Plan: polls + professions in production

Written on 2026-11-17, after measuring the cluster. **Do not execute in the wrong
order**: the first two steps are read-only and change nothing.

## The order, on one screen

| # | what | changes what | needs a release? |
|---|---|---|---|
| 0 | check the pod's `api-url` | nothing (read) | no |
| 1 | `pg_dump` of both databases | nothing (local files) | no |
| 2 | bring `elections`/`candidates`/`votes` from prod to `minecraft_dev` | live database, idle tables | no |
| 3 | run `transpose-elections.sql` | **the poll appears in the players' menu** | no |
| 4 | delete the 2 test polls | players' menu | no |
| 5 | merge `dev` → `main` | restarts the game + prod API | **yes** |
| 6 | check in game | nothing | no |
| 7 | drop the old tables (another day) | live database | no |

Steps 2–4 work **without** step 5, because the dev API already runs the new code
and it is the one serving the menu. Step 5 is independent: it brings the same code
to the production image. If step 5 goes wrong, the database is settled and the menu
keeps working.

## What the measurement found (and changes the plan)

### 1. The players' server does NOT use the production database

The `applications-dev/minecraft` pod is the real server (players join it:
`TaldoJovis`, `UkesleyJ` in the log). Its `config.yml` says:

```
api-url: "http://minecraft-api-dev.applications-dev.svc.cluster.local:8099"
```

And the key in Secret `minecraft/MC_API_KEY` is **identical** to the one in
Secret `minecraft-api-dev/API_KEY`. That is: **the menu the players see comes from
the `minecraft_dev` database**.

This was decided in `aa2dc00c` ("points game server to minecraft-api-dev"), on
12/11. The `docs/minecraft-dev.md` doc still describes the opposite — it is
outdated.

### 1b. The switch only took effect today, 21:29

The `config.yml` inside the PVC is rewritten on every boot (`sed` from the
ConfigMap). The 12/11 commit changed the ConfigMap, but **the pod did not restart
until today**: the file has `mtime 2026-11-16 21:29 -0300`, and the pod started at
`2026-11-17T00:28:58Z`. Until 21:29 today the game was still talking to the
**production** API.

That is what explains the 29 votes being in `minecraft`: **all** of them were
recorded before the switch — the last at 21:07. It is not an "old" election, it is
the election that just happened.

One unresolved detail: the production API still recorded a sequence of clicks at
`00:54:42Z` (21:54 local), 26 minutes **after** the pod restart — a 7465-byte
response, the whole screen. After that, zero. Either it was the old pod finishing
up, or there is a second client I did not find. Step 0 rechecks this at execution
time; if the production API starts receiving clicks again, stop.

The UUIDs are `offline-mode` (`online-mode=false` in `server.properties`), so the
same player has the same UUID on any server — the transposition matches whoever
voted.

### 2. Where the real state of each database is

| data | `minecraft` (production) | `minecraft_dev` (what the players use) |
|---|---|---|
| mayor election votes | **29** (12/11 to 16/11, last at 21:07) | 0 (tables do not even exist) |
| wallets | 2 | 6 |
| virtual chest (live slots) | 0 | 522 |
| screen items | 615 | 2052 |
| polls | 0 (no table) | 2, both test ones |
| `player_stats` | table does not exist | 3 rows |

Conclusion: **the live state is in `minecraft_dev`**. The 29 election votes are
in the production database, which no pod reads today — they are the real votes of
an election the players voted in when the server still pointed to the production
API.

Nobody lost a vote: they are sitting in the wrong database.

### 3. A test poll is in front of the players

`minecraft_dev` has:

```
eleicoes-para-prefeito | Eleições para prefeito | opções: TaldoJovis, a, enizim, tiokau | 1 voto
qual-meu-nome          | qual meu nome          | 1 voto
```

They are tests. The first one **looks like** the real election and is not.

## Decision the plan assumes

**Keep the players on the `minecraft_dev` database** and bring the 29 votes from
production over to it. Reason: the opposite (pointing the game at the production
database) would require migrating 522 chest slots, 6 wallets, all screen items,
and the stats — a migration of live state with the server running. Bringing 33
rows (1 election + 3 candidates + 29 votes) is orders of magnitude smaller.

The debt is recorded at the end: one day the players' server has to point to the
production API.

---

## Step 0 — Confirm the split-brain (2 min, changes nothing)

```bash
ssh ubuntu@168.138.135.6 '
  P=$(sudo k3s kubectl -n applications-dev get pods \
        -l app.kubernetes.io/name=minecraft -o jsonpath="{.items[0].metadata.name}")
  echo "== which API the game talks to"
  sudo k3s kubectl -n applications-dev exec $P -c minecraft -- \
    grep "api-url" /data/plugins/NascerDoSol/config.yml
  echo "== does the production API still receive clicks? (should be 0)"
  sudo k3s kubectl -n applications logs \
    $(sudo k3s kubectl -n applications get pods -l app.kubernetes.io/name=minecraft-api \
      -o jsonpath="{.items[0].metadata.name}") --since=10m 2>&1 | grep -c "v1/click" || true
'
```

The `|| true` at the end exists because `grep -c` exits with 1 when the count is
`0` — without it the command looks like it failed precisely in the good case.

If `api-url` contains `minecraft-api-dev` and the production counter is `0`, the
plan below is the right one.

**Stop and let me know** if:

- `api-url` contains `minecraft-api` (production) — the plan flips: then the
  players are already on the production database and what is missing is the
  reverse;
- the production counter is different from `0` — it means there is another client
  talking to the production API, and step 2 would be copying votes from a database
  that **keeps** receiving new votes. In that case the transposition needs to be
  redone at cutover time, not before.

## Step 1 — Backup of both databases

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    pg_dump -U minecraft_api -d minecraft_dev' > dev-antes.sql
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence exec postgres-f5cc97c-pzzzs -- \
    pg_dump -U minecraft -d minecraft' > prod-antes.sql
```

Without both files, do not proceed. The two together are ~500 KB (measured: 473 KB
for the dev one).

> Check that `prod-antes.sql` has content: the production `pg_dump` writes its
> warnings to **stderr**, and with an `ssh` that swallows stderr an empty dump
> looks like a good dump. `grep -c "COPY public" prod-antes.sql` must be > 0.

## Step 2 — Bring the production election to the live database

Copy ONLY the three old tables (not the whole database, which would overwrite the
522 chest slots).

Without `--data-only`: the tables do not exist yet in `minecraft_dev` (checked: 0
relations with those names), so the dump needs to bring the `CREATE TABLE` along.

Without `--no-owner` the dump comes out with `ALTER TABLE ... OWNER TO minecraft`,
and `minecraft_api` (who connects to `minecraft_dev`) **is not a member** of the
`minecraft` role — `psql` dies on `must be able to SET ROLE "minecraft"`. With
`--no-owner`, the tables are born with the connection's owner (`minecraft_api`),
just like the live tables (`polls`, `wallets`, `screens`). I rehearsed both paths.

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence exec postgres-f5cc97c-pzzzs -- \
    pg_dump -U minecraft -d minecraft --no-owner --clean --if-exists \
      --table=elections --table=candidates --table=votes' > eleicao.sql
```

`--clean --if-exists` makes the step re-executable: the dump starts with
`DROP TABLE IF EXISTS votes/elections/candidates`. I rehearsed two runs in a row
and both pass. The three tables are precisely the ones being restored, and nothing
beyond `poll_votes` (which is already a copy) depends on them — so dropping and
recreating loses nothing.

`pg_dump` comes out with `\restrict`/`\unrestrict` and `SET transaction_timeout
= 0` — both databases are **PostgreSQL 17.11** (measured in both pods), so none of
that needs filtering. The old note "dev is PG 16" was wrong. I rehearsed the raw
dump, unfiltered, and it applies cleanly.

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec -i postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -v ON_ERROR_STOP=1' < eleicao.sql
```

The `elections`/`candidates`/`votes` tables are born along with the dump (it
brings the `CREATE TABLE`). Check:

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -c "select count(*) from votes"'
```

Expected: **29**.

## Step 3 — Run the transposition

```bash
scp modules/api/ops/transpose-elections.sql ubuntu@168.138.135.6:/tmp/
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec -i postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -v ON_ERROR_STOP=1' < /tmp/transpose-elections.sql
```

Expected output:

```
NOTICE:  transpose: eleicao-do-prefeito -> poll Eleição do prefeito! (options=3, votes=29)
 eleicao-do-prefeito |        29 |        29 |       3
```

`old_votes = new_votes = 29`. Rehearsed end to end against the real
`minecraft_dev` database, in a `BEGIN…ROLLBACK`: raw dump → script → delete test
polls → apply `schema.sql` + `seed.sql` (what the API boot does) → the 29 votes
are still there. Distribution 18/9/2, timestamps preserved, second run without
duplication.

> The script needs a `search_path` with `public`. The `psql` of a dump sets
> `search_path = ''`, and `transpose-elections.sql` does not qualify the table
> names. Run as a standalone file (`psql -f`), `search_path` is the default, so it
> works; concatenated with a dump, it fails with `relation "elections" does not
> exist`. If you are going to run it alongside something else, prefix it with
> `SET search_path = public;`.

## Step 4 — Delete the test polls

The players must not see `qual-meu-nome` or `eleicoes-para-prefeito` (without an
accent, with options `a`, `enizim`).

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev \
      -c "DELETE FROM polls WHERE slug = '"'"'eleicoes-para-prefeito'"'"'" \
      -c "DELETE FROM polls WHERE slug = '"'"'qual-meu-nome'"'"'" '
```

One `-c` per poll: inside `ssh` single quotes, a single quote is `'"'"'`, and two
of them in the same string become a mess that has already gone wrong once.
Separated, each line can be verified on its own.

Check what the players will see:

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -c \
    "select p.slug, p.title, p.hide_results, p.ends_at, count(v.*) as votos
       from polls p left join poll_votes v on v.poll_slug = p.slug
      group by 1,2,3,4 order by 1"'
```

Expected: **one** row, `eleicao-do-prefeito`, `hide_results = t`, `votos = 29`.

## Step 5 — Code release (`dev` → `main`)

I measured what is **already** in `main` and what is missing:

| piece | digest in `main` | digest in `dev` | needs merge? |
|---|---|---|---|
| `NascerDoSol` (menu jar) | `22b2358` | `22b2358` | **yes**, only for the source — the jar is already right |
| `NDSProfessions` | `2df2241` | `2df2241` | **yes** — source does not exist in `main` **and** the digest is from code prior to `a6f341bd` |
| `minecraft-api` | (main) | (dev) | **yes** — 83 files, `polls`/`professions` |

The menu jar already runs `nds`+`ndsa` in the pod today (checked by reading
`plugin.yml` from inside the PVC). The professions one **does not**: the
`plugin.yml` of the jar in the PVC still says `aliases: [profissao, profissoes,
jobs]`, that is, digest `2df2241` is from code prior to `a6f341bd`. What is still
not in `main` is the **source code** of the two plugins and the API — the digest is
equal to `dev`'s only because of the `ops(dev):` carries, and no workflow can
rebuild from there.

```bash
git checkout main && git pull --rebase origin main
git merge --no-edit origin/dev
git push origin main
```

The merge is clean: rehearsed in a worktree, no conflict, 114 files.

Since `main` gets `modules/professions/**` and `modules/plugin/**` for the first
time, the two release workflows fire (~10 min). Expected result:

- `Plugin de Profissões` → **new** digest (`jobs`/`profissao`/`profissoes` out of
  tab-complete). The pod restarts, because the `professions` initContainer changes
  image.
- `Plugin do Minecraft` → digest probably **equal** to the current one (the source
  has not changed since the carry); `bump-digest.sh` exits 0 and commits nothing.
- `Go deploy` → production `minecraft-api` rebuilt and restarted (see below).

The `minecraft-nds-dev` `deployment.yaml` is **identical** between `main` and
`dev` (checked with `git diff`) — the only diff in `k8s/` is a comment in the
ConfigMap, and there is no `checksum` annotation on the pod. So the game restart
comes from the professions digest, not from the ConfigMap.

**The merge restarts the game server.** Warn in chat beforehand. Do not do it with
people online in the middle of a vote.

The merge also rebuilds and restarts the **production API** (`go-ci-cd.yml` fires
with `apps/**` in `main`). It boots with the new schema and, on boot, creates the
`polls`/`poll_options`/`poll_votes` tables in `minecraft`, runs the seed (615 →
2052 screen items), and leaves `polls` **empty**. Rehearsed in a `BEGIN…ROLLBACK`
against the real production database: the 29 votes in `votes` survive, the schema
only uses `CREATE TABLE IF NOT EXISTS` and `ADD COLUMN IF NOT EXISTS`, and there
is no more `DROP`. The production election is **not** transposed automatically —
it migrates through the step 3 script, and only to `minecraft_dev`.

After CI, ArgoCD applies and the pod recreates. Check:

```bash
ssh ubuntu@168.138.135.6 '
  P=$(sudo k3s kubectl -n applications-dev get pods \
        -l app.kubernetes.io/name=minecraft -o jsonpath="{.items[0].metadata.name}")
  sudo k3s kubectl -n applications-dev exec $P -c minecraft -- python3 -c "
import zipfile
for jar in (\"/data/plugins/NascerDoSol.jar\", \"/data/plugins/NDSProfessions.jar\"):
    print(\"==\", jar)
    print(zipfile.ZipFile(jar).read(\"plugin.yml\").decode())
" | grep -E "^==|^commands:|^  [a-z]+:|aliases"
'
```

Expected: `commands:` with `nds` + `ndsa` (no `nascerdosol`) in the first jar, and
`prof:` **without** `aliases` in the second.

> The dev API already runs the new code (`polls`, `professions`). If step 5 fails,
> steps 2–4 remain valid — they only touch the database.

## What was executed on 2026-11-17 (01:38–01:50 UTC)

| step | state |
|---|---|
| 1 — backups | `dist/backups-20261117/dev-antes.sql` (473 KB) and `prod-antes.sql` (82 KB, 29 votes checked) |
| 5 — merge + release | **done**: fast-forward `8e795253..2b5ea055`; 4 workflows green |
| — production API | digest `6ac192aa`, pod `minecraft-api-6f7cc94f68-hsntw`, `polls` tables created on boot |
| — plugins | `NascerDoSol` `c088473e` (already the same code), `NDSProfessions` `a9be87f6` (**without** `/jobs`) |
| — game | restarted at `01:44:28Z`, `Done (33.9s)`, both plugins loaded |
| 2 and 3 — transposition **in production** | **done**: 29 → 29 votes, 3 options (N3f4u 18, Ezinim 9, Tio_Kau 2), timestamps 12/11→16/11, deadline 19/11, `hide_results = t` |
| 4 — delete test polls | **not done in dev**: the 2 are still there (they were restored after I deleted them by mistake) |

Checked via the production API, as player TaldoJovis:

```
title: &e&lEnquete &8› &e&lEnquetes
'Ezinim'  | &8Contagem em segredo
'Tio_Kau' | &8Contagem em segredo
'N3f4u'   | &8Contagem em segredo / &a✔ Seu voto   (glow: true)
```

## What remained open — read before announcing the election

**The poll is in the production database and the game reads the dev database.** I
measured both sides after everything:

```
prod:  1 poll (eleicao-do-prefeito, 29 votes)   <- production API serves it
dev:   2 polls (the two test ones, 2 votes)      <- the GAME reads it
```

That is: whoever joins `mc.giomartins.dev` **does not see the election** — they see
the two test polls. The transposition is right and complete, but the players'
server still points to `minecraft-api-dev` (step 0).

Two ways out, and the choice is yours:

1. **Point the game at the production API** — change the `api-url` of the
   `nascerdosol-config` ConfigMap in `dev` + merge into `main` + rotate
   `MC_API_KEY` to the production key. It is the "right" path, but the production
   database does not have the players' wallets/chest/stats (2 wallets vs 6; 0 chest
   slots vs 32). It loses game state.
2. **Transpose in dev as well** — the same poll with the same 29 votes shows up in
   the menu the players already use, without touching `api-url`. The two copies
   diverge starting from a new vote: whoever votes in dev stays only in dev.

Option 2 is the only one that shows the election **today** without migrating game
state. I will do it when you say so.


Join `mc.giomartins.dev` and:

1. `/nds` opens the menu; `/nds @p` responds `Uso: /nds`.
2. `/ndsa` opens the admin hub (OP only).
3. Professions through the menu (Choose / Switch / Sub); **`/prof` no longer
   exists** — neither `/jobs` nor `ndsprofessions:prof`. Staff use `/ndsa
   profissao`.
4. Polls → **Eleição do prefeito!** → deadline 19/11, and each player who voted in
   November sees "✔ Seu voto" on the option they chose. The scoreboard stays
   **hidden until 19/11** (`hide_results = true`): it shows "Contagem em segredo",
   with no numbers — it is the suspense the election already had, not a bug. After
   the deadline, the total for each option becomes public on its own.

> You can verify a player's vote without entering the game: the panel shows "✔ Seu
> voto" by comparing `poll_votes.voter_uuid`. `TaldoJovis` is
> `2b38b6a0-6c5b-3345-8047-89d204865ba4` — the same UUID in both tables
> (`votes` and `poll_votes`), because the server is `online-mode=false`.

## Step 7 — Only later: drop the old tables

When step 6 is confirmed, and preferably on another day:

```sql
-- in minecraft_dev
DROP TABLE IF EXISTS votes CASCADE;
DROP TABLE IF EXISTS candidates CASCADE;
DROP TABLE IF EXISTS elections CASCADE;
```

`schema.sql` no longer does this on boot (changed in this round). And in the
production database the tables stay as they are — they are the election's dead
archive.

> Warning: with the production database having already booted the new code (step
> 5), the production API starts serving the new menu to whoever calls
> `minecraft-api`. Today nobody calls it. If you want production to also show the
> election — in case the game one day points back there — run the same
> `transpose-elections.sql` on `minecraft`, where the old tables already are. It is
> not needed now, and the two copies would diverge: new votes would go to only one
> of the databases.

---

## Undoing

The script deletes nothing. If something goes wrong:

```sql
-- in minecraft_dev
DELETE FROM polls WHERE slug = 'eleicao-do-prefeito';
```

Cascade takes the options and votes. The old tables still have the 29 original
votes, and you just fix it and run the script again (idempotent).

## Recorded debt (do not resolve now)

1. **The players' server points to the dev API.** A dev deploy can restart its
   pod, and a test `DROP TABLE` can wipe the players' menu. Fixing it requires
   moving the live state (522 chest slots, 6 wallets, screen items) to the
   production database and then swapping `api-url` + rotating `MC_API_KEY`
   (`minecraft-secret.sh` regenerates both keys together).
2. **`docs/minecraft-dev.md`** describes the opposite of what the cluster does
   today.
3. **`prof` lost the aliases** (`profissao`, `profissoes`, `jobs`): only `prof`.
   If any player used `/jobs`, they will need the new name.

## What happens when the poll closes (implemented on 17/11)

1. The deadline passes. There is no cron: "closed" is the clock.
2. The plugin (not the API) asks `GET /v1/announcements` every minute and
   **broadcasts in chat** one line per closed poll not yet announced:
   `Enquete encerrada: <título> — Vencedor: <opção> (N votos)`, or `Empate: A e B`,
   or `encerrada sem votos`.
3. After the broadcast the plugin calls `POST /v1/announcements/{slug}`, which
   records `polls.announced_at`. The marker lives in Postgres because the plugin
   restarts on every deploy; memory would replay the result of every poll that has
   already closed.
4. The inbox of whoever **voted** (and of the owner) gets the "Enquete encerrada"
   line, with the name of the winner. Before, only the owner was notified.

Two properties worth keeping:

- **Extending a poll zeroes `announced_at`**: the new end is announced again.
  Without that, reopening an already-announced poll silenced the second result.
- **The inbox no longer goes dark forever**: without `inbox_reads` the window is
  30 days. Before, whoever never clicked "mark as read" (which only exists INSIDE
  the inbox) never saw the bell light up — the bug that left `inbox_reads` empty in
  production with 31 votes and 3 sales happening.

## Inside the poll: who voted and deleting (implemented on 18/11)

Two things that were missing from the poll screen, both API-only — the plugin does
not change and needs no release:

- **Who voted, in the option's tooltip.** With results visible (counting on, or
  poll already closed), the option's lore lists the names in alphabetical order, up
  to 10; beyond that it closes with `e mais N`. An option with no votes says
  "Ninguém votou ainda." With suspense on and the poll open, the whole block
  disappears — showing the names would give away the count one name at a time.
- **Deleting a poll** in slot 49 of the owner's row, between the two deadline
  controls. It does not delete on click: it opens the `poll_delete` prompt and
  requires the word `confirmar` in chat. The options and votes go along via `ON
  DELETE CASCADE`, and a still-pending announcement ceases to exist (the test
  covers both).

Who deletes: the owner, or an admin. The permission is re-read when the prompt is
answered, not inherited from the question — between the two chat lines, the owner
may have changed.

A detail that the deletion test exposed and that was fixed: opening the screen of
an already-deleted poll responded **404**. The renderer already returned an empty
poll on purpose ("an empty screen is better than an error box"), but the
placeholders (`{poll}`, `{deadline}`) queried the database first and brought the
request down. Now an `ErrNotFound` there leaves the placeholders unresolved, and
the empty screen reaches the client as the renderer always wanted.
