-- Schema of the menu service.
--
-- ## Why the menu is DATA and not code
--
-- The Minecraft plugin is a dumb renderer: it asks for the menu, draws the
-- slots and returns the click. All curation — what appears, in which slot, in
-- which colour and what the click does — lives here. A new menu is an INSERT;
-- changing a price is an UPDATE. None of that needs a new jar on the server.
--
-- ## Polls (enquetes): one row per poll, options and votes scoped to it
--
-- Each poll is a row in `content.polls` with its own `content.poll_options` and `content.poll_votes`.
-- The screen of each one is the SAME template (`screens.id = 'poll'`), opened
-- as `poll:<slug>` — the slug comes from the screen id, so a new poll needs no
-- new screen.
--
-- There is no vote counter column: `content.poll_votes` is the truth (PK
-- `(poll_slug, voter_uuid)`), and the per-option total is `count(*)` at read
-- time. A voter changing their mind is an UPSERT; removing the vote is a
-- DELETE that drops the count with no manual fix.

-- ---------------------------------------------------------------------------
-- Domain schemas and in-place relocation from `public`
--
-- The database is split into one schema per domain inside the SAME database:
-- joins and transactions keep working, while every table name says which
-- domain owns it. An existing database still has all 52 tables in `public`;
-- the block below moves each table once (with its indexes, constraints,
-- triggers and owned sequences) and renames the objects that carried the old
-- table prefix. A fresh database skips every step and goes straight to the
-- CREATE TABLE statements.
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS coins;
CREATE SCHEMA IF NOT EXISTS ops;
CREATE SCHEMA IF NOT EXISTS missions;
CREATE SCHEMA IF NOT EXISTS shop;
CREATE SCHEMA IF NOT EXISTS storage;
CREATE SCHEMA IF NOT EXISTS hearts;
CREATE SCHEMA IF NOT EXISTS professions;
CREATE SCHEMA IF NOT EXISTS guild;
CREATE SCHEMA IF NOT EXISTS pets;
CREATE SCHEMA IF NOT EXISTS content;
CREATE SCHEMA IF NOT EXISTS portal;

DO $$
DECLARE
    t RECORD;
    obj RECORD;
