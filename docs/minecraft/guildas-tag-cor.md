# The guild tag color

The color belongs to the **guild**, not to the player: the owner (or a co-leader)
paints the tag once, and every member who chooses to display that tag on their
profile sees the same color — in the screen chest and in the TAB.

## Who can paint

| who opens the screen | "Tag color" |
|---|---|
| guild owner | paints |
| co-leader | paints |
| regular member | sees the color; the screen explains "Only the owner or a co-leader paints the guild tag" |
| admin tag (individual grant, no guild) | always white; the screen explains "Admin tag is always white" |
| admin (`/ndsa`) | acts as the owner, as in the rest of guild actions |

The screen flow is the one that already existed: `/nds` → **Guilds** → **Tags** →
**Tag color** (screen `tag_colors`, 13 curated colors). The palette opens
marking the guild's current color; the action is still `tags_color`, with items
`tags.color.<name>`.

## Where it lives

- `guilds.color` — **name** from the palette (`red`, `gold`, …), never a
  Minecraft code. **Empty = white**, the default the tag had before the palette.
- The palette (`white`, `gray`, `black`, `red`, `gold`, `yellow`, `green`,
  `dark_green`, `aqua`, `dark_aqua`, `blue`, `light_purple`, `dark_purple`) lives
  in `modules/api/internal/domain/guilds/tags.go`; a name outside it is white.
- `guild.tag_choices.color` is **historical**: it used to be the per-player color
  (commit `e21cacb`). It is no longer written or read during rendering; the boot
  backfill uses it once to give guilds their initial color.

## How the effective color is resolved

Everywhere the tag is drawn — TAB map (`GET /v1/guilds/tags` with
`colors=1`), Tags screen, `{guild_tag}` placeholder, guild card/lists — the
value comes from a single rule:

1. Does the chosen tag match `upper(guild.registry.tag)` (the same comparison as the
   unique index `registry_tag_unique`)? Then use `guild.registry.color`;
2. otherwise (admin tag, no guild), white.

`colors=1` returns `&<code><TAG>` (`&cLOB`); without `colors=1` the tag travels
raw (`LOB`), as an old plugin expects. The PlaceholderAPI expansion translates
`&` to `§` before drawing.

## Migration and backfill

All in `modules/api/internal/postgres/schema.sql`, in the order the DDL runs
(the migration comes **after** `guild.registry`, `guild.members`, and `guild.tag_choices`,
which the backfill reads):

```sql
ALTER TABLE guild.registry ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';
```

and an idempotent `UPDATE` that runs on every boot: for each guild with
`color = ''`, it counts `guild.tag_choices.color` of the **members** whose
chosen tag matches `upper(guild.registry.tag)` and writes the **most used** color. A tie
falls back to the color name (deterministic order — the palette is not
duplicated in SQL). A guild that already has a color is **never** overwritten,
so painting by hand in the database is definitive.

If the backfill finds zero votes (a new guild, or no old color), the guild stays
`''` = white.

## Events

Painting publishes `guild.tag_color_chosen` (`GuildTagColorChosen`: guild, tag,
color, author, timestamp) to the audit journal. The old per-player
`guild.tag_color_chosen` (`TagColorChosen`) was removed: no consumer read it,
and per-player color ceased to exist as a rule.

## Tests

```bash
cd modules/api
go test ./tests/ -run 'TestGuildTags$' -count=1 -v
go test ./tests/ -run 'TestGuilds$'    -count=1
```

`guild_tags.feature` covers: owner paints and all members see it, co-leader
paints, regular member is refused (screen and action), admin tag is white even
when the player's historical row says another color, changing tag shows the new
guild's color, and the backfill (the scenario reapplies the schema, as boot
does).
