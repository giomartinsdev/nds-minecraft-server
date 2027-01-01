> **Note (historical, 2026-11-17):** this document originally recorded a
> production release plan and an election-to-poll data migration from an earlier
> cluster layout. Provider names, hostnames, player identities, UUIDs and old
> migration scripts were removed. The old election system, its migration script
> and its tests have been removed from the project: polls
> (`content.polls`/`content.poll_options`/`content.poll_votes`) are the only voting system today. The
> poll behavior documented at the end of this page still applies.

# Polls release — historical notes and current poll rules

The 2026-11-17 release introduced production polls and also exposed a dangerous
split between a game server, the API it was pointed at, and the database behind
that API. The lasting lesson is operational: **verify which API/database the game
server actually uses before migrating live data**, and take backups of every
candidate database before any change.

## Historical release lessons

- **Read-only checks first.** Confirm the game server's configured API URL and
  shared key, inspect the API logs, and compare row counts across databases before
  writing anything. `pg_dump` of both databases was taken before the migration.
- **Move the smaller data set.** The players' server was pointed at a development
  API/database, while an earlier election's votes lived in the production
  database. Moving the votes/options (small) into the live database was safer than
  moving all live state (wallets, virtual chest slots, screen items, stats) to
  production with the server running.
- **Migrate idempotently.** The historical SQL migration script was idempotent and
  could be re-run; test polls were removed only after the real poll appeared.
- **Publish code after the data is settled.** The API/data changes were tested on
  `dev` before the `dev` → `main` code release. Any historical procedure that used
  direct `kubectl`/SSH/operator-secret steps is superseded by
  [`deployment.md`](../deployment.md) and
  [`minecraft-ops-painel.md`](minecraft-ops-painel.md); never copy old curl/kubectl
  examples from private operator logs into public docs.
- **Do not leave production/development mixed forever.** A server meant for
  players must point at the production API and database; a dev API rollout must
  never roll the live game server or write to the players' database. Verify keys
  and URLs after every environment change.

## Poll model (current)

| table | role |
| --- | --- |
| `content.polls` | title, owner, slug, `ends_at`, `hide_results`, `announced_at` |
| `content.poll_options` | options per poll, one label per poll |
| `content.poll_votes` | one vote per voter per poll, primary key `(poll_slug, voter_uuid)` |

- Players create/vote from the `polls` menu screens; admins manage them through
  `/ndsa`.
- One vote per player per poll. Changing a vote moves it via upsert; options are
  ordered by vote count, or insertion order while results are hidden.
- Deadlines are computed from the clock (`ends_at`); there is no cron needed for
  "closed". Extending a poll zeroes `announced_at` so the new result is announced
  again.
- Results remain hidden while `hide_results` is true; with results visible, an
  option's tooltip lists voter names in alphabetical order (up to 10, then
  `e mais N`). An option with no votes shows "Ninguém votou ainda." Hidden
  suspense omits the names entirely.

## When a poll closes (implemented 2026-11-17)

1. The deadline passes; the API computes the closed state.
2. The plugin (not the API) polls `GET /v1/announcements` every minute and
   broadcasts one chat line per closed-but-unannounced poll:
   `Enquete encerrada: <title> — Vencedor: <option> (N votes)`, or a tie line, or
   "closed without votes".
3. The plugin then calls `POST /v1/announcements/{slug}`, storing
   `content.polls.announced_at` in Postgres so a plugin restart does not replay closed
   results.
4. Voters and the poll owner receive an inbox notice with the winner; without
   `content.inbox_reads`, the inbox window is 30 days.

## Deleting and inspecting a poll (implemented 2026-11-18)

- Deleting a poll is in the owner's row and requires the `poll_delete` prompt:
  typing `confirmar` in chat. Options and votes cascade; a pending announcement
  disappears. Owner or admin may delete; permission is re-read when the prompt is
  answered, not inherited from who opened it.
- Opening a deleted poll's screen renders an empty poll instead of 404; missing
  placeholders resolve without bringing the request down.

## Modern release checklist for poll/data changes

1. Identify the layer: polls are API/Postgres data and renderers, not a plugin
   rebuild.
2. Take/verify a successful backup before touching live data; a backup counts only
   with `is_successful: true` and a start time before the change.
3. Add/update Gherkin scenarios for poll rules, deadline rollover, hidden results,
   voter tooltips, deletion and announcement markers; run `go test ./... -count=1`
   twice with Docker available.
4. On `dev`, verify UI and data flows through the documented dev server.
5. Release through `dev` → `main`; production API rollout can use maintenance mode
   (`/ndsa` → Modules → **NDS online**) if a short menu outage is desired.
6. Verify in game and on the production API; never point the live game server at a
   dev API/database.
