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
-- Each poll is a row in `polls` with its own `poll_options` and `poll_votes`.
-- The screen of each one is the SAME template (`screens.id = 'poll'`), opened
-- as `poll:<slug>` — the slug comes from the screen id, so a new poll needs no
-- new screen.
--
-- There is no vote counter column: `poll_votes` is the truth (PK
-- `(poll_slug, voter_uuid)`), and the per-option total is `count(*)` at read
-- time. A voter changing their mind is an UPSERT; removing the vote is a
-- DELETE that drops the count with no manual fix.

CREATE TABLE IF NOT EXISTS screens (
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
CREATE TABLE IF NOT EXISTS screen_items (
    screen_id TEXT NOT NULL REFERENCES screens(id) ON DELETE CASCADE,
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

ALTER TABLE screen_items
    ADD COLUMN IF NOT EXISTS banner_patterns JSONB NOT NULL DEFAULT '[]'::jsonb;

-- One poll ("enquete"). ANY player can create one and becomes its owner: the
-- owner manages the options and the controls inside the poll. `slug` is the
-- stable identity: it appears in the screen id (`poll:<slug>`) and in derived
-- item keys. `ends_at` NULL means no deadline. After the deadline new votes are
-- refused but the result is still shown.
CREATE TABLE IF NOT EXISTS polls (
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
ALTER TABLE polls ADD COLUMN IF NOT EXISTS announced_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS poll_options (
    id         TEXT PRIMARY KEY,
    poll_slug  TEXT NOT NULL REFERENCES polls(slug) ON DELETE CASCADE,
    label      TEXT NOT NULL,
    -- Position inside the poll. Lower first; ties break by id.
    position   INT NOT NULL DEFAULT 100,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- The same option twice in one poll would double-count the same opinion.
    UNIQUE (poll_slug, label)
);

CREATE TABLE IF NOT EXISTS poll_votes (
    poll_slug  TEXT NOT NULL REFERENCES polls(slug) ON DELETE CASCADE,
    voter_uuid TEXT NOT NULL,
    voter_name TEXT NOT NULL,
    option_id  TEXT NOT NULL REFERENCES poll_options(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- One vote per voter PER poll. It is what makes "change my mind" an UPSERT
    -- and "remove my vote" a DELETE, with no counter to correct.
    PRIMARY KEY (poll_slug, voter_uuid)
);

CREATE INDEX IF NOT EXISTS poll_votes_option ON poll_votes (option_id);
CREATE INDEX IF NOT EXISTS poll_votes_poll   ON poll_votes (poll_slug);
CREATE INDEX IF NOT EXISTS poll_options_poll ON poll_options (poll_slug);

-- Legacy election tables (`elections`/`candidates`/`votes`) are NOT created or
-- read here any more: polls replaced them. They are only dropped by the guarded
-- block further down when they still exist AND their votes are all represented
-- in `poll_votes`; a boot is not the place to decide player data is disposable.

-- The wallet. `balance` is BIGINT and never the sum of a ledger on read: a
-- marketplace reads the balance on every render, and summing sales is O(n).
--
-- `CHECK (balance >= 0)` is the last line of defence against a bug that would
-- mint money: a debit that would go below zero fails at COMMIT instead of
-- becoming a negative wallet nobody notices. The repository ALSO guards the
-- UPDATE (`WHERE balance >= amount`), so the common case is a clean refusal
-- instead of a constraint violation.
CREATE TABLE IF NOT EXISTS wallets (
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
CREATE TABLE IF NOT EXISTS daily_claims (
    player_uuid TEXT NOT NULL,
    claim_date  DATE NOT NULL,
    amount      BIGINT NOT NULL CHECK (amount > 0),
    claimed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, claim_date)
);

-- The one-time first-join bonus. The primary key IS the business rule: a player
-- receives the 100 NDSCoins once, no matter how many times the join event is
-- replayed or how many replicas answer it.
CREATE TABLE IF NOT EXISTS welcome_bonuses (
    player_uuid TEXT PRIMARY KEY,
    amount      BIGINT NOT NULL CHECK (amount > 0),
    granted_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The day's mission baseline: the player's lifetime statistics at the moment
-- the missions started being measured for them. Progress is `now - baseline`;
-- the same row is reused for the whole day.
CREATE TABLE IF NOT EXISTS mission_baselines (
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
ALTER TABLE mission_baselines
    ADD COLUMN IF NOT EXISTS fish_caught BIGINT NOT NULL DEFAULT 0;

-- One claim per player, day and mission. The primary key is the idempotency
-- key: a retried click inserts nothing and therefore pays nothing twice.
CREATE TABLE IF NOT EXISTS mission_claims (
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
CREATE TABLE IF NOT EXISTS contract_accepts (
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
         WHERE conrelid = 'contract_accepts'::regclass
           AND contype = 'p'
           AND array_length(conkey, 1) = 2
    ) THEN
        ALTER TABLE contract_accepts DROP CONSTRAINT contract_accepts_pkey;
        ALTER TABLE contract_accepts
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
         WHERE conrelid = 'contract_accepts'::regclass
           AND conname = 'contract_accepts_reward_check'
           AND pg_get_constraintdef(oid) NOT LIKE '%120%'
    ) THEN
        ALTER TABLE contract_accepts DROP CONSTRAINT contract_accepts_reward_check;
        ALTER TABLE contract_accepts
            ADD CONSTRAINT contract_accepts_reward_check
            CHECK (reward BETWEEN 15 AND 120);
    END IF;
END $$;

-- The weekly mission board has its own baseline and claims tables: a week and
-- a day can share the same Monday date, so reusing `mission_baselines` would
-- overwrite the daily baseline every Monday and reset weekly progress. The
-- primary keys are the idempotency gates for the automatic payout, exactly like
-- the daily tables.
CREATE TABLE IF NOT EXISTS mission_week_baselines (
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

CREATE TABLE IF NOT EXISTS mission_week_claims (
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
CREATE TABLE IF NOT EXISTS dev_bootstrap (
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
CREATE TABLE IF NOT EXISTS pix_transfers (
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
    ON pix_transfers (from_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS pix_transfers_to_idx
    ON pix_transfers (to_uuid, created_at DESC);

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
CREATE TABLE IF NOT EXISTS shop_listings (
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

-- Como ler `unit_price`: por unidade ('unit') ou pelo lote inteiro
-- ('wholesale'). O vendedor digita UM número nos dois modos, então o número
-- sozinho não diz qual das duas leituras vale — 100 num anúncio de 64 unidades
-- é 100 cada (6.400) ou 100 por tudo. A coluna é a resposta, escrita no
-- instante em que ele confirma.
--
-- 'unit' como default de propósito: uma linha antiga não tem modo, e cobrar por
-- unidade é a única leitura que não vende o estoque inteiro pelo preço de uma.
ALTER TABLE shop_listings
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

-- O CHECK entra num bloco condicional porque `ADD CONSTRAINT` não é idempotente
-- e o schema roda inteiro a cada boot.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'shop_listings_price_mode_valid'
    ) THEN
        ALTER TABLE shop_listings
            ADD CONSTRAINT shop_listings_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS shop_listings_seller ON shop_listings (seller_uuid);

-- A coluna entrou depois que a tabela já estava em produção: `CREATE TABLE IF
-- NOT EXISTS` não adiciona coluna em tabela existente, e um deploy sobre o banco
-- atual falharia no primeiro `INSERT ... removed_at`. Idempotente de propósito,
-- como todo o resto do schema.
ALTER TABLE shop_listings ADD COLUMN IF NOT EXISTS removed_at TIMESTAMPTZ;

-- Every purchase, with the payload that was handed to the buyer.
--
-- The table exists for two reasons: the broadcast is rendered from a COMMITTED
-- sale (never from a click that might fail after the message), and an
-- undelivered item has a row to compensate against — the same sale id is the
-- idempotency key of the reversal.
CREATE TABLE IF NOT EXISTS sales (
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

CREATE INDEX IF NOT EXISTS sales_buyer  ON sales (buyer_uuid);
CREATE INDEX IF NOT EXISTS sales_seller ON sales (seller_uuid);

-- O modo de preço viaja com a venda porque o estorno DEVOLVE o item à custódia
-- num anúncio novo: sem o modo, um lote de 64 unidades comprado por 100 voltaria
-- como "100 cada" e o vendedor venderia 6.400 na próxima.
ALTER TABLE sales ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';
ALTER TABLE sales ADD COLUMN IF NOT EXISTS tax BIGINT NOT NULL DEFAULT 0;

-- ---------------------------------------------------------------------------
-- Anúncio de CORAÇÃO: a posse viaja, o item não existe.
--
-- Um coração não vira vale nem estrela do Nether: o vendedor anuncia a POSSE e
-- o comprador vira dono no instante da compra (o jar aplica a troca). Por isso
-- a linha da loja não tem `item_data` — `heart_kind` é o que ela representa.
--
-- ## O índice único é a regra de negócio
--
-- Um coração é único no mundo inteiro, então no máximo UM anúncio vivo por
-- `heart_kind`. Sem o índice, duas abas abertas criariam dois anúncios da mesma
-- posse e o segundo comprador pagaria por um coração que não existe mais.
-- `removed_at IS NULL` libera o vendedor de anunciar de novo depois de cancelar.
ALTER TABLE shop_listings ADD COLUMN IF NOT EXISTS heart_kind TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS shop_listings_live_heart
    ON shop_listings (heart_kind)
    WHERE heart_kind IS NOT NULL AND removed_at IS NULL;

-- A venda guarda o kind: o estorno de um coração não devolve item à custódia
-- (não há item), apenas o dinheiro — e precisa saber que era um coração.
ALTER TABLE sales ADD COLUMN IF NOT EXISTS heart_kind TEXT;

-- As colunas do subsídio (`seller_profession`, `discount`, `bonus`) deixaram de
-- ser CRIADAS aqui: o preço agora é exatamente o que o comprador paga e o que o
-- vendedor recebe. Um banco antigo ainda as tem, com o default, e nada as lê —
-- `DROP COLUMN` num boot seria uma migração destrutiva para tirar três colunas
-- que não atrapalham.

-- ---------------------------------------------------------------------------
-- Balcão de venda: o DEPÓSITO antes de existir um anúncio.
--
-- ## Por que uma tabela e não o `shop_listings` direto
--
-- O anúncio precisa de preço. O jogador coloca o item no balcão primeiro e
-- decide o preço depois — e é aí que o item precisa de um lugar. Se o item
-- ficasse só na mochila, ele sumiria no primeiro crash entre "coloquei" e
-- "anunciei"; se ele entrasse direto em `shop_listings` sem preço, a tabela
-- precisaria aceitar uma linha que a loja não pode vender.
--
-- Então o balcão é custódia sem preço: o item saiu da mochila e está guardado,
-- visível só para o dono, à espera de um preço. `unit_price IS NULL` é a
-- diferença entre "está no balcão" e "está à venda".
--
-- ## O item é um só
--
-- `id` é a identidade do item (não `slot`), porque o balcão não tem ordem: o
-- plugin desenha em ordem de criação e o clique devolve o id. Um `slot`
-- numérico faria dois itens disputarem a posição quando um saísse.
CREATE TABLE IF NOT EXISTS shop_shelf (
    id          TEXT PRIMARY KEY,
    seller_uuid TEXT NOT NULL,
    seller_name TEXT NOT NULL,
    material    TEXT NOT NULL DEFAULT 'STONE',
    item_name   TEXT NOT NULL,
    -- O mesmo payload opaco de `shop_listings`: base64 de UM item. A API nunca
    -- interpreta; ela guarda e devolve.
    item_data   TEXT NOT NULL,
    qty         INT NOT NULL CHECK (qty > 0 AND qty <= 192),
    -- NULL = no balcão, sem preço. Preenchido = pronto para anunciar.
    unit_price  BIGINT CHECK (unit_price IS NULL OR unit_price > 0),
    -- Como ler `unit_price`: 'unit' (por unidade) ou 'wholesale' (pelo lote).
    -- Mesma razão de `shop_listings.price_mode`: o número digitado é um só e a
    -- leitura tem de estar escrita junto.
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

-- A coluna entrou depois da tabela: `CREATE TABLE IF NOT EXISTS` não altera
-- tabela existente, e o balcão de produção já existe.
ALTER TABLE shop_shelf
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'shop_shelf_price_mode_valid'
    ) THEN
        ALTER TABLE shop_shelf
            ADD CONSTRAINT shop_shelf_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS shop_shelf_seller ON shop_shelf (seller_uuid, created_at);

-- Posição da prateleira no baú nativo. O balcão nasceu sem slot (a ordem de
-- criação era a posição); o baú nativo precisa de uma posição estável para
-- devolver o item ao mesmo lugar depois de um sync.
--
-- Aditivo e idempotente: bancos já existentes ganham a coluna, e as linhas vivas
-- são numeradas na ordem em que foram criadas. Roda a cada boot, então só toca
-- linhas com `slot IS NULL`.
ALTER TABLE shop_shelf ADD COLUMN IF NOT EXISTS slot INT;

WITH numbered AS (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY seller_uuid ORDER BY created_at, id) - 1 AS pos
    FROM shop_shelf
    WHERE removed_at IS NULL AND slot IS NULL
)
UPDATE shop_shelf s
SET slot = n.pos
FROM numbered n
WHERE s.id = n.id
  -- A numeração pode colidir com um slot já ocupado quando só parte das linhas
  -- é nova; nesse caso a linha fica sem slot e um sync a reposiciona.
  AND NOT EXISTS (
      SELECT 1 FROM shop_shelf x
      WHERE x.seller_uuid = s.seller_uuid AND x.removed_at IS NULL AND x.slot = n.pos
  );

CREATE UNIQUE INDEX IF NOT EXISTS shop_shelf_live_slot
    ON shop_shelf (seller_uuid, slot) WHERE removed_at IS NULL AND slot IS NOT NULL;

-- Versão e bloqueio de concorrência da prateleira nativa, no mesmo desenho do
-- baú: um sync apresenta a versão que leu; uma versão velha é 409.
CREATE TABLE IF NOT EXISTS shelf_state (
    seller_uuid TEXT PRIMARY KEY,
    version     BIGINT NOT NULL DEFAULT 1,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Baú virtual: 36 slots por jogador, só dele.
--
-- ## Por que uma linha por item e não um blob com o baú inteiro
--
-- Um blob faria o baú inteiro numa transação só — e um erro no meio apagaria
-- os outros 35 slots. Com uma linha por item, cada movimento é independente: o
-- depósito de um item não pode encostar nos outros.
--
-- ## Por que `removed_at` em vez de DELETE
--
-- A retirada acontece aqui e a ENTREGA acontece no plugin, que é o único que
-- sabe se a mochila tem espaço. Se a entrega falhar, a linha precisa voltar —
-- e uma linha apagada não tem como voltar. O id da retirada é a chave de
-- idempotência da restauração: repetir a chamada não devolve o item duas vezes.
--
-- ## Por que `UNIQUE (player_uuid, slot) WHERE removed_at IS NULL`
--
-- Um slot é uma posição, não um histórico: no máximo um item VIVO por slot.
-- O índice parcial deixa as linhas removidas no histórico sem disputar o slot
-- com quem o ocupar depois.
CREATE TABLE IF NOT EXISTS storage_slots (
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

CREATE UNIQUE INDEX IF NOT EXISTS storage_slots_live_slot
    ON storage_slots (player_uuid, slot) WHERE removed_at IS NULL;
CREATE INDEX IF NOT EXISTS storage_slots_owner
    ON storage_slots (player_uuid, removed_at);

-- Versão e bloqueio de concorrência por jogador para o baú nativo
CREATE TABLE IF NOT EXISTS storage_state (
    player_uuid TEXT PRIMARY KEY,
    version     BIGINT NOT NULL DEFAULT 1,
    locked_at   TIMESTAMPTZ,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Ícones do sistema configuráveis em runtime.
--
-- ## O que uma linha guarda (e o que ela NÃO guarda)
--
-- O admin segura um item na mão e clica num slot do editor (`admin_icons`).
-- O que vale é O QUE O ITEM É: material e camadas de estandarte. O nome e a
-- lore NÃO entram — continuam vindo do seed (`Voltar`, `Confirmar`...), em
-- português e iguais para todo mundo, e o plugin continua dono de como desenha.
--
-- ## Linha ausente = padrão
--
-- DELETE é o reset (mão vazia). Sem linha, o kernel usa os padrões de `ui.go`.
-- Nenhuma cópia do default na tabela: uma cópia mentiria depois de um UPDATE
-- no código — a mesma regra que mantém o seed apenas aditivo.
--
-- ## `icon` é o id do catálogo, não a chave do item
--
-- O catálogo (`internal/domain/icon`) é pequeno e fechado: `back`, `close`,
-- `digit.0`..`digit.9`, `main.profile`... A resolução (chave → id) vive no
-- kernel do menu, em um só lugar, para qualquer tela.
CREATE TABLE IF NOT EXISTS ui_icons (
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
CREATE TABLE IF NOT EXISTS player_stats (
    player_uuid  TEXT PRIMARY KEY,
    player_name  TEXT NOT NULL,
    play_seconds BIGINT NOT NULL DEFAULT 0,
    mobs_killed  INT NOT NULL DEFAULT 0,
    blocks_mined INT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Os eixos do Placar cresceram depois da tabela existir em produção: `CREATE
-- TABLE IF NOT EXISTS` não adiciona coluna, e o primeiro `INSERT` com elas
-- falharia. Idempotente, como todo o resto do schema.
ALTER TABLE player_stats ADD COLUMN IF NOT EXISTS items_used     INT NOT NULL DEFAULT 0;
ALTER TABLE player_stats ADD COLUMN IF NOT EXISTS deaths         INT NOT NULL DEFAULT 0;
ALTER TABLE player_stats ADD COLUMN IF NOT EXISTS distance_cm    BIGINT NOT NULL DEFAULT 0;
ALTER TABLE player_stats ADD COLUMN IF NOT EXISTS players_killed INT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS player_stats_play ON player_stats (play_seconds DESC);

-- Inbox watermark: the instant the player last saw the news.
--
-- ## Why a watermark and not message rows
--
-- The news ALREADY lives in the truth tables: `sales` records every sale, and
-- an ended poll is derived from the clock. Copying them into a messages table
-- would create two sources of the same truth. The "read" state is one row per
-- player: the news is everything that happened AFTER that instant.
--
-- The first read creates the row with `seen_at = now()`: without it, an old
-- player would wake up with the whole history marked unread.
CREATE TABLE IF NOT EXISTS inbox_reads (
    player_uuid TEXT PRIMARY KEY,
    seen_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Os avisos do admin: a única notícia que não deriva de outra tabela. Sem
-- target_uuid o aviso é para TODOS; com ele, para um jogador só. O par
-- (target_uuid, target_name) é resolvido uma vez, na hora do envio: o feed lê
-- pelo uuid, então um jogador que muda de nome não perde o aviso.
CREATE TABLE IF NOT EXISTS notices (
    id          BIGSERIAL PRIMARY KEY,
    text        TEXT NOT NULL,
    target_uuid TEXT,
    target_name TEXT,
    author_uuid TEXT NOT NULL,
    author_name TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS notices_target ON notices (target_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS notices_created ON notices (created_at DESC);

-- Legado: preferências de notificação não existem mais no domínio (a tela mostra
-- as notificações recentes e o feed entrega todos os eventos). A tabela fica no
-- schema para não descartar dados de bancos antigos, mas nada a lê ou escreve.
CREATE TABLE IF NOT EXISTS notification_prefs (
    player_uuid TEXT NOT NULL,
    kind        TEXT NOT NULL,
    enabled     BOOLEAN NOT NULL DEFAULT true,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, kind)
);

-- ---------------------------------------------------------------------------
-- A loja da prefeitura saiu do servidor.
--
-- As tabelas `special_shop_items`, `special_shop_overrides`, `special_shop_balance`,
-- `special_purchases`, `treasury` e `treasury_payouts` NÃO são apagadas aqui: um
-- DROP num boot é uma migração destrutiva, e o histórico de compras e subsídios
-- de quem jogou é dado, não lixo. Elas ficam órfãs e inertes — nenhum código as
-- nomeia mais —, e o dia em que alguém quiser o histórico pode lê-las.
--
-- ## Por que a loja saiu
--
-- Ela vendia item por PROFISSÃO e pagava os 20% das vendas entre jogadores com o
-- dinheiro do município. As duas coisas dependiam de um nível que não fazia nada
-- visível: o bônus abstrato virou habilidade (3×3 do minerador, árvore inteira do
-- lenhador) e o subsídio virou desnecessário quando não há mais nada para
-- comprar com ele.

-- Module switches, flipped from the admin panel.
--
-- ## Why a table and not a configmap
--
-- The point of the switch is turning something off with NO deploy. The flag
-- lives in Postgres, the kernel reads it on every render and every click, and
-- the flip applies on the player's next screen. The seed owns NO rows here: it
-- is the admin's state, like the wallets. Missing row = on (fresh database,
-- everything up).
CREATE TABLE IF NOT EXISTS module_flags (
    module     TEXT PRIMARY KEY,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Configuração do servidor que o admin muda EM JOGO
--
-- `module_flags` resolve um booleano por módulo; aqui o valor é um número (ou
-- texto) que uma REGRA do servidor lê. O primeiro morador é a taxa de imposto
-- da loja (`shop.tax_percent`), que nasceu como constante de 5% no código.
--
-- ## Chave/valor e não uma coluna por ajuste
--
-- Uma coluna nova exigiria um deploy e um ALTER para cada ajuste; uma linha
-- nova não. O valor é TEXT porque o significado pertence a quem lê (o shop
-- valida 0..100) — a tabela não finge saber o tipo de todo ajuste futuro.
--
-- ## O seed NÃO é dono destas linhas
--
-- Como os interruptores: banco sem linha usa o padrão do código, e o seed roda
-- em todo boot sem sobrescrever o ajuste. Um deploy não desfaz o que o admin
-- mudou.
CREATE TABLE IF NOT EXISTS server_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Diário de auditoria: o livro razão do servidor
--
-- ## Por que um trigger e não um log escrito pela aplicação
--
-- O `Trim` corrige um depósito com `UPDATE ... SET qty = $2`, sobrescrevendo a
-- quantidade no lugar. Um log escrito pela aplicação teria que lembrar de
-- registrar o valor ANTES em cada um dos caminhos (depositar, retirar,
-- restaurar, corrigir) — e um caminho novo que esquecesse de logar ficaria
-- invisível. O trigger vê a linha inteira antes e depois, então o "64" que o
-- `UPDATE` descartou continua existindo aqui.
--
-- ## O que uma linha guarda
--
-- `before` e `after` são a linha INTEIRA em JSONB, incluindo o payload opaco do
-- item. É o que permite reconstruir o item, não só contá-lo: material, nome,
-- `item_data`, quantidade e slot.
--
-- ## Por que nem toda tabela está aqui
--
-- O seed reescreve `screens` e `screen_items` a cada boot, e
-- `player_stats`/`inbox_reads` são
-- marcos de leitura. Auditá-los encheria o diário com o boot e com o perfil,
-- escondendo o que importa. Ficam aqui as tabelas de CUSTÓDIA, DINHEIRO e
-- ESTADO DE OPERAÇÃO.
--
-- ## Imutável
--
-- UPDATE e DELETE são recusados por trigger. Escreveu, ficou. O único caminho
-- para remover linha é o TRUNCATE dos testes, que não deve existir em produção.
--
-- ## `actor_uuid` é o dono da LINHA no trigger, e o autor no event/app
--
-- A tabela não sabe quem estava logado: `module_flags` guarda o interruptor.
-- Ali o ator da linha é vazio e o autor real vem do evento — inventar um ator
-- na linha seria um palpite apresentado como fato.
--
-- ## Uma trilha só, com três origens
--
-- Houve QUATRO tabelas de auditoria: esta (o trigger), `event_journal` (o
-- evento), `storage_audit_log` (SYNC) e `ui_icons_audit` (ícone). Quatro
-- respostas para "o que aconteceu" é uma a mais do que alguém consegue
-- reconciliar: no dia em que duas discordarem, ninguém sabe qual vale.
--
-- A coluna `source` separa O TIPO de página, não o livro:
--
--   trigger  a linha da tabela mudou — `before`/`after` completos, escritos pelo banco
--   event    o jogador FEZ algo — `payload` do evento, escrito pelo observador do bus
--   app      um fluxo que não é nem linha nem evento (SYNC do baú, troca de ícone)
--
-- `entity` diz sobre o quê: a tabela (trigger), o nome do evento (event) ou a
-- ação (app). `op` é INSERT/UPDATE/DELETE no trigger e o tipo nas outras
-- (`EVENT`, `APP`), para um filtro nunca precisar de uma segunda convenção.
CREATE TABLE IF NOT EXISTS audit_journal (
    id         BIGSERIAL PRIMARY KEY,
    at         TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    -- Transaction that changed the row. Every journal row of one commit shares
    -- it, which is what lets a query answer "o que mudou junto".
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
DROP TRIGGER IF EXISTS audit_journal_immutable ON audit_journal;

-- The table existed before `source`/`entity`/`payload`. Add them in place so an
-- existing journal keeps every row it already had.
ALTER TABLE audit_journal ADD COLUMN IF NOT EXISTS source  TEXT NOT NULL DEFAULT 'trigger';
ALTER TABLE audit_journal ADD COLUMN IF NOT EXISTS entity  TEXT NOT NULL DEFAULT '';
ALTER TABLE audit_journal ADD COLUMN IF NOT EXISTS payload JSONB;
-- The old `row_key` was NOT NULL without a default: an event row names no row.
ALTER TABLE audit_journal ALTER COLUMN row_key SET DEFAULT '';

-- `op` was CHECK'd to the three trigger verbs. The event/app rows say `EVENT`
-- and `APP`, so the old constraint has to go before anything writes them.
ALTER TABLE audit_journal DROP CONSTRAINT IF EXISTS audit_journal_op_check;
ALTER TABLE audit_journal ADD CONSTRAINT audit_journal_op_check
    CHECK (op IN ('INSERT', 'UPDATE', 'DELETE', 'EVENT', 'APP'));

-- `table_name` was the trigger-era name for `entity`. Carry it over once, then
-- drop it: it is NOT NULL without a default, so leaving it would block every
-- INSERT the new function makes.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
         WHERE table_schema = 'public' AND table_name = 'audit_journal'
           AND column_name = 'table_name'
    ) THEN
        EXECUTE 'UPDATE audit_journal SET entity = table_name WHERE entity = ''''';
        EXECUTE 'ALTER TABLE audit_journal DROP COLUMN table_name';
    END IF;
END $$;

-- ---------------------------------------------------------------------------
-- Absorve as trilhas antigas ANTES de derrubá-las.
--
-- ## Por que copiar e não só dropar
--
-- `storage_audit_log` e `ui_icons_audit` guardam história que não existe em
-- outro lugar (quem trocou um ícone, quando um sync conflitou). "Uma tabela" não
-- pode significar "perder o que as outras tinham". A cópia roda uma vez: no boot
-- seguinte a tabela de origem já não existe, então o bloco não tem o que copiar.
-- ---------------------------------------------------------------------------
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
                WHERE table_schema = 'public' AND table_name = 'event_journal') THEN
        INSERT INTO audit_journal (at, source, entity, op, actor_uuid, actor_name, payload)
        SELECT occurred_at, 'event', name, 'EVENT', actor_uuid, actor_name, payload
          FROM event_journal;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables
                WHERE table_schema = 'public' AND table_name = 'storage_audit_log') THEN
        INSERT INTO audit_journal (at, source, entity, op, row_key, actor_uuid, actor_name, payload)
        SELECT created_at, 'app', action, 'APP', player_uuid, player_uuid, player_name,
               jsonb_build_object('version_from', version_from,
                                  'version_to', version_to,
                                  'detail', delta_summary)
          FROM storage_audit_log;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables
                WHERE table_schema = 'public' AND table_name = 'ui_icons_audit') THEN
        INSERT INTO audit_journal (at, source, entity, op, row_key, actor_uuid, actor_name, payload)
        SELECT created_at, 'app', action, 'APP', icon, actor_uuid, actor_name,
               jsonb_build_object('material', material, 'banner_patterns', banner_patterns)
          FROM ui_icons_audit;
    END IF;
END $$;

-- The indexes live HERE, after the ALTERs: on an existing database the table
-- already exists, so `CREATE TABLE IF NOT EXISTS` above is a no-op and the
-- columns only appear in the statements below.
CREATE INDEX IF NOT EXISTS audit_journal_actor  ON audit_journal (actor_uuid, at DESC);
CREATE INDEX IF NOT EXISTS audit_journal_entity ON audit_journal (source, entity, at DESC);
CREATE INDEX IF NOT EXISTS audit_journal_at     ON audit_journal (at DESC);

-- As quatro viram uma. `IF EXISTS` porque o segundo boot não as encontra.
DROP TABLE IF EXISTS event_journal;
DROP TABLE IF EXISTS storage_audit_log;
DROP TABLE IF EXISTS ui_icons_audit;

-- As tabelas legadas de eleição (`elections`/`candidates`/`votes`) não são
-- criadas nem lidas aqui: enquetes as substituíram. Se ainda existirem, são
-- derrubadas APENAS quando todos os votos legados já estão representados em
-- `poll_votes`; caso contrário ficam intactas para conferência manual.
DO $$
DECLARE
    missing INT := 0;
BEGIN
    IF to_regclass('public.votes') IS NOT NULL THEN
        EXECUTE $q$
            SELECT count(*) FROM votes v
             WHERE NOT EXISTS (
                 SELECT 1 FROM poll_votes pv
                  WHERE pv.poll_slug = v.election_slug
                    AND pv.voter_uuid = v.voter_uuid)
        $q$ INTO missing;
    END IF;

    IF missing > 0 THEN
        RAISE NOTICE 'legacy elections: % vote(s) have no matching poll_votes row — tables kept', missing;
        RETURN;
    END IF;

    DROP TABLE IF EXISTS votes;
    DROP TABLE IF EXISTS candidates;
    DROP TABLE IF EXISTS elections;
END $$;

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

    INSERT INTO audit_journal
        (source, entity, op, row_key, actor_uuid, actor_name, before, after)
    VALUES (
        'trigger', TG_TABLE_NAME, TG_OP, k,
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
    RAISE EXCEPTION 'journal is append-only: % on % refused', TG_OP, TG_TABLE_NAME;
END $$;

DROP TRIGGER IF EXISTS audit_journal ON storage_slots;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON storage_slots
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON shop_shelf;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON shop_shelf
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON shop_listings;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON shop_listings
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON sales;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON sales
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON wallets;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON wallets
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON daily_claims;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON daily_claims
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

-- O bônus de entrada e as recompensas de missão são dinheiro: entram no mesmo
-- diário das carteiras e vendas, com o jogador como ator.
DROP TRIGGER IF EXISTS audit_journal ON welcome_bonuses;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON welcome_bonuses
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON mission_claims;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON mission_claims
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON contract_accepts;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON contract_accepts
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON mission_week_claims;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON mission_week_claims
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON poll_votes;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON poll_votes
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON module_flags;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON module_flags
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

-- O ajuste do admin entra no mesmo diário: "quem mudou o imposto?" é
-- exatamente o tipo de pergunta que a trilha responde.
DROP TRIGGER IF EXISTS audit_journal ON server_settings;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON server_settings
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal_immutable ON audit_journal;
CREATE TRIGGER audit_journal_immutable BEFORE UPDATE OR DELETE ON audit_journal
    FOR EACH ROW EXECUTE FUNCTION journal_append_only();

-- ---------------------------------------------------------------------------
-- O evento mora na MESMA trilha
--
-- Antes era `event_journal`, uma tabela própria. Agora é `audit_journal` com
-- `source = 'event'`: o livro é um só, e a página diz o que ela é.
--
-- ## Por que continua sendo uma linha e não só log
--
-- Um evento que só existe no stdout do pod morre com o pod. Aqui ele é uma
-- linha: dá para reconstruir a linha do tempo de uma conta, contar depósitos de
-- um jogador suspeito, ou provar que a venda aconteceu antes do estorno.
--
-- ## Sem correlação com a linha do trigger
--
-- O evento é publicado DEPOIS do commit (um assinante nunca vê uma mudança que
-- voltou atrás), então ele não compartilha o `txid` da mutação. A ligação é o
-- id do agregado no payload (`StorageID`, `SaleID`, `ListingID`), que é o que a
-- consulta usa de qualquer jeito — e agora a fonte é o mesmo `source`.

-- ---------------------------------------------------------------------------
-- NDSHearts: persistência do PLUGIN, não do menu
--
-- O plugin continua dono da regra: posse, progresso e recarga são decididos
-- pelo jar, que é o único lado que vê um mob morrer ou um jogador levar o golpe.
-- Estas tabelas são um espelho BURRO: o plugin manda "kind X agora é do uuid Y"
-- e a linha é gravada. Nenhuma tela lê daqui — o retrato da coleção continua
-- viajando no request, do mesmo jeito que antes.
--
-- Por que elas existem: o servidor de jogo pode rodar fora do cluster
-- (EnxadaHost) e não resolve o Postgres interno. A API pública é a ponte, e o
-- banco continua sendo um só. As constraints são as mesmas do Postgres que o
-- plugin usava direto: `kind` é chave primária (um dono no mundo inteiro) e
-- (uuid, kind) / (uuid, ability) evitam duas linhas para o mesmo par.
CREATE TABLE IF NOT EXISTS nds_hearts_owners (
  kind        text primary key,
  owner       uuid not null,
  acquired_at timestamptz not null default now()
);

-- Quantas vezes a POSSE deste coração já trocou de dono.
--
-- O contador é do coração, não do jogador: o que se limita é a vida útil dele no
-- mercado (5 trocas). Começa em 0 num coração novo; sobe 1 em cada doação/venda;
-- o jar recusa a sexta e só deixa o dono "abrir mão" (devolver ao mundo).
--
-- Esta coluna é um espelho de compatibilidade (modo JDBC direto do jar e
-- backfill). A cópia DURÁVEL e permanente é `nds_hearts_transfers`, logo abaixo.
ALTER TABLE nds_hearts_owners ADD COLUMN IF NOT EXISTS transfers INTEGER NOT NULL DEFAULT 0;

-- O contador PERMANENTE de trocas de dono.
--
-- Fica fora de `nds_hearts_owners` porque a posse pode voltar ao pool (abrir mão,
-- morte, selo vencido) e o contador NÃO pode voltar com ela. Sem separar os dois,
-- um coração craftável teria a volta mais óbvia do mundo: deixe os ingredientes
-- prontos, bata o limite, abra mão e recraft — trocando para sempre.
--
-- Quem volta ao pool continua aposentado. Só some da tabela por decisão de
-- staff (`DELETE` manual); a API nunca zera no release, na morte nem no selo.
CREATE TABLE IF NOT EXISTS nds_hearts_transfers (
  kind      text primary key,
  transfers integer not null default 0
);

-- Backfill dos contadores que já moravam na linha da posse. O GREATEST protege
-- a cópia durável de uma escrita atrasada com contador menor.
INSERT INTO nds_hearts_transfers (kind, transfers)
SELECT kind, transfers FROM nds_hearts_owners
ON CONFLICT (kind) DO UPDATE
  SET transfers = GREATEST(nds_hearts_transfers.transfers, EXCLUDED.transfers);

CREATE TABLE IF NOT EXISTS nds_hearts_progress (
  uuid     uuid not null,
  kind     text not null,
  progress integer not null default 0,
  primary key (uuid, kind)
);

CREATE TABLE IF NOT EXISTS nds_hearts_cooldowns (
  uuid     uuid not null,
  ability  text not null,
  ready_at bigint not null,
  primary key (uuid, ability)
);

-- ---------------------------------------------------------------------------
-- Guildas (clãs)
--
-- Uma guilda é um grupo com nome e tag. `guild_members` é a única fonte de
-- vínculo: nada impede a mesma pessoa de estar em duas guildas, e a lista de
-- um jogador só mostra as DELE — a multiplicidade é privada. A única parte
-- pública é a tag escolhida em `guild_tag_choices`.
--
-- Inativar é um booleano, nunca um DELETE: membros, convites e chat continuam
-- no banco para o painel do admin auditar, e reativar devolve a guilda às
-- listas exatamente como estava.
CREATE TABLE IF NOT EXISTS guilds (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    tag        TEXT NOT NULL,
    -- A COR da tag é da GUILDA, não do jogador: quem pinta é o dono (ou um
    -- co-líder), e todo membro que mostra a tag vê a mesma cor. É um NOME da
    -- paleta ("red"), nunca um código do Minecraft. Vazio = padrão (branco).
    color      TEXT NOT NULL DEFAULT '',
    owner_uuid TEXT NOT NULL,
    owner_name TEXT NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- A tag é pública e única, mas a comparação é sem caixa: "LOB" e "lob" seriam
-- a mesma guilda aos olhos de quem lê o chat. O serviço ainda exige MAIÚSCULAS;
-- este índice é a segunda barreira contra uma escrita direta no banco.
CREATE UNIQUE INDEX IF NOT EXISTS guilds_tag_unique ON guilds (upper(tag));

-- Migração para bancos criados antes da cor por guilda (a cor era do jogador,
-- em `guild_tag_choices.color`, que continua no banco como histórico).
ALTER TABLE guilds ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS guild_members (
    guild_id    TEXT NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT 'member'
                CHECK (role IN ('owner', 'co_leader', 'member')),
    joined_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, player_uuid)
);

-- Migração para bancos criados antes do co-líder: o CHECK antigo só aceitava
-- 'owner' e 'member', e sem trocar a constraint o UPDATE para 'co_leader'
-- falharia num banco já semeado. DROP IF EXISTS + ADD é idempotente.
ALTER TABLE guild_members DROP CONSTRAINT IF EXISTS guild_members_role_check;
ALTER TABLE guild_members ADD CONSTRAINT guild_members_role_check
    CHECK (role IN ('owner', 'co_leader', 'member'));

CREATE INDEX IF NOT EXISTS guild_members_player ON guild_members (player_uuid);

-- O convite guarda o NOME digitado: a API não tem diretório de jogadores, e o
-- UUID só é conhecido quando quem aceita clica — o próprio pedido traz a
-- identidade. `invitee` é o nome em minúsculas, a chave do confronto.
CREATE TABLE IF NOT EXISTS guild_invites (
    guild_id    TEXT NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
    invitee     TEXT NOT NULL,
    player_name TEXT NOT NULL,
    invited_by  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, invitee)
);

CREATE TABLE IF NOT EXISTS guild_messages (
    id          BIGSERIAL PRIMARY KEY,
    guild_id    TEXT NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
    player_uuid TEXT NOT NULL,
    player_name TEXT NOT NULL,
    body        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS guild_messages_guild ON guild_messages (guild_id, id DESC);

CREATE TABLE IF NOT EXISTS guild_tags (
    player_uuid TEXT NOT NULL,
    tag         TEXT NOT NULL,
    granted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_uuid, tag)
);

CREATE TABLE IF NOT EXISTS guild_tag_choices (
    player_uuid TEXT PRIMARY KEY,
    tag         TEXT NOT NULL DEFAULT '',
    -- A COR da tag é um NOME da paleta ("red"), nunca um código do Minecraft:
    -- o banco não fala a formatação do jogo. Vazio = padrão (branco).
    color       TEXT NOT NULL DEFAULT ''
);

-- Migração para bancos criados antes das cores de tag.
ALTER TABLE guild_tag_choices ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';

-- Backfill da cor por guilda: a cor que o jogador escolhia era guardada por TAG,
-- então a guilda herda a cor MAIS USADA pelos membros que mostram a tag dela.
-- (Não há coluna `active` em guild_members: sair da guilda é apagar a linha.)
-- Roda em todo boot e é idempotente: só toca guilda com `color = ''`, e a
-- que o dono já pintou nunca é sobrescrita. Empate cai no nome da cor (ordem
-- determinística; a paleta vive no Go, não no SQL). Fica DEPOIS das duas tabelas
-- que lê: o DDL sobe na ordem do arquivo.
WITH guild_tag_votes AS (
    SELECT g.id AS guild_id, lower(c.color) AS color, count(*) AS total
    FROM guilds g
    JOIN guild_members m ON m.guild_id = g.id
    JOIN guild_tag_choices c ON c.player_uuid = m.player_uuid
    WHERE upper(c.tag) = upper(g.tag) AND c.color <> ''
    GROUP BY 1, 2
),
guild_tag_winners AS (
    SELECT guild_id, color,
           row_number() OVER (PARTITION BY guild_id ORDER BY total DESC, color) AS place
    FROM guild_tag_votes
)
UPDATE guilds SET color = w.color
FROM guild_tag_winners w
WHERE w.guild_id = guilds.id AND w.place = 1 AND guilds.color = '';

-- O nome digitado na primeira pergunta da criação espera a tag na segunda. O
-- plugin manda só o id do prompt, então este rascunho é o estado entre as duas
-- linhas de chat — uma linha por jogador, apagada no fim.
CREATE TABLE IF NOT EXISTS guild_creations (
    player_uuid TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

DROP TRIGGER IF EXISTS audit_journal ON guilds;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guilds
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON guild_members;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild_members
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON guild_messages;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild_messages
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

DROP TRIGGER IF EXISTS audit_journal ON guild_tags;
CREATE TRIGGER audit_journal AFTER INSERT OR UPDATE OR DELETE ON guild_tags
    FOR EACH ROW EXECUTE FUNCTION audit_journal_write();

-- ---------------------------------------------------------------------------
-- Ordens (pedidos de compra): Loja → Ordens.
--
-- `shop_orders` holds a requester's standing buy request and the escrow that
-- backs it. `shop_order_fulfillments` records each provider delivery against
-- the order with its tax and compensation state. Both are additive and
-- idempotent so existing shop data is untouched.
CREATE TABLE IF NOT EXISTS shop_orders (
    id             TEXT PRIMARY KEY,
    requester_uuid TEXT NOT NULL,
    requester_name TEXT NOT NULL,
    material       TEXT NOT NULL,
    item_name      TEXT NOT NULL,
    qty            INT NOT NULL CHECK (qty > 0 AND qty <= 192),
    remaining      INT NOT NULL CHECK (remaining >= 0),
    unit_price     BIGINT NOT NULL CHECK (unit_price > 0),
    -- Como ler `unit_price`: 'unit' (por unidade) ou 'wholesale' (pelo lote).
    -- Mesma razão de `shop_listings.price_mode`.
    price_mode     TEXT NOT NULL DEFAULT 'unit',
    escrow         BIGINT NOT NULL CHECK (escrow >= 0),
    status         TEXT NOT NULL CHECK (status IN ('open', 'done', 'cancelled')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at      TIMESTAMPTZ
);

-- A coluna entrou depois da tabela: `CREATE TABLE IF NOT EXISTS` não altera
-- tabela existente. Idempotente como o resto do schema.
ALTER TABLE shop_orders
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'shop_orders_price_mode_valid'
    ) THEN
        ALTER TABLE shop_orders
            ADD CONSTRAINT shop_orders_price_mode_valid
            CHECK (price_mode IN ('unit', 'wholesale'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS shop_orders_open
    ON shop_orders (status, created_at DESC) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS shop_orders_requester
    ON shop_orders (requester_uuid, created_at DESC);

CREATE TABLE IF NOT EXISTS shop_order_fulfillments (
    id           TEXT PRIMARY KEY,
    order_id     TEXT NOT NULL REFERENCES shop_orders(id),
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

ALTER TABLE shop_order_fulfillments
    ADD COLUMN IF NOT EXISTS price_mode TEXT NOT NULL DEFAULT 'unit';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'shop_order_fulfillments_price_mode_valid'
    ) THEN
        ALTER TABLE shop_order_fulfillments
            ADD CONSTRAINT shop_order_fulfillments_price_mode_valid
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
        WHERE table_name = 'shop_order_fulfillments'
          AND column_name = 'claimed_at'
    ) THEN
        ALTER TABLE shop_order_fulfillments ADD COLUMN claimed_at TIMESTAMPTZ;
        UPDATE shop_order_fulfillments SET claimed_at = created_at;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS shop_order_fulfillments_order
    ON shop_order_fulfillments (order_id, created_at DESC);

-- Custody rows delivered by an order fulfillment carry the fulfillment id so a
-- trim can reverse exactly the units this order added to the requester's
-- virtual chest.
ALTER TABLE storage_slots
    ADD COLUMN IF NOT EXISTS source_fulfillment_id TEXT;
CREATE INDEX IF NOT EXISTS storage_slots_source_fulfillment
    ON storage_slots (source_fulfillment_id) WHERE source_fulfillment_id IS NOT NULL;

-- ---------------------------------------------------------------------------
-- Pets: catálogo da loja e compras. A POSSE mora no FreeMinecraftModels (no
-- jogador); aqui ficam só o preço/disponibilidade de cada espécie e o registro
-- da compra, para o dinheiro e a entrega nunca saírem de sincronia.
CREATE TABLE IF NOT EXISTS pet_species (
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
ALTER TABLE pet_species
    ADD COLUMN IF NOT EXISTS ability_description TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS pet_purchases (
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

CREATE INDEX IF NOT EXISTS pet_purchases_player
    ON pet_purchases (player_uuid, created_at DESC);

-- ---------------------------------------------------------------------------
-- Mural de avisos (changelog): entradas publicadas pelo admin no /ndsa. O
-- mural no mundo exibe somente a mais recente.
CREATE TABLE IF NOT EXISTS changelog (
    id          BIGSERIAL PRIMARY KEY,
    title       TEXT NOT NULL,
    body        TEXT NOT NULL,
    author_uuid TEXT NOT NULL DEFAULT '',
    author_name TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS changelog_created
    ON changelog (created_at DESC, id DESC);

/* ------------------------------------------- NDSChestsImprovements (chestsim)
 *
 * Locks, trusted players, hopper faces and the ChestLockLite migration. Everything here is state the Java plugin only
 * reads/writes through the API; the game thread never owns a rule.
 */
CREATE TABLE IF NOT EXISTS csi_containers (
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

CREATE TABLE IF NOT EXISTS csi_trusted (
    container_id TEXT NOT NULL REFERENCES csi_containers(id) ON DELETE CASCADE,
    player_uuid  TEXT NOT NULL,
    player_name  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (container_id, player_uuid)
);

CREATE TABLE IF NOT EXISTS csi_password_access (
    container_id TEXT NOT NULL REFERENCES csi_containers(id) ON DELETE CASCADE,
    player_uuid  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (container_id, player_uuid)
);

CREATE TABLE IF NOT EXISTS csi_migrations (
    id         TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    result     JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- ---------------------------------------------------------------------------
-- NDSDimensions: passes temporários para Nether e The End.
--
-- Preço, duração, GUI, mensagens e pontos de spawn vivem em `server_settings`
-- com prefixo `ndsdimensions.`; a API resolve defaults no código. As sessões
-- e o débito ficam no Postgres: a compra é UMA transação (carteira + sessão),
-- e o índice parcial garante no máximo uma sessão ativa por jogador.
CREATE TABLE IF NOT EXISTS dimension_sessions (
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
    ON dimension_sessions (player_uuid) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS dimension_sessions_player
    ON dimension_sessions (player_uuid, purchased_at DESC);