BEGIN
    FOR t IN
        SELECT * FROM (VALUES
            ('wallets', 'coins', 'wallets'),
            ('daily_claims', 'coins', 'daily_claims'),
            ('welcome_bonuses', 'coins', 'welcome_bonuses'),
            ('pix_transfers', 'coins', 'pix_transfers'),
            ('module_flags', 'ops', 'module_flags'),
            ('server_settings', 'ops', 'server_settings'),
            ('dev_bootstrap', 'ops', 'dev_bootstrap'),
            ('audit_journal', 'ops', 'audit_journal'),
            ('mission_baselines', 'missions', 'daily_baselines'),
            ('mission_claims', 'missions', 'daily_claims'),
            ('contract_accepts', 'missions', 'contract_accepts'),
            ('mission_week_baselines', 'missions', 'weekly_baselines'),
            ('mission_week_claims', 'missions', 'weekly_claims'),
            ('shop_listings', 'shop', 'listings'),
            ('sales', 'shop', 'sales'),
            ('shop_shelf', 'shop', 'shelf_items'),
            ('shelf_state', 'shop', 'shelf_state'),
            ('shop_orders', 'shop', 'orders'),
            ('shop_order_fulfillments', 'shop', 'order_fulfillments'),
            ('storage_slots', 'storage', 'virtual_slots'),
            ('storage_state', 'storage', 'virtual_state'),
            ('csi_containers', 'storage', 'chests'),
            ('csi_trusted', 'storage', 'chest_trusted'),
            ('csi_password_access', 'storage', 'chest_passwords'),
            ('csi_migrations', 'storage', 'chest_migrations'),
            ('nds_hearts_owners', 'hearts', 'owners'),
            ('nds_hearts_transfers', 'hearts', 'transfers'),
            ('nds_hearts_progress', 'hearts', 'progress'),
            ('nds_hearts_cooldowns', 'hearts', 'cooldowns'),
            ('nds_professions_players', 'professions', 'players'),
            ('nds_professions_settings', 'professions', 'settings'),
            ('nds_professions_blocks', 'professions', 'blocks'),
            ('guilds', 'guild', 'registry'),
            ('guild_members', 'guild', 'members'),
            ('guild_invites', 'guild', 'invites'),
            ('guild_messages', 'guild', 'messages'),
            ('guild_tags', 'guild', 'tags'),
            ('guild_tag_choices', 'guild', 'tag_choices'),
            ('guild_creations', 'guild', 'creations'),
            ('pet_species', 'pets', 'species'),
            ('pet_purchases', 'pets', 'purchases'),
            ('screens', 'content', 'screens'),
            ('screen_items', 'content', 'screen_items'),
            ('polls', 'content', 'polls'),
            ('poll_options', 'content', 'poll_options'),
            ('poll_votes', 'content', 'poll_votes'),
            ('ui_icons', 'content', 'icons'),
            ('player_stats', 'content', 'player_stats'),
            ('inbox_reads', 'content', 'inbox_reads'),
            ('notices', 'content', 'notices'),
            ('changelog', 'content', 'changelog'),
            ('dimension_sessions', 'content', 'dimension_sessions')
        ) AS m(old_table, new_schema, new_table)
    LOOP
        IF to_regclass(format('public.%I', t.old_table)) IS NOT NULL
           AND to_regclass(format('%I.%I', t.new_schema, t.new_table)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA %I', t.old_table, t.new_schema);
            IF t.old_table <> t.new_table THEN
                EXECUTE format('ALTER TABLE %I.%I RENAME TO %I',
                    t.new_schema, t.old_table, t.new_table);
            END IF;
        END IF;
    END LOOP;

    -- Constraints and indexes keep the old prefix when a table is renamed;
    -- rename them once so they match the new table name (a fresh database
    -- already creates them under the new name).
    FOR t IN
        SELECT * FROM (VALUES
            ('wallets', 'coins', 'wallets'),
            ('daily_claims', 'coins', 'daily_claims'),
            ('welcome_bonuses', 'coins', 'welcome_bonuses'),
            ('pix_transfers', 'coins', 'pix_transfers'),
            ('module_flags', 'ops', 'module_flags'),
            ('server_settings', 'ops', 'server_settings'),
            ('dev_bootstrap', 'ops', 'dev_bootstrap'),
            ('audit_journal', 'ops', 'audit_journal'),
            ('mission_baselines', 'missions', 'daily_baselines'),
            ('mission_claims', 'missions', 'daily_claims'),
            ('contract_accepts', 'missions', 'contract_accepts'),
            ('mission_week_baselines', 'missions', 'weekly_baselines'),
            ('mission_week_claims', 'missions', 'weekly_claims'),
            ('shop_listings', 'shop', 'listings'),
            ('sales', 'shop', 'sales'),
            ('shop_shelf', 'shop', 'shelf_items'),
            ('shelf_state', 'shop', 'shelf_state'),
            ('shop_orders', 'shop', 'orders'),
            ('shop_order_fulfillments', 'shop', 'order_fulfillments'),
            ('storage_slots', 'storage', 'virtual_slots'),
            ('storage_state', 'storage', 'virtual_state'),
            ('csi_containers', 'storage', 'chests'),
            ('csi_trusted', 'storage', 'chest_trusted'),
            ('csi_password_access', 'storage', 'chest_passwords'),
            ('csi_migrations', 'storage', 'chest_migrations'),
            ('nds_hearts_owners', 'hearts', 'owners'),
            ('nds_hearts_transfers', 'hearts', 'transfers'),
            ('nds_hearts_progress', 'hearts', 'progress'),
            ('nds_hearts_cooldowns', 'hearts', 'cooldowns'),
            ('nds_professions_players', 'professions', 'players'),
            ('nds_professions_settings', 'professions', 'settings'),
            ('nds_professions_blocks', 'professions', 'blocks'),
            ('guilds', 'guild', 'registry'),
            ('guild_members', 'guild', 'members'),
            ('guild_invites', 'guild', 'invites'),
            ('guild_messages', 'guild', 'messages'),
            ('guild_tags', 'guild', 'tags'),
            ('guild_tag_choices', 'guild', 'tag_choices'),
            ('guild_creations', 'guild', 'creations'),
            ('pet_species', 'pets', 'species'),
            ('pet_purchases', 'pets', 'purchases'),
            ('screens', 'content', 'screens'),
            ('screen_items', 'content', 'screen_items'),
            ('polls', 'content', 'polls'),
            ('poll_options', 'content', 'poll_options'),
            ('poll_votes', 'content', 'poll_votes'),
            ('ui_icons', 'content', 'icons'),
            ('player_stats', 'content', 'player_stats'),
            ('inbox_reads', 'content', 'inbox_reads'),
            ('notices', 'content', 'notices'),
            ('changelog', 'content', 'changelog'),
            ('dimension_sessions', 'content', 'dimension_sessions')
        ) AS m(old_table, new_schema, new_table)
        WHERE old_table <> new_table
    LOOP
        IF to_regclass(format('%I.%I', t.new_schema, t.new_table)) IS NULL THEN
            CONTINUE;
        END IF;

        FOR obj IN
            SELECT conname AS old_name
              FROM pg_constraint
             WHERE conrelid = format('%I.%I', t.new_schema, t.new_table)::regclass
               AND substr(conname, 1, length(t.old_table) + 1) = t.old_table || '_'
        LOOP
            EXECUTE format('ALTER TABLE %I.%I RENAME CONSTRAINT %I TO %I',
                t.new_schema, t.new_table, obj.old_name,
                t.new_table || substr(obj.old_name, length(t.old_table) + 1));
        END LOOP;

        FOR obj IN
            SELECT c.relname AS old_name
              FROM pg_class c
              JOIN pg_index i ON i.indexrelid = c.oid
             WHERE i.indrelid = format('%I.%I', t.new_schema, t.new_table)::regclass
               AND substr(c.relname, 1, length(t.old_table) + 1) = t.old_table || '_'
        LOOP
            EXECUTE format('ALTER INDEX %I.%I RENAME TO %I',
                t.new_schema, obj.old_name,
                t.new_table || substr(obj.old_name, length(t.old_table) + 1));
        END LOOP;

        FOR obj IN
            SELECT s.relname AS old_name
              FROM pg_class s
              JOIN pg_namespace n ON n.oid = s.relnamespace
              JOIN pg_depend d ON d.classid = 'pg_class'::regclass
                              AND d.objid = s.oid
                              AND d.refclassid = 'pg_class'::regclass
                              AND d.deptype IN ('a', 'i')
             WHERE s.relkind = 'S'
               AND n.nspname = t.new_schema
               AND d.refobjid = format('%I.%I', t.new_schema, t.new_table)::regclass
               AND substr(s.relname, 1, length(t.old_table) + 1) = t.old_table || '_'
        LOOP
            EXECUTE format('ALTER SEQUENCE %I.%I RENAME TO %I',
                t.new_schema, obj.old_name,
                t.new_table || substr(obj.old_name, length(t.old_table) + 1));
        END LOOP;
    END LOOP;
END $$;

-- Replaced BEFORE any statement that writes a table: on an existing database the
-- old triggers already point at this function, and every UPDATE below would
-- fail while it still looked for the table in `public`.
CREATE OR REPLACE FUNCTION audit_journal_write() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    b JSONB;
    a JSONB;
    j JSONB;
    k TEXT;
BEGIN
    IF TG_OP <> 'INSERT' THEN b := to_jsonb(OLD); END IF;
    IF TG_OP <> 'DELETE' THEN a := to_jsonb(NEW); END IF;
    -- A no-op UPDATE (the wallet upsert that only re-sets the same name) is
    -- not a change and would bury the real ones.
    IF TG_OP = 'UPDATE' AND b = a THEN
        RETURN NULL;
    END IF;

    j := COALESCE(a, b);
    k := COALESCE(NULLIF(j->>'id', ''), NULLIF(j->>'sale_id', ''),
                  NULLIF(j->>'player_uuid', ''), NULLIF(j->>'module', ''),
                  NULLIF(j->>'key', ''), '');
    -- One row per player per day: the date is part of the identity.
    IF j ? 'claim_date' THEN
        k := k || '@' || (j->>'claim_date');
    END IF;

    INSERT INTO ops.audit_journal
        (source, entity, op, row_key, actor_uuid, actor_name, before, after)
    VALUES (
        'trigger', TG_TABLE_SCHEMA || '.' || TG_TABLE_NAME, TG_OP, k,
        COALESCE(NULLIF(j->>'player_uuid', ''), NULLIF(j->>'buyer_uuid', ''),
                 NULLIF(j->>'seller_uuid', ''), NULLIF(j->>'voter_uuid', ''),
                 NULLIF(j->>'owner_uuid', ''), ''),
        COALESCE(NULLIF(j->>'player_name', ''), NULLIF(j->>'buyer_name', ''),
                 NULLIF(j->>'seller_name', ''), NULLIF(j->>'voter_name', ''),
                 NULLIF(j->>'owner_name', ''), ''),
        b, a);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION journal_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'journal is append-only: % on % refused', TG_OP, TG_TABLE_SCHEMA || '.' || TG_TABLE_NAME;
END $$;

CREATE TABLE IF NOT EXISTS content.screens (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    -- Chest slots: 9, 18, 27, 36, 45 or 54. The CHECK prevents the
    -- half-open inventory the client rejects at runtime.
    size       INT  NOT NULL DEFAULT 27 CHECK (size IN (9, 18, 27, 36, 45, 54)),
    -- 'static'         = only what is in screen_items
    -- 'polls'          = fixed items + one item per poll (list_slots)
    -- 'poll'           = fixed items + one option per vote (`poll:<slug>`)
    -- 'admin_polls'    = the admin's poll panel
    -- 'profile'        = the viewer's head plus placeholder items
    -- 'profile_mobs' / 'profile_blocks' / 'profile_items' = profile detail lists
    -- 'voice' / 'voice_groups' / 'voice_group' = voice screens
    renderer   TEXT NOT NULL DEFAULT 'static',
    config     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One item per slot (composite PK). `key` is the stable identifier the plugin
-- returns on click: the slot moves, the key does not. Without it, reordering the
-- poll option list would make the click land on the neighbour.
CREATE TABLE IF NOT EXISTS content.screen_items (
    screen_id TEXT NOT NULL REFERENCES content.screens(id) ON DELETE CASCADE,
    slot      INT  NOT NULL CHECK (slot BETWEEN 0 AND 53),
    key       TEXT NOT NULL,
    -- Bukkit material name. The plugin does not validate: an invalid material
    -- becomes a BARRIER at render time, so a typo cannot take down a menu.
    material  TEXT NOT NULL DEFAULT 'GRAY_STAINED_GLASS_PANE',
    -- Text with `&` colour codes, converted by the plugin. Storing `&` and not
    -- MiniMessage keeps the database editable by someone who never read the
    -- Adventure docs.
    name      TEXT NOT NULL DEFAULT '',
    lore      JSONB NOT NULL DEFAULT '[]'::jsonb,
    amount    INT  NOT NULL DEFAULT 1 CHECK (amount BETWEEN 1 AND 64),
    glow      BOOLEAN NOT NULL DEFAULT false,
    banner_patterns JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- {"type":"open","screen":"polls"} | {"type":"close"}
    -- {"type":"message","text":"..."} | {"type":"noop"}
    -- {"type":"poll_vote","ref":"<option id>"} | {"type":"poll_create"}
    -- {"type":"poll_add_option"} | {"type":"poll_hide"}
    -- {"type":"poll_extend","ref":"24h"} | {"type":"poll_delete"}
    action    JSONB NOT NULL DEFAULT '{"type":"noop"}'::jsonb,
    PRIMARY KEY (screen_id, slot),
    UNIQUE (screen_id, key)
);

ALTER TABLE content.screen_items
    ADD COLUMN IF NOT EXISTS banner_patterns JSONB NOT NULL DEFAULT '[]'::jsonb;

-- One poll ("enquete"). ANY player can create one and becomes its owner: the
-- owner manages the options and the controls inside the poll. `slug` is the
-- stable identity: it appears in the screen id (`poll:<slug>`) and in derived
-- item keys. `ends_at` NULL means no deadline. After the deadline new votes are
-- refused but the result is still shown.
CREATE TABLE IF NOT EXISTS content.polls (
    slug         TEXT PRIMARY KEY,
    title        TEXT NOT NULL,
    owner_uuid   TEXT NOT NULL,
    owner_name   TEXT NOT NULL,
    ends_at      TIMESTAMPTZ,
    -- Suspense: hides the vote count AND the ordering by votes (the ordering
    -- alone gives the result away).
    hide_results BOOLEAN NOT NULL DEFAULT false,
    -- Position in the list. Lower first; ties break by slug.
    position     INT NOT NULL DEFAULT 100,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- When the server already broadcast this poll's result. NULL on an open poll and
-- on an ended one nobody has announced yet — the queue is derived from the
-- clock, this column is only the "already said it" mark.
--
-- ## Why a column and not the plugin's memory
--
-- The broadcast happens outside the API (only the plugin has an audience), and
-- the plugin restarts. A mark that lives in the plugin's memory would replay the
-- announcement after every deploy; a mark that lives here survives it.
ALTER TABLE content.polls ADD COLUMN IF NOT EXISTS announced_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS content.poll_options (
    id         TEXT PRIMARY KEY,
    poll_slug  TEXT NOT NULL REFERENCES content.polls(slug) ON DELETE CASCADE,
    label      TEXT NOT NULL,
    -- Position inside the poll. Lower first; ties break by id.
    position   INT NOT NULL DEFAULT 100,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- The same option twice in one poll would double-count the same opinion.
    UNIQUE (poll_slug, label)
);

CREATE TABLE IF NOT EXISTS content.poll_votes (
    poll_slug  TEXT NOT NULL REFERENCES content.polls(slug) ON DELETE CASCADE,
    voter_uuid TEXT NOT NULL,
    voter_name TEXT NOT NULL,
    option_id  TEXT NOT NULL REFERENCES content.poll_options(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- One vote per voter PER poll. It is what makes "change my mind" an UPSERT
    -- and "remove my vote" a DELETE, with no counter to correct.
    PRIMARY KEY (poll_slug, voter_uuid)
);

CREATE INDEX IF NOT EXISTS poll_votes_option ON content.poll_votes (option_id);
CREATE INDEX IF NOT EXISTS poll_votes_poll   ON content.poll_votes (poll_slug);
CREATE INDEX IF NOT EXISTS poll_options_poll ON content.poll_options (poll_slug);

-- The wallet. `balance` is BIGINT and never the sum of a ledger on read: a
-- marketplace reads the balance on every render, and summing sales is O(n).
--
-- `CHECK (balance >= 0)` is the last line of defence against a bug that would
-- mint money: a debit that would go below zero fails at COMMIT instead of
-- becoming a negative wallet nobody notices. The repository ALSO guards the
-- UPDATE (`WHERE balance >= amount`), so the common case is a clean refusal
-- instead of a constraint violation.
CREATE TABLE IF NOT EXISTS coins.wallets (
    player_uuid TEXT PRIMARY KEY,
    -- Denormalized display name. In offline mode the name is the visible
    -- identity, and the Forbes must show a name even if the player never logs
    -- in again.
    player_name TEXT NOT NULL,
    balance     BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The daily coin. The primary key IS the business rule: one row per player per
-- day, so a double click races on the UNIQUE and the second one inserts
-- nothing — a counter + "did I already claim today?" would have a window
-- between the check and the credit where two requests both pass.
--
-- `claim_date` is computed in America/Sao_Paulo (the server's day), never from
-- the client's clock.
CREATE TABLE IF NOT EXISTS coins.daily_claims (
    player_uuid TEXT NOT NULL,
    claim_date  DATE NOT NULL,
    amount      BIGINT NOT NULL CHECK (amount > 0),
    claimed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, claim_date)
);

-- The one-time first-join bonus. The primary key IS the business rule: a player
-- receives the 100 NDSCoins once, no matter how many times the join event is
-- replayed or how many replicas answer it.
CREATE TABLE IF NOT EXISTS coins.welcome_bonuses (
    player_uuid TEXT PRIMARY KEY,
    amount      BIGINT NOT NULL CHECK (amount > 0),
    granted_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The day's mission baseline: the player's lifetime statistics at the moment
-- the missions started being measured for them. Progress is `now - baseline`;
-- the same row is reused for the whole day.
CREATE TABLE IF NOT EXISTS missions.daily_baselines (
    player_uuid   TEXT NOT NULL,
    claim_date    DATE NOT NULL,
    play_seconds  BIGINT NOT NULL DEFAULT 0,
    mobs_killed   BIGINT NOT NULL DEFAULT 0,
    blocks_mined  BIGINT NOT NULL DEFAULT 0,
    distance_cm   BIGINT NOT NULL DEFAULT 0,
    players_killed BIGINT NOT NULL DEFAULT 0,
    fish_caught   BIGINT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, claim_date)
);

-- Fishing replaced the PvP missions; a database seeded before it needs the
-- column, and an existing baseline simply starts fishing from zero.
ALTER TABLE missions.daily_baselines
    ADD COLUMN IF NOT EXISTS fish_caught BIGINT NOT NULL DEFAULT 0;

-- One claim per player, day and mission. The primary key is the idempotency
-- key: a retried click inserts nothing and therefore pays nothing twice.
CREATE TABLE IF NOT EXISTS missions.daily_claims (
    player_uuid  TEXT NOT NULL,
    claim_date   DATE NOT NULL,
    mission_id   TEXT NOT NULL,
    mission_name TEXT NOT NULL,
    reward       BIGINT NOT NULL CHECK (reward > 0),
    claimed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, claim_date, mission_id)
);

-- One row per player, day and accepted NPC contract. The primary key makes
-- acceptance and claim idempotent for each contract of the day, so a player
-- can accept and complete up to all three daily contracts. The row stores the
-- accepted contract's numbers, so a rotation change after acceptance cannot
-- rewrite what the player was promised.
CREATE TABLE IF NOT EXISTS missions.contract_accepts (
    player_uuid   TEXT NOT NULL,
    claim_date    DATE NOT NULL,
    contract_id   TEXT NOT NULL,
    contract_name TEXT NOT NULL,
    contract_kind TEXT NOT NULL CHECK (contract_kind IN ('stat', 'delivery')),
    reward        BIGINT NOT NULL CHECK (reward BETWEEN 15 AND 120),
    claimed_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, claim_date, contract_id)
);

-- A database created before the "all three contracts" rule was primaried by
-- (player_uuid, claim_date). Move it to the per-contract key in place,
-- preserving every existing acceptance and claim.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM pg_constraint
         WHERE conrelid = 'missions.contract_accepts'::regclass
           AND contype = 'p'
           AND array_length(conkey, 1) = 2
    ) THEN
        ALTER TABLE missions.contract_accepts DROP CONSTRAINT contract_accepts_pkey;
        ALTER TABLE missions.contract_accepts
            ADD CONSTRAINT contract_accepts_pkey
            PRIMARY KEY (player_uuid, claim_date, contract_id);
    END IF;
END $$;

-- The reward ceiling follows the pool: contracts were doubled on 2026-12-29
-- (now 30..120). The floor stays 15 so every historical acceptance satisfies
-- the constraint without rewriting data.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM pg_constraint
         WHERE conrelid = 'missions.contract_accepts'::regclass
           AND conname = 'contract_accepts_reward_check'
           AND pg_get_constraintdef(oid) NOT LIKE '%120%'
    ) THEN
        ALTER TABLE missions.contract_accepts DROP CONSTRAINT contract_accepts_reward_check;
        ALTER TABLE missions.contract_accepts
            ADD CONSTRAINT contract_accepts_reward_check
            CHECK (reward BETWEEN 15 AND 120);
    END IF;
END $$;

-- The weekly mission board has its own baseline and claims tables: a week and
-- a day can share the same Monday date, so reusing `missions.daily_baselines` would
-- overwrite the daily baseline every Monday and reset weekly progress. The
-- primary keys are the idempotency gates for the automatic payout, exactly like
-- the daily tables.
CREATE TABLE IF NOT EXISTS missions.weekly_baselines (
    player_uuid    TEXT NOT NULL,
    week_start     DATE NOT NULL,
    play_seconds   BIGINT NOT NULL DEFAULT 0,
    mobs_killed    BIGINT NOT NULL DEFAULT 0,
    blocks_mined   BIGINT NOT NULL DEFAULT 0,
    distance_cm    BIGINT NOT NULL DEFAULT 0,
    players_killed BIGINT NOT NULL DEFAULT 0,
    fish_caught    BIGINT NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, week_start)
);

