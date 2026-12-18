# AFK and kick for inactivity

How the panel's server handles idle players (12/11/2026).

## Current rule

1. **5 min with no activity** → Essentials marks the player as `[AFK]` and
   announces it in chat (`broadcast-afk-message: true`). Any movement, chat,
   command, or interaction resets the count.
2. **15 min without activity** → the player is **kicked** with the message
   `Você ficou AFK e foi desconectado. Volte quando estiver jogando.`

The AFK notice exists precisely to serve as a warning before the kick: there are
10 min between the message and the disconnect. The first value (6 min) was too
short and caused complaints; the 10 min margin is worth keeping.

## Where it is configured

`/plugins/Essentials/config.yml` (production):

```yaml
auto-afk: 300
auto-afk-timeout: 900
afk-timeout-commands:
  - kick {USERNAME} Você ficou AFK e foi desconectado. Volte quando estiver jogando.
```

- `auto-afk-timeout` **counts from the last activity**, not from the AFK notice.
  It must be greater than `auto-afk` for the notice to appear before the kick.
- With `afk-timeout-commands` filled in, Essentials runs the command (here,
  `kick`) instead of the default English kick. `{USERNAME}` is replaced by the
  player's name; the command runs from the console, only once.
- Apply without restart: `/essentials reload` (which is what took effect on 12/11
  at 16:30).
- `server.properties` still has `player-idle-timeout=0` (vanilla
  idle kick disabled). The path is Essentials.

## Who is exempt

`essentials.afk.kickexempt` — Essentials checks this permission and also
`essentials.kick.exempt` before kicking.

The `default` group does **not** have the permission (it was removed on 12/11).
There is no staff group in LuckPerms; exemption is per user:

| player | why |
|---|---|
| `TaldoJovis` | owner |
| `UkesleyJ` | op |
| `Thiagooxsila` | op |
| `0a91fee1-941f-3769-9c14-add1716a74de` (`MedidorStats`) | op/measurement account |

New staff: `lp user <name> permission set essentials.afk.kickexempt true`.

The `NascerDoSol` plugin (`anti-kick.minutes: 5`) is still active: it gives a
nudge to idle players to reduce kicks for **keepalive timeout** — which is
something else (the client stopped responding) and is unrelated to this rule.

## Changing the time

```yaml
auto-afk: 300          # when it announces [AFK]
auto-afk-timeout: 900  # when it kicks (counted from last activity)
```

- Kick at the same moment as the notice: `auto-afk-timeout: 300`.
- Back to the 12/11 value (6 min): `auto-afk-timeout: 360`.
- Only warn, never kick: `auto-afk-timeout: -1` and `afk-timeout-commands`
  empty.
- Always `auto-afk-timeout` > `auto-afk`, otherwise the player is kicked without
  seeing the notice.

After editing: upload via `files/write` (raw body, `--data-binary`) and verify
with `cmp`, then `/essentials reload`.

## Rollback

- Previous config: `.nds-hotdeploy/Essentials-config.yml.bak-20261211-162903`
- Restore the `default` permission: `lp group default permission set
  essentials.afk.kickexempt true`
- Panel operations documentation: [`minecraft-ops-painel.md`](minecraft-ops-painel.md)