CREATE TABLE IF NOT EXISTS missions.weekly_claims (
    player_uuid  TEXT NOT NULL,
    week_start   DATE NOT NULL,
    mission_id   TEXT NOT NULL,
    mission_name TEXT NOT NULL,
    reward       BIGINT NOT NULL CHECK (reward > 0),
    claimed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, week_start, mission_id)
);

-- Dev-only bootstrap marker. It makes `DEV_SEED_BALANCE` a one-time operation:
-- a restart does not reset what the testers did with the coins, and the marker
-- names the value that was applied.
CREATE TABLE IF NOT EXISTS ops.dev_bootstrap (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One player-to-player transfer ("Pix"). The primary key is the idempotency
-- key: a prompt answer can be retried by the client, and the same id must not
-- debit the sender twice.
--
-- The row and BOTH wallet changes commit in the same transaction, so the record
-- of the movement can never disagree with the balances. The CHECKs are the
-- last line: a zero/negative transfer or a self-transfer is invalid even if a
-- future caller forgets to validate it.
CREATE TABLE IF NOT EXISTS coins.pix_transfers (
    id         TEXT PRIMARY KEY,
    from_uuid  TEXT NOT NULL,
    from_name  TEXT NOT NULL,
    to_uuid    TEXT NOT NULL,
    to_name    TEXT NOT NULL,
    amount     BIGINT NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (from_uuid <> to_uuid)
);

-- The two sides the statement reads. Without them a player with a long sales
-- history would scan the whole table for the handful of Pixes they sent.
CREATE INDEX IF NOT EXISTS pix_transfers_from_idx
    ON coins.pix_transfers (from_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS pix_transfers_to_idx
    ON coins.pix_transfers (to_uuid, created_at DESC);

-- One item for sale: an opaque payload plus the numbers the menu needs.
--
-- ## `item_data` is opaque ON PURPOSE
--
-- The API never parses the item. It stores what the plugin serialized (a
-- base64 ItemStack template, amount 1) and hands it back untouched on delivery.
-- Parsing item NBT here would mean the API and the plugin both have to agree on
-- a serializer, and any disagreement silently gives the buyer a different item
-- (an enchantment, a custom name, durability gone).
--
-- ## `qty` is the truth, not the payload
--
-- The payload is a TEMPLATE of ONE unit; `qty` is how many exist in custody.
-- That is what makes partial purchases safe: selling 4 of 10 decrements `qty`,
-- it does not edit the bytes, so the same payload can be handed out as 4 and
-- later as 6 and the total delivered can never exceed what was deposited.
--
-- ## The row and the money change in the SAME transaction
--
-- The moment `qty` drops is the moment the buyer is debited and the seller
-- credited. There is no window where the item left custody without the money
-- moving, or the other way round.
CREATE TABLE IF NOT EXISTS shop.listings (
    id          TEXT PRIMARY KEY,
    seller_uuid TEXT NOT NULL,
    seller_name TEXT NOT NULL,
    -- Display only: the menu's material and the item's name for the lore.
    material    TEXT NOT NULL DEFAULT 'STONE',
    item_name   TEXT NOT NULL,
    item_data   TEXT NOT NULL,
    qty         INT NOT NULL CHECK (qty > 0 AND qty <= 192),
    unit_price  BIGINT NOT NULL CHECK (unit_price > 0),
    -- Set when the owner took the item back. The row is NOT deleted: the
    -- delivery happens in the plugin (only it knows whether the inventory has
    -- room), and a failed delivery must be able to put the item back. A deleted
    -- row would destroy it with nothing to restore from.
    removed_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- How to read `unit_price`: per unit ('unit') or for the whole lot
-- ('wholesale'). The seller types ONE number in both modes, so the number
-- alone does not say which of the two readings applies — 100 on a listing of 64 units
-- is 100 each (6,400) or 100 for everything. The column is the answer, written at the
-- instant the seller confirms.
--
-- 'unit' as default on purpose: an old row has no mode, and charging per
-- unit is the only reading that does not sell the whole stock for the price of one.
ALTER TABLE shop.listings
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

-- The CHECK goes in a conditional block because `ADD CONSTRAINT` is not idempotent
-- and the schema runs in full on every boot.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'listings_price_mode_valid'
    ) THEN
        ALTER TABLE shop.listings
            ADD CONSTRAINT listings_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS listings_seller ON shop.listings (seller_uuid);

-- The column arrived after the table was already in production: `CREATE TABLE IF
-- NOT EXISTS` does not add a column to an existing table, and a deploy over the current
-- database would fail on the first `INSERT ... removed_at`. Idempotent on purpose,
-- like the rest of the schema.
ALTER TABLE shop.listings ADD COLUMN IF NOT EXISTS removed_at TIMESTAMPTZ;

-- Every purchase, with the payload that was handed to the buyer.
--
-- The table exists for two reasons: the broadcast is rendered from a COMMITTED
-- sale (never from a click that might fail after the message), and an
-- undelivered item has a row to compensate against — the same sale id is the
-- idempotency key of the reversal.
CREATE TABLE IF NOT EXISTS shop.sales (
    id          TEXT PRIMARY KEY,
    listing_id  TEXT NOT NULL,
    seller_uuid TEXT NOT NULL,
    seller_name TEXT NOT NULL,
    buyer_uuid  TEXT NOT NULL,
    buyer_name  TEXT NOT NULL,
    material    TEXT NOT NULL DEFAULT 'STONE',
    item_name   TEXT NOT NULL,
    item_data   TEXT NOT NULL,
    qty         INT NOT NULL CHECK (qty > 0),
    unit_price  BIGINT NOT NULL CHECK (unit_price > 0),
    total       BIGINT NOT NULL CHECK (total > 0),
    -- The 5% burned by the sale. The buyer pays `total`; the seller receives
    -- `total - tax`, and the difference leaves circulation. The column is the
    -- record the statement reads, and a refund uses it to restore the buyer's
    -- full payment.
    tax         BIGINT NOT NULL DEFAULT 0 CHECK (tax >= 0),
    -- Set when the sale was reversed. The column IS the idempotency key: a
    -- reversal that finds it filled does nothing, so a retried refund can never
    -- pay the buyer twice.
    refunded_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS sales_buyer  ON shop.sales (buyer_uuid);
CREATE INDEX IF NOT EXISTS sales_seller ON shop.sales (seller_uuid);

-- The price mode travels with the sale because a refund RETURNS the item to custody
-- in a new listing: without the mode, a lot of 64 units bought for 100 would come back
-- as "100 each" and the seller would sell 6,400 the next time.
ALTER TABLE shop.sales ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';
ALTER TABLE shop.sales ADD COLUMN IF NOT EXISTS tax BIGINT NOT NULL DEFAULT 0;

-- `tax` arrived by ALTER without a CHECK on existing databases; add it once so
-- the migrated catalog matches a fresh one.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
         WHERE conrelid = 'shop.sales'::regclass
           AND conname = 'sales_tax_check'
    ) THEN
        ALTER TABLE shop.sales ADD CONSTRAINT sales_tax_check CHECK (tax >= 0);
    END IF;
END $$;

-- ---------------------------------------------------------------------------
-- HEART listing: possession travels, the item does not exist.
--
-- A heart does not become a voucher or a Nether star: the seller lists the POSSESSION and
-- the buyer becomes the owner at the instant of purchase (the jar applies the transfer). That is why
-- the shop row has no `item_data` — `heart_kind` is what it represents.
--
-- ## The unique index is the business rule
--
-- A heart is unique in the whole world, so at most ONE live listing per
-- `heart_kind`. Without the index, two open tabs would create two listings of the same
-- possession and the second buyer would pay for a heart that no longer exists.
-- `removed_at IS NULL` frees the seller to list again after canceling.
ALTER TABLE shop.listings ADD COLUMN IF NOT EXISTS heart_kind TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS listings_live_heart
    ON shop.listings (heart_kind)
    WHERE heart_kind IS NOT NULL AND removed_at IS NULL;

-- The sale stores the kind: a heart refund does not return an item to custody
-- (there is no item), only the money — and it needs to know it was a heart.
ALTER TABLE shop.sales ADD COLUMN IF NOT EXISTS heart_kind TEXT;

-- The retired subsidy columns (`seller_profession`, `discount`, `bonus`) are
-- dropped in the retired cleanup block at the end of this file. Nothing reads
-- or writes them.

-- ---------------------------------------------------------------------------
-- Selling bench: the DEPOSIT before a listing exists.
--
-- ## Why a table instead of using `shop.listings` directly
--
-- A listing needs a price. The player puts the item on the bench first and
-- decides the price afterwards — and that is where the item needs a place. If the item
-- stayed only in the backpack, it would vanish on the first crash between "I placed it" and
-- "I listed it"; if it went straight into `shop.listings` without a price, the table
-- would need to accept a row the shop cannot sell.
--
-- So the bench is custody without a price: the item left the backpack and is stored,
-- visible only to its owner, waiting for a price. `unit_price IS NULL` is the
-- difference between "it is on the bench" and "it is for sale".
--
-- ## The item is a single one
--
-- `id` is the item's identity (not `slot`), because the bench has no order: the
-- plugin draws in creation order and the click returns the id. A numeric
-- `slot` would make two items fight for the position when one leaves.
CREATE TABLE IF NOT EXISTS shop.shelf_items (
    id          TEXT PRIMARY KEY,
    seller_uuid TEXT NOT NULL,
    seller_name TEXT NOT NULL,
    material    TEXT NOT NULL DEFAULT 'STONE',
    item_name   TEXT NOT NULL,
    -- The same opaque payload as `shop.listings`: base64 of ONE item. The API never
    -- interprets it; it stores and returns it.
    item_data   TEXT NOT NULL,
    qty         INT NOT NULL CHECK (qty > 0 AND qty <= 192),
    -- NULL = on the bench, no price. Set = ready to list.
    unit_price  BIGINT CHECK (unit_price IS NULL OR unit_price > 0),
    -- How to read `unit_price`: 'unit' (per unit) or 'wholesale' (for the lot).
    -- Same reason as `shop.listings.price_mode`: the number typed is a single one and the
    -- reading has to be written alongside it.
    price_mode  TEXT NOT NULL DEFAULT 'unit',
    -- Set when the row left the bench (announced, or withdrawn to the
    -- inventory). The row is NOT deleted: a withdrawal whose delivery fails in
    -- the plugin must be able to come back, and a deleted row has nothing to
    -- restore from. A second announce finds it removed and is refused, which is
    -- what makes "announce twice" impossible without any extra counter.
    removed_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The column arrived after the table: `CREATE TABLE IF NOT EXISTS` does not alter
-- an existing table, and the production bench already exists.
ALTER TABLE shop.shelf_items
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'shelf_items_price_mode_valid'
    ) THEN
        ALTER TABLE shop.shelf_items
            ADD CONSTRAINT shelf_items_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS shelf_items_seller ON shop.shelf_items (seller_uuid, created_at);

-- Shelf position in the native chest. The bench was born without a slot (creation
-- order was the position); the native chest needs a stable position to
-- return the item to the same place after a sync.
--
-- Additive and idempotent: existing databases gain the column, and live rows
-- are numbered in the order they were created. Runs on every boot, so it only touches
-- rows with `slot IS NULL`.
ALTER TABLE shop.shelf_items ADD COLUMN IF NOT EXISTS slot INT;

WITH numbered AS (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY seller_uuid ORDER BY created_at, id) - 1 AS pos
    FROM shop.shelf_items
    WHERE removed_at IS NULL AND slot IS NULL
)
UPDATE shop.shelf_items s
SET slot = n.pos
FROM numbered n
WHERE s.id = n.id
  -- Numbering can collide with a slot already occupied when only part of the rows
  -- is new; in that case the row stays without a slot and a sync repositions it.
  AND NOT EXISTS (
      SELECT 1 FROM shop.shelf_items x
      WHERE x.seller_uuid = s.seller_uuid AND x.removed_at IS NULL AND x.slot = n.pos
  );

CREATE UNIQUE INDEX IF NOT EXISTS shelf_items_live_slot
    ON shop.shelf_items (seller_uuid, slot) WHERE removed_at IS NULL AND slot IS NOT NULL;

-- Version and concurrency lock for the native shelf, in the same design as the
-- chest: a sync submits the version it read; an old version is 409.
CREATE TABLE IF NOT EXISTS shop.shelf_state (
    seller_uuid TEXT PRIMARY KEY,
    version     BIGINT NOT NULL DEFAULT 1,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Virtual chest: 36 slots per player, theirs alone.
--
-- ## Why one row per item and not a blob with the whole chest
--
-- A blob would put the whole chest in a single transaction — and one error in the middle would erase
-- the other 35 slots. With one row per item, each movement is independent: the
-- deposit of one item cannot touch the others.
--
-- ## Why `removed_at` instead of DELETE
--
-- Withdrawal happens here and DELIVERY happens in the plugin, which is the only one that
-- knows whether the backpack has room. If delivery fails, the row must come back —
-- and a deleted row cannot come back. The withdrawal id is the idempotency
-- key for restoration: repeating the call does not hand out the item twice.
--
-- ## Why `UNIQUE (player_uuid, slot) WHERE removed_at IS NULL`
--
-- A slot is a position, not a history: at most one LIVE item per slot.
-- The partial index lets removed rows in the history not compete for the slot
-- with whoever occupies it later.
CREATE TABLE IF NOT EXISTS storage.virtual_slots (
    id          TEXT PRIMARY KEY,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    slot        INT NOT NULL CHECK (slot >= 0 AND slot < 36),
    material    TEXT NOT NULL DEFAULT 'STONE',
    item_name   TEXT NOT NULL,
    item_data   TEXT NOT NULL,
    qty         INT NOT NULL CHECK (qty > 0 AND qty <= 64),
    -- Set when the item left the chest. The row is NOT deleted: the delivery
    -- happens in the plugin, and a failed delivery must be able to put the
    -- item back.
    removed_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS virtual_slots_live_slot
    ON storage.virtual_slots (player_uuid, slot) WHERE removed_at IS NULL;
CREATE INDEX IF NOT EXISTS virtual_slots_owner
    ON storage.virtual_slots (player_uuid, removed_at);

-- Version and concurrency lock per player for the native chest
CREATE TABLE IF NOT EXISTS storage.virtual_state (
    player_uuid TEXT PRIMARY KEY,
    version     BIGINT NOT NULL DEFAULT 1,
    locked_at   TIMESTAMPTZ,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- System icons configurable at runtime.
--
-- ## What a row stores (and what it does NOT store)
--
-- The admin holds an item in hand and clicks a slot in the editor (`admin_icons`).
-- What matters is WHAT THE ITEM IS: material and banner layers. The name and
-- lore do NOT enter — they keep coming from the seed (`Voltar`, `Confirmar`...), in
-- Portuguese and the same for everyone, and the plugin still owns how it draws.
--
-- ## Missing row = default
--
-- DELETE is the reset (empty hand). Without a row, the kernel uses the defaults from `ui.go`.
-- No copy of the default in the table: a copy would lie after an UPDATE
-- in the code — the same rule that keeps the seed additive only.
--
-- ## `icon` is the catalog id, not the item key
--
-- The catalog (`internal/domain/icon`) is small and closed: `back`, `close`,
-- `digit.0`..`digit.9`, `main.profile`... Resolution (key → id) lives in
-- the menu kernel, in one place, for any screen.
CREATE TABLE IF NOT EXISTS content.icons (
    icon            TEXT PRIMARY KEY,
    material        TEXT NOT NULL,
    banner_patterns JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Cache of the profile totals, per player.
--
-- ## Why a CACHE and not the source
--
-- The API cannot reach the world: statistics arrive from Paper in the body of
-- every profile screen request. Keeping a copy here turns "profile opened" into
-- "fresh data" — each player updates their own row by opening the profile, and
-- the server scoreboard reads the rows. A player who never opened the profile
-- simply has no row; the scoreboard says so in the lore instead of pretending
-- the number is live.
CREATE TABLE IF NOT EXISTS content.player_stats (
    player_uuid  TEXT PRIMARY KEY,
    player_name  TEXT NOT NULL,
    play_seconds BIGINT NOT NULL DEFAULT 0,
    mobs_killed  INT NOT NULL DEFAULT 0,
    blocks_mined INT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- The Placar axes grew after the table existed in production: `CREATE
-- TABLE IF NOT EXISTS` does not add a column, and the first `INSERT` with them
-- would fail. Idempotent, like the rest of the schema.
ALTER TABLE content.player_stats ADD COLUMN IF NOT EXISTS items_used     INT NOT NULL DEFAULT 0;
ALTER TABLE content.player_stats ADD COLUMN IF NOT EXISTS deaths         INT NOT NULL DEFAULT 0;
ALTER TABLE content.player_stats ADD COLUMN IF NOT EXISTS distance_cm    BIGINT NOT NULL DEFAULT 0;
ALTER TABLE content.player_stats ADD COLUMN IF NOT EXISTS players_killed INT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS player_stats_play ON content.player_stats (play_seconds DESC);

-- Inbox watermark: the instant the player last saw the news.
--
-- ## Why a watermark and not message rows
--
-- The news ALREADY lives in the truth tables: `shop.sales` records every sale, and
-- an ended poll is derived from the clock. Copying them into a messages table
-- would create two sources of the same truth. The "read" state is one row per
-- player: the news is everything that happened AFTER that instant.
--
-- The first read creates the row with `seen_at = now()`: without it, an old
-- player would wake up with the whole history marked unread.
CREATE TABLE IF NOT EXISTS content.inbox_reads (
    player_uuid TEXT PRIMARY KEY,
    seen_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The admin notices: the only news that is not derived from another table. Without
-- `target_uuid` the notice is for EVERYONE; with it, for one player only. The pair
-- (`target_uuid`, `target_name`) is resolved once, at send time: the feed reads
-- by uuid, so a player who changes their name does not lose the notice.
CREATE TABLE IF NOT EXISTS content.notices (
    id          BIGSERIAL PRIMARY KEY,
    text        TEXT NOT NULL,
    target_uuid TEXT,
    target_name TEXT,
    author_uuid TEXT NOT NULL,
    author_name TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS notices_target ON content.notices (target_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS notices_created ON content.notices (created_at DESC);

-- Retired tables from now-removed features (notification preferences, the old
-- city hall shop/treasury and legacy elections) are dropped at the end of this
-- file. Nothing reads or writes them.

-- Module switches, flipped from the admin panel.
--
-- ## Why a table and not a configmap
--
-- The point of the switch is turning something off with NO deploy. The flag
-- lives in Postgres, the kernel reads it on every render and every click, and
-- the flip applies on the player's next screen. The seed owns NO rows here: it
-- is the admin's state, like the wallets. Missing row = on (fresh database,
-- everything up).
CREATE TABLE IF NOT EXISTS ops.module_flags (
    module     TEXT PRIMARY KEY,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Server configuration the admin changes IN GAME
--
-- `ops.module_flags` resolves a boolean per module; here the value is a number (or
-- text) that a server RULE reads. The first resident is the shop tax
-- rate (`shop.tax_percent`), which was born as a 5% constant in code.
--
-- ## Key/value and not one column per setting
--
-- A new column would require a deploy and an ALTER for every setting; a new
-- row does not. The value is TEXT because the meaning belongs to whoever reads it (the shop
-- validates 0..100) — the table does not pretend to know the type of every future setting.
--
-- ## The seed is NOT the owner of these rows
--
-- Like the switches: a database with no row uses the code default, and the seed runs
-- on every boot without overwriting the setting. A deploy does not undo what the admin
-- changed.
CREATE TABLE IF NOT EXISTS ops.server_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Audit journal: the server's ledger
--
-- ## Why a trigger and not a log written by the application
--
-- `Trim` fixes a deposit with `UPDATE ... SET qty = $2`, overwriting the
-- quantity in place. A log written by the application would have to remember to
-- record the value BEFORE in each of the paths (deposit, withdraw,
-- restore, trim) — and a new path that forgot to log would stay
-- invisible. The trigger sees the whole row before and after, so the "64" that the
-- `UPDATE` discarded still exists here.
--
-- ## What a row stores
--
-- `before` and `after` are the WHOLE row in JSONB, including the opaque item
-- payload. That is what makes it possible to reconstruct the item, not just count it: material, name,
-- `item_data`, quantity and slot.
--
-- ## Why not every table is here
--
-- The seed rewrites `content.screens` and `content.screen_items` on every boot, and
-- `content.player_stats`/`content.inbox_reads` are
-- read watermarks. Auditing them would fill the journal with boots and profiles,
-- hiding what matters. The tables here are the ones for CUSTODY, MONEY and
-- OPERATIONAL STATE.
--
-- ## Immutable
--
-- UPDATE and DELETE are refused by a trigger. If written, it stays. The only path
-- to remove a row is the tests' TRUNCATE, which should not exist in production.
--
-- ## `actor_uuid` is the row's owner in the trigger, and the author in event/app
--
-- The table does not know who was logged in: `ops.module_flags` stores the switch.
-- There, the row actor is empty and the real author comes from the event — inventing an actor
-- on the row would be a guess presented as fact.
--
-- ## One trail, with three origins
--
-- There WERE FOUR audit tables: this one (the trigger), `event_journal` (the
-- event), `storage_audit_log` (SYNC) and `ui_icons_audit` (icon). Four
-- answers to "what happened" is one more than anyone can
-- reconcile: on the day two disagree, nobody knows which one wins.
--
-- The `source` column separates the TYPE of page, not the ledger:
--
--   trigger  the table row changed — full `before`/`after`, written by the database
--   event    the player DID something — event `payload`, written by the bus observer
--   app      a flow that is neither a row nor an event (chest SYNC, icon swap)
--
-- `entity` says what it is about: the table (trigger), the event name (event) or the
-- action (app). `op` is INSERT/UPDATE/DELETE in the trigger and the type in the others
-- (`EVENT`, `APP`), so a filter never needs a second convention.
CREATE TABLE IF NOT EXISTS ops.audit_journal (
    id         BIGSERIAL PRIMARY KEY,
    at         TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    -- Transaction that changed the row. Every journal row of one commit shares
    -- it, which is what lets a query answer "what changed together".
    txid       BIGINT NOT NULL DEFAULT txid_current(),
    -- Which kind of record this is: trigger | event | app. See the header.
    source     TEXT NOT NULL DEFAULT 'trigger'
               CHECK (source IN ('trigger', 'event', 'app')),
    -- What the record is about: the table, the event name, or the app action.
    entity     TEXT NOT NULL,
    op         TEXT NOT NULL DEFAULT 'APP'
               CHECK (op IN ('INSERT', 'UPDATE', 'DELETE', 'EVENT', 'APP')),
    -- Business key of the row: the id, or the owner when the table has none.
    row_key    TEXT NOT NULL DEFAULT '',
    actor_uuid TEXT NOT NULL DEFAULT '',
    actor_name TEXT NOT NULL DEFAULT '',
    -- The event or app payload. Null for trigger rows, where the state IS the
    -- before/after pair.
    payload    JSONB,
    before     JSONB,
    after      JSONB
);

-- The migration below rewrites existing rows, and an existing database already
-- carries the append-only trigger from the previous boot — which would refuse
-- the UPDATE. Drop it here; the end of this file recreates it.
DROP TRIGGER IF EXISTS audit_journal_immutable ON ops.audit_journal;

-- The table existed before `source`/`entity`/`payload`. Add them in place so an
-- existing journal keeps every row it already had.
ALTER TABLE ops.audit_journal ADD COLUMN IF NOT EXISTS source  TEXT NOT NULL DEFAULT 'trigger';
ALTER TABLE ops.audit_journal ADD COLUMN IF NOT EXISTS entity  TEXT NOT NULL DEFAULT '';
ALTER TABLE ops.audit_journal ADD COLUMN IF NOT EXISTS payload JSONB;
-- The old `row_key` was NOT NULL without a default: an event row names no row.
ALTER TABLE ops.audit_journal ALTER COLUMN row_key SET DEFAULT '';
-- Align the defaults with a fresh table: `entity` has no default and `op`
-- defaults to `APP` for non-trigger rows.
ALTER TABLE ops.audit_journal ALTER COLUMN entity DROP DEFAULT;
ALTER TABLE ops.audit_journal ALTER COLUMN op SET DEFAULT 'APP';

-- `op` was CHECK'd to the three trigger verbs. The event/app rows say `EVENT`
-- and `APP`, so the old constraint has to go before anything writes them.
ALTER TABLE ops.audit_journal DROP CONSTRAINT IF EXISTS audit_journal_op_check;
ALTER TABLE ops.audit_journal ADD CONSTRAINT audit_journal_op_check
    CHECK (op IN ('INSERT', 'UPDATE', 'DELETE', 'EVENT', 'APP'));

-- `source` was added in place without its CHECK on an existing database; add
-- it conditionally so fresh and migrated catalogs match.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
         WHERE conrelid = 'ops.audit_journal'::regclass
           AND conname = 'audit_journal_source_check'
    ) THEN
        ALTER TABLE ops.audit_journal ADD CONSTRAINT audit_journal_source_check
            CHECK (source IN ('trigger', 'event', 'app'));
    END IF;
END $$;

-- `table_name` was the trigger-era name for `entity`. Carry it over once, then
-- drop it: it is NOT NULL without a default, so leaving it would block every
-- INSERT the new function makes.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
         WHERE table_schema = 'ops' AND table_name = 'audit_journal'
           AND column_name = 'table_name'
    ) THEN
        EXECUTE 'UPDATE ops.audit_journal SET entity = table_name WHERE entity = ''''';
        EXECUTE 'ALTER TABLE ops.audit_journal DROP COLUMN table_name';
    END IF;
END $$;

-- ---------------------------------------------------------------------------
-- Absorbs the old trails BEFORE dropping them.
--
-- ## Why copy and not just drop
--
-- `storage_audit_log` and `ui_icons_audit` hold history that exists nowhere
-- else (who swapped an icon, when a sync conflicted). "One table" cannot
-- mean "lose what the others had". The copy runs once: on the next
-- boot the source table no longer exists, so the block has nothing to copy.
-- ---------------------------------------------------------------------------
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
                WHERE table_schema = 'public' AND table_name = 'event_journal') THEN
        INSERT INTO ops.audit_journal (at, source, entity, op, actor_uuid, actor_name, payload)
        SELECT occurred_at, 'event', name, 'EVENT', actor_uuid, actor_name, payload
          FROM public.event_journal;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables
                WHERE table_schema = 'public' AND table_name = 'storage_audit_log') THEN
        INSERT INTO ops.audit_journal (at, source, entity, op, row_key, actor_uuid, actor_name, payload)
        SELECT created_at, 'app', action, 'APP', player_uuid, player_uuid, player_name,
               jsonb_build_object('version_from', version_from,
                                  'version_to', version_to,
                                  'detail', delta_summary)
          FROM public.storage_audit_log;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables
                WHERE table_schema = 'public' AND table_name = 'ui_icons_audit') THEN
        INSERT INTO ops.audit_journal (at, source, entity, op, row_key, actor_uuid, actor_name, payload)
        SELECT created_at, 'app', action, 'APP', icon, actor_uuid, actor_name,
               jsonb_build_object('material', material, 'banner_patterns', banner_patterns)
          FROM public.ui_icons_audit;
    END IF;
END $$;

-- The indexes live HERE, after the ALTERs: on an existing database the table
-- already exists, so `CREATE TABLE IF NOT EXISTS` above is a no-op and the
-- columns only appear in the statements below.
CREATE INDEX IF NOT EXISTS audit_journal_actor  ON ops.audit_journal (actor_uuid, at DESC);
CREATE INDEX IF NOT EXISTS audit_journal_entity ON ops.audit_journal (source, entity, at DESC);
CREATE INDEX IF NOT EXISTS audit_journal_at     ON ops.audit_journal (at DESC);

-- The four become one. `IF EXISTS` because the second boot does not find them.
DROP TABLE IF EXISTS public.event_journal;
DROP TABLE IF EXISTS public.storage_audit_log;
DROP TABLE IF EXISTS public.ui_icons_audit;

DROP TRIGGER IF EXISTS audit_journal ON storage.virtual_slots;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON storage.virtual_slots
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON shop.shelf_items;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON shop.shelf_items
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON shop.listings;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON shop.listings
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON shop.sales;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON shop.sales
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON coins.wallets;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON coins.wallets
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON coins.daily_claims;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON coins.daily_claims
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

-- The welcome bonus and the mission rewards are money: they enter the same
-- journal as wallets and sales, with the player as actor.
DROP TRIGGER IF EXISTS audit_journal ON coins.welcome_bonuses;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON coins.welcome_bonuses
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON missions.daily_claims;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON missions.daily_claims
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON missions.contract_accepts;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON missions.contract_accepts
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON missions.weekly_claims;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON missions.weekly_claims
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON content.poll_votes;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON content.poll_votes
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON ops.module_flags;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON ops.module_flags
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

-- The admin adjustment enters the same journal: "who changed the tax?" is
-- exactly the kind of question the trail answers.
DROP TRIGGER IF EXISTS audit_journal ON ops.server_settings;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON ops.server_settings
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal_immutable ON ops.audit_journal;
CREATE TRIGGER audit_journal_immutable BEFORE UPDATE OR DELETE ON ops.audit_journal
    FOR EACH ROW EXECUTE FUNCTION journal_append_only();

-- ---------------------------------------------------------------------------
-- The event lives in the SAME trail
--
-- It used to be public.event_journal, a table of its own. Now it is `ops.audit_journal` with
-- `source = 'event'`: the ledger is one, and the page says what it is.
--
-- ## Why it remains a row and not just a log
--
-- An event that exists only in the pod's stdout dies with the pod. Here it is a
-- row: you can reconstruct an account's timeline, count deposits by
-- a suspicious player, or prove the sale happened before the refund.
--
-- ## No correlation with the trigger row
--
-- The event is published AFTER the commit (a subscriber never sees a change that
-- rolled back), so it does not share the mutation's `txid`. The link is the
-- aggregate id in the payload (`StorageID`, `SaleID`, `ListingID`), which is what the
-- query uses anyway — and now the source is the same `source`.

-- ---------------------------------------------------------------------------
-- NDSHearts: persistence for the PLUGIN, not for the menu
--
-- The plugin still owns the rule: possession, progress and cooldown are decided
-- by the jar, the only side that sees a mob die or a player take a hit.
-- These tables are a DUMB mirror: the plugin sends "kind X now belongs to uuid Y"
-- and the row is written. No screen reads from here — the collection portrait keeps
-- traveling in the request, the same way as before.
--
-- Why they exist: the game server may run outside the cluster
-- (EnxadaHost) and does not resolve the internal Postgres. The public API is the bridge, and the
-- database remains one. The constraints are the same as in the Postgres the
-- plugin used directly: `kind` is the primary key (one owner in the whole world) and
-- (uuid, kind) / (uuid, ability) prevent two rows for the same pair.
CREATE TABLE IF NOT EXISTS hearts.owners (
  kind        text primary key,
  owner       uuid not null,
  acquired_at timestamptz not null default now()
);

-- How many times this heart's CURRENT POSSESSION has already changed owners.
--
-- The counter belongs to the current ownership cycle: what is limited is how
-- many times this owner may donate or sell it (5 trades). It starts at 0 when
-- a heart is acquired; rises by 1 on each donation/sale; the jar refuses the
-- sixth and only lets the owner "give it up" (return to the world). Returning
-- to the pool resets the counter to 0 for whoever conquers it next.
--
-- This column is a compatibility mirror (jar direct JDBC mode and
-- backfill). The DURABLE copy is `hearts.transfers`, right below.
ALTER TABLE hearts.owners ADD COLUMN IF NOT EXISTS transfers INTEGER NOT NULL DEFAULT 0;

-- The DURABLE trade counter of currently owned hearts.
--
-- It lives outside `hearts.owners` so the API can list counters separately
-- and support the jar's direct-JDBC compatibility, but it follows the SAME
-- ownership cycle: the plugin and the API reset it to zero when the heart
-- returns to the pool (give up, death, expired seal, admin take). There is no
-- crafting path anymore, so a fresh acquisition cannot launder a retired heart.
CREATE TABLE IF NOT EXISTS hearts.transfers (
  kind      text primary key,
  transfers integer not null default 0
);

-- Backfill of the counters that already lived on the possession row, followed by
-- a cleanup of pool hearts left behind by the old permanent-counter rule.
INSERT INTO hearts.transfers (kind, transfers)
SELECT kind, transfers FROM hearts.owners
ON CONFLICT (kind) DO UPDATE
  SET transfers = GREATEST(hearts.transfers.transfers, EXCLUDED.transfers);

DELETE FROM hearts.transfers t
WHERE NOT EXISTS (
  SELECT 1 FROM hearts.owners o WHERE o.kind = t.kind
);

CREATE TABLE IF NOT EXISTS hearts.progress (
  uuid     uuid not null,
  kind     text not null,
  progress integer not null default 0,
  primary key (uuid, kind)
);

CREATE TABLE IF NOT EXISTS hearts.cooldowns (
  uuid     uuid not null,
  ability  text not null,
  ready_at bigint not null,
  primary key (uuid, ability)
);

-- ---------------------------------------------------------------------------
-- NDSProfessions persistence
--
-- A dumb mirror of what the NDSProfessions plugin owns: the plugin decides XP,
-- levels and abilities, and these tables are the durable copy behind the public
-- API (the game server may run outside the cluster and cannot reach Postgres).
-- The player row is keyed by UUID; settings keep the live XP overrides and the
-- level cap; blocks keep the state of placed third-ability blocks.
CREATE TABLE IF NOT EXISTS professions.players (
  uuid       uuid primary key,
  name       text not null default '',
  main_prof  text not null default '',
  main_level integer not null default 1,
  main_xp    integer not null default 0,
  updated_at timestamptz not null default now()
);

CREATE INDEX IF NOT EXISTS players_rank
  ON professions.players (main_level DESC, main_xp DESC, lower(name));

CREATE TABLE IF NOT EXISTS professions.settings (
  key        text primary key,
  value      text not null default '',
  updated_at timestamptz not null default now()
);

CREATE TABLE IF NOT EXISTS professions.blocks (
  world      text not null,
  x          integer not null,
  y          integer not null,
  z          integer not null,
  kind       text not null,
  owner      text not null,
  data       text not null default '',
  updated_at timestamptz not null default now(),
  primary key (world, x, y, z)
);

-- ---------------------------------------------------------------------------
-- Guilds (clans)
--
-- A guild is a group with a name and tag. `guild.members` is the only source of
-- membership: nothing prevents the same person from being in two guilds, and one player's list
-- only shows THEIR OWN — multiplicity is private. The only public
-- part is the tag chosen in `guild.tag_choices`.
--
-- Deactivating is a boolean, never a `DELETE`: members, invites and chat remain
-- in the database for the admin panel to audit, and reactivating restores the guild to
-- the lists exactly as it was.
CREATE TABLE IF NOT EXISTS guild.registry (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    tag        TEXT NOT NULL,
    -- The tag COLOR belongs to the GUILD, not the player: the owner (or a
    -- co-leader) paints it, and every member who shows the tag sees the same color. It is a NAME from the
    -- palette ("red"), never a Minecraft code. Empty = default (white).
    color      TEXT NOT NULL DEFAULT '',
    owner_uuid TEXT NOT NULL,
    owner_name TEXT NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The tag is public and unique, but comparison is case-insensitive: "LOB" and "lob" would be
-- the same guild in the eyes of anyone reading chat. The service still requires UPPERCASE;
-- this index is the second barrier against a direct database write.
CREATE UNIQUE INDEX IF NOT EXISTS registry_tag_unique ON guild.registry (upper(tag));

-- Migration for databases created before per-guild color (color used to belong to the player,
-- in `guild.tag_choices.color`, which remains in the database as history).
ALTER TABLE guild.registry ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS guild.members (
    guild_id    TEXT NOT NULL REFERENCES guild.registry(id) ON DELETE CASCADE,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT 'member'
                CHECK (role IN ('owner', 'co_leader', 'member')),
    joined_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, player_uuid)
);

-- Migration for databases created before the co-leader: the old CHECK only accepted
-- 'owner' and 'member', and without replacing the constraint the UPDATE to 'co_leader'
-- would fail on an already seeded database. DROP IF EXISTS + ADD is idempotent.
ALTER TABLE guild.members DROP CONSTRAINT IF EXISTS members_role_check;
ALTER TABLE guild.members ADD CONSTRAINT members_role_check
    CHECK (role IN ('owner', 'co_leader', 'member'));

CREATE INDEX IF NOT EXISTS members_player ON guild.members (player_uuid);

-- The invite stores the NAME typed: the API has no player directory, and the
-- UUID is only known when the invitee clicks — the request itself carries the
-- identity. `invitee` is the lowercase name, the comparison key.
CREATE TABLE IF NOT EXISTS guild.invites (
    guild_id    TEXT NOT NULL REFERENCES guild.registry(id) ON DELETE CASCADE,
    invitee     TEXT NOT NULL,
    player_name TEXT NOT NULL,
    invited_by  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, invitee)
);

CREATE TABLE IF NOT EXISTS guild.messages (
    id          BIGSERIAL PRIMARY KEY,
    guild_id    TEXT NOT NULL REFERENCES guild.registry(id) ON DELETE CASCADE,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    body        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS messages_guild ON guild.messages (guild_id, id DESC);

CREATE TABLE IF NOT EXISTS guild.tags (
    player_uuid TEXT NOT NULL,
    tag         TEXT NOT NULL,
    granted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, tag)
);

CREATE TABLE IF NOT EXISTS guild.tag_choices (
    player_uuid TEXT PRIMARY KEY,
    tag         TEXT NOT NULL DEFAULT '',
    -- The tag COLOR is a palette NAME ("red"), never a Minecraft code:
    -- the database does not speak the game's formatting. Empty = default (white).
    color       TEXT NOT NULL DEFAULT ''
);

-- Migration for databases created before tag colors.
ALTER TABLE guild.tag_choices ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';

-- Backfill of per-guild color: the color the player chose was stored per TAG,
-- so the guild inherits the MOST USED color among members who show its tag.
-- (There is no `active` column in guild.members: leaving the guild deletes the row.)
-- Runs on every boot and is idempotent: it only touches guilds with `color = ''`, and a
-- guild the owner already painted is never overwritten. A tie falls back to the color name (deterministic
-- order; the palette lives in Go, not in SQL). It comes AFTER the two tables
-- it reads: the DDL runs in file order.
WITH guild_tag_votes AS (
    SELECT g.id AS guild_id, lower(c.color) AS color, count(*) AS total
    FROM guild.registry g
    JOIN guild.members m ON m.guild_id = g.id
    JOIN guild.tag_choices c ON c.player_uuid = m.player_uuid
    WHERE upper(c.tag) = upper(g.tag) AND c.color <> ''
    GROUP BY 1, 2
),
guild_tag_winners AS (
    SELECT guild_id, color,
           row_number() OVER (PARTITION BY guild_id ORDER BY total DESC, color) AS place
    FROM guild_tag_votes
)
UPDATE guild.registry SET color = w.color
FROM guild_tag_winners w
WHERE w.guild_id = guild.registry.id AND w.place = 1 AND guild.registry.color = '';

-- The name typed in the first creation prompt waits for the tag in the second. The
-- plugin sends only the prompt id, so this draft is the state between the two
-- chat lines — one row per player, deleted at the end.
CREATE TABLE IF NOT EXISTS guild.creations (
    player_uuid TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

DROP TRIGGER IF EXISTS audit_journal ON guild.registry;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild.registry
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON guild.members;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild.members
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON guild.messages;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild.messages
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON guild.tags;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild.tags
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

-- ---------------------------------------------------------------------------
-- Orders (purchase requests): Shop → Orders.
--
-- `shop.orders` holds a requester's standing buy request and the escrow that
-- backs it. `shop.order_fulfillments` records each provider delivery against
-- the order with its tax and compensation state. Both are additive and
-- idempotent so existing shop data is untouched.
CREATE TABLE IF NOT EXISTS shop.orders (
    id             TEXT PRIMARY KEY,
    requester_uuid TEXT NOT NULL,
    requester_name TEXT NOT NULL,
    material       TEXT NOT NULL,
    item_name      TEXT NOT NULL,
    qty            INT NOT NULL CHECK (qty > 0 AND qty <= 192),
    remaining      INT NOT NULL CHECK (remaining >= 0),
    unit_price     BIGINT NOT NULL CHECK (unit_price > 0),
    -- How to read `unit_price`: 'unit' (per unit) or 'wholesale' (for the lot).
    -- Same reason as `shop_listings.price_mode`.
    price_mode     TEXT NOT NULL DEFAULT 'unit',
    escrow         BIGINT NOT NULL CHECK (escrow >= 0),
    status         TEXT NOT NULL CHECK (status IN ('open', 'done', 'cancelled')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at      TIMESTAMPTZ
);

-- The column arrived after the table: `CREATE TABLE IF NOT EXISTS` does not alter
-- an existing table. Idempotent like the rest of the schema.
ALTER TABLE shop.orders
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'orders_price_mode_valid'
    ) THEN
        ALTER TABLE shop.orders
            ADD CONSTRAINT orders_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS orders_open
    ON shop.orders (status, created_at DESC) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS orders_requester
    ON shop.orders (requester_uuid, created_at DESC);

CREATE TABLE IF NOT EXISTS shop.order_fulfillments (
    id           TEXT PRIMARY KEY,
    order_id     TEXT NOT NULL REFERENCES shop.orders(id),
    provider_uuid TEXT NOT NULL,
    provider_name TEXT NOT NULL,
    material     TEXT NOT NULL,
    item_name    TEXT NOT NULL,
    item_data    TEXT NOT NULL DEFAULT '',
    qty          INT NOT NULL CHECK (qty >= 0 AND qty <= 192),
    unit_price   BIGINT NOT NULL CHECK (unit_price > 0),
    price_mode   TEXT NOT NULL DEFAULT 'unit',
    total        BIGINT NOT NULL CHECK (total >= 0),
    tax          BIGINT NOT NULL CHECK (tax >= 0),
    trimmed_at   TIMESTAMPTZ,
    claimed_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE shop.order_fulfillments
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'order_fulfillments_price_mode_valid'
    ) THEN
        ALTER TABLE shop.order_fulfillments
            ADD CONSTRAINT order_fulfillments_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

-- Claims replaced virtual-chest delivery. Existing fulfillments were already
-- delivered into the chest, so they are backfilled as claimed once, when the
-- column is first added. New fulfillments start NULL and appear as pending
-- claims until the requester redeems them.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'shop' AND table_name = 'order_fulfillments'
          AND column_name = 'claimed_at'
    ) THEN
        ALTER TABLE shop.order_fulfillments ADD COLUMN claimed_at TIMESTAMPTZ;
        UPDATE shop.order_fulfillments SET claimed_at = created_at;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS order_fulfillments_order
    ON shop.order_fulfillments (order_id, created_at DESC);

-- Custody rows delivered by an order fulfillment carry the fulfillment id so a
-- trim can reverse exactly the units this order added to the requester's
-- virtual chest.
ALTER TABLE storage.virtual_slots
    ADD COLUMN IF NOT EXISTS source_fulfillment_id TEXT;
CREATE INDEX IF NOT EXISTS virtual_slots_source_fulfillment
    ON storage.virtual_slots (source_fulfillment_id) WHERE source_fulfillment_id IS NOT NULL;

-- ---------------------------------------------------------------------------
-- Pets: shop catalog and purchases. POSSESSION lives in FreeMinecraftModels (with
-- the player); here only each species' price/availability and the purchase
-- record stay, so money and delivery never fall out of sync.
CREATE TABLE IF NOT EXISTS pets.species (
    id                 TEXT PRIMARY KEY,
    display_name       TEXT NOT NULL DEFAULT '',
    description        TEXT NOT NULL DEFAULT '',
    ability_description TEXT NOT NULL DEFAULT '',
    price              BIGINT NOT NULL DEFAULT 0 CHECK (price >= 0),
    enabled            BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order         INT NOT NULL DEFAULT 0,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE pets.species
    ADD COLUMN IF NOT EXISTS ability_description TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS pets.purchases (
    id          TEXT PRIMARY KEY,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    species     TEXT NOT NULL,
    price       BIGINT NOT NULL CHECK (price >= 0),
    status      TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'delivered', 'refunded')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS purchases_player
    ON pets.purchases (player_uuid, created_at DESC);

-- ---------------------------------------------------------------------------
-- Notices board (changelog): entries published by the admin in /ndsa. The
-- board in the world displays only the most recent one.
CREATE TABLE IF NOT EXISTS content.changelog (
    id          BIGSERIAL PRIMARY KEY,
    title       TEXT NOT NULL,
    body        TEXT NOT NULL,
    author_uuid TEXT NOT NULL DEFAULT '',
    author_name TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS changelog_created
    ON content.changelog (created_at DESC, id DESC);

/* ------------------------------------------- NDSChestsImprovements (chestsim)
 *
 * Locks, trusted players, hopper faces and the ChestLockLite migration. Everything here is state the Java plugin only
 * reads/writes through the API; the game thread never owns a rule.
 */
CREATE TABLE IF NOT EXISTS storage.chests (
    id            TEXT PRIMARY KEY,
    world         TEXT NOT NULL,
    x             INT  NOT NULL,
    y             INT  NOT NULL,
    z             INT  NOT NULL,
    block_type    TEXT NOT NULL DEFAULT 'CHEST',
    owner_uuid    TEXT NOT NULL,
    owner_name    TEXT NOT NULL,
    password_hash TEXT NOT NULL DEFAULT '',
    hopper_faces  JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (world, x, y, z)
);

CREATE TABLE IF NOT EXISTS storage.chest_trusted (
    container_id TEXT NOT NULL REFERENCES storage.chests(id) ON DELETE CASCADE,
    player_uuid  TEXT NOT NULL,
    player_name  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (container_id, player_uuid)
);

CREATE TABLE IF NOT EXISTS storage.chest_passwords (
    container_id TEXT NOT NULL REFERENCES storage.chests(id) ON DELETE CASCADE,
    player_uuid  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (container_id, player_uuid)
);

CREATE TABLE IF NOT EXISTS storage.chest_migrations (
    id         TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    result     JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- ---------------------------------------------------------------------------
-- NDSDimensions: temporary passes for the Nether and The End.
--
-- Price, duration, GUI, messages and spawn points live in `ops.server_settings`
-- with the `ndsdimensions.` prefix; the API resolves defaults in code. Sessions
-- and the debit stay in Postgres: the purchase is ONE transaction (wallet + session),
-- and the partial index guarantees at most one active session per player.
CREATE TABLE IF NOT EXISTS content.dimension_sessions (
    id                 UUID PRIMARY KEY,
    player_uuid        TEXT NOT NULL,
    player_name        TEXT NOT NULL,
    dimension          TEXT NOT NULL CHECK (dimension IN ('nether', 'end')),
    price              BIGINT NOT NULL CHECK (price >= 0),
    duration_seconds   INT NOT NULL CHECK (duration_seconds > 0),
    purchased_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at         TIMESTAMPTZ NOT NULL,
    status             TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'ended')),
    ended_at           TIMESTAMPTZ,
    end_reason         TEXT NOT NULL DEFAULT '',
    return_on_join     BOOLEAN NOT NULL DEFAULT FALSE,
    return_consumed_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS dimension_sessions_one_active
    ON content.dimension_sessions (player_uuid) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS dimension_sessions_player
    ON content.dimension_sessions (player_uuid, purchased_at DESC);

-- ---------------------------------------------------------------------------
-- Web portal: sessions, one-time link codes and roles.
--
-- The portal is a browser frontend talking to the same API. It does not know
-- the plugin key; a player proves identity with a short code typed in-game,
-- which the plugin issues through the authenticated `/v1/portal/link-codes`
-- route. Codes and session tokens are stored only as SHA-256 hashes, so a
-- leaked database row cannot be replayed as a cookie or a login code.
CREATE TABLE IF NOT EXISTS portal.sessions (
    token_hash   TEXT PRIMARY KEY,
    player_uuid  TEXT NOT NULL,
    player_name  TEXT NOT NULL,
    is_admin     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS portal_sessions_player
    ON portal.sessions (player_uuid);
CREATE INDEX IF NOT EXISTS portal_sessions_expires
    ON portal.sessions (expires_at);

CREATE TABLE IF NOT EXISTS portal.link_codes (
    code_hash   TEXT PRIMARY KEY,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    is_admin    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS portal_link_codes_player_unused
    ON portal.link_codes (player_uuid) WHERE used_at IS NULL;

CREATE TABLE IF NOT EXISTS portal.roles (
    uuid       UUID PRIMARY KEY,
    name       TEXT NOT NULL DEFAULT '',
    is_admin   BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Retired tables and columns cleanup
--
-- Tables from features that left the server: notification preferences, the old
-- city hall shop/treasury, the old separate audit trails, the legacy elections
-- and the early NDSHearts prototype tables. Existing databases may also still
-- carry the retired subsidy columns and the old shared-chest columns; nothing
-- reads or writes them. The audit trails were copied into `ops.audit_journal`
-- before being dropped in the audit section above; this block drops every
-- retired object for both fresh and existing databases, after a backup on
-- production.
-- ---------------------------------------------------------------------------
ALTER TABLE shop.listings DROP COLUMN IF EXISTS seller_profession;
ALTER TABLE shop.sales DROP COLUMN IF EXISTS seller_profession;
ALTER TABLE shop.sales DROP COLUMN IF EXISTS bonus;
ALTER TABLE shop.sales DROP COLUMN IF EXISTS discount;
ALTER TABLE storage.chests DROP COLUMN IF EXISTS is_double;
ALTER TABLE storage.chests DROP COLUMN IF EXISTS tier;

DROP TABLE IF EXISTS public.notification_prefs;
DROP TABLE IF EXISTS public.special_purchases;
DROP TABLE IF EXISTS public.special_shop_overrides;
DROP TABLE IF EXISTS public.special_shop_balance;
DROP TABLE IF EXISTS public.special_shop_items;
DROP TABLE IF EXISTS public.treasury_payouts;
DROP TABLE IF EXISTS public.treasury;
DROP TABLE IF EXISTS public.event_journal;
DROP TABLE IF EXISTS public.storage_audit_log;
DROP TABLE IF EXISTS public.ui_icons_audit;
DROP TABLE IF EXISTS public.votes;
DROP TABLE IF EXISTS public.candidates;
DROP TABLE IF EXISTS public.elections;
DROP TABLE IF EXISTS public.nds_hearts_players;
DROP TABLE IF EXISTS public.nds_hearts_boss_claims;
