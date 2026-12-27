-- Seed of the first menu. Idempotent and only ADDITIVE: `DO NOTHING` guarantees
-- a restart does not undo what was edited in the database. Without it, a fresh
-- database would start with `/nascerdosol` opening an empty screen — which looks
-- like a bug and is only missing data.
--
-- The player-facing text stays in Portuguese (it is the server's language).
-- Identifiers — screen ids, item keys and action types — are English because
-- they are code.
--
-- ## Screens and templates
--
-- main             root menu
-- polls            poll list (renderer `polls`)
-- poll             TEMPLATE of one poll (renderer `poll`), opened as
--                  `poll:<slug>`, so a new poll needs no new screen
-- admin            admin panel (renderer `admin`): every poll, opens as owner
-- admin_icons      icon editor (renderer `admin_icons`): the runtime icon
--                  catalog, one item per swappable id
-- profile          player statistics (renderer `profile`): one category per
--                  item, no head. The NUMBERS never come from the database —
--                  the plugin reads Paper and sends them in the request; the
--                  database only holds the skeleton and the `{st_*}` text.
-- profile_mobs     profile detail lists (renderer `profile_mobs` and siblings)
-- voice            Voice Mobile (renderer `voice`)
-- voice_groups     open voice groups (renderer `voice_groups`)
-- voice_group      TEMPLATE of one group (renderer `voice_group`), opened as
--                  `voice_group:<uuid>` because the group UUID changes

/* ----------------------------------------------------- a limpeza do vidro velho */

-- The OLD hand-written filler rows are dropped BEFORE any screen is drawn. Every
-- seed of an earlier generation enumerated its own glass slots
-- (`profile.filler.21`, `main.filler.12`…), and a database that already ran one
-- keeps those rows forever: `ON CONFLICT DO NOTHING` protects them, and a real
-- row that MOVED onto that slot is silently skipped — the profile lost four of
-- its eight cards exactly this way when the band went from 9 columns to 7 and
-- the bottom row moved onto 21..24, which the old glass already owned.
--
-- No filler carries state (all grey glass, a `noop` click, an empty lore), so
-- dropping every one of them and letting the generic fill at the end redraw is
-- lossless — and it has to happen HERE, at the top, not next to the fill: the
-- per-screen INSERTs further down are the rows that would otherwise be skipped.
--
-- The GENERIC fill writes `glass`, not `filler`: a screen that was re-seeded by
-- the current code holds `profile.glass.11`, and the `.filler.%` pattern above
-- walked right past it. With the band moving, the old glass landed on the slots
-- the real rows were moving INTO — and the profile's `ON CONFLICT DO NOTHING`
-- skipped them, so "Tempo jogado" and "Mortes" were simply missing from the
-- screen (found in dev). Both patterns are dropped here.
DELETE FROM screen_items WHERE key LIKE '%.filler.%' OR key LIKE '%.glass.%';

-- Os teclados numéricos antigos (compra, preço de coração e quantidade de
-- pedido) viraram prompts. As telas e linhas que ainda existirem num banco
-- semeado saem aqui para que nenhum id antigo abra uma grade vazia.
DELETE FROM screen_items WHERE screen_id IN ('shop_buy', 'hearts_price', 'shop_order_qty');
DELETE FROM screens WHERE id IN ('shop_buy', 'hearts_price', 'shop_order_qty');

INSERT INTO screens (id, title, size, renderer, config) VALUES
    ('polls', '&e&lEnquetes', 54, 'polls',
     '{}'::jsonb),
    ('poll', '&e&lEnquete &8› &e&lEnquetes', 54, 'poll',
     '{}'::jsonb),
    ('admin', '&c&lCentral do admin', 54, 'static', '{}'::jsonb),
    -- The module switchboard: one row per module, drawn by the renderer
    -- `admin_modules` from the `module_flags` table. The skeleton is only the
    -- header and the navigation.
    ('admin_modules', '&c&lMódulos &8› &c&lCentral', 54, 'admin_modules',
     '{}'::jsonb),
    -- The polls list of the admin: the same screen that used to BE the panel,
    -- now one module behind the hub. One template, drawn per admin.
    ('admin_polls', '&c&lPainel do admin &8› &c&lCentral', 54, 'admin_polls',
     '{}'::jsonb),
    -- The icon editor. The CATALOG is derived (renderer `admin_icons`): one
    -- item per swappable id, drawn in the same look it currently renders. The
    -- skeleton here is only the header and the navigation.
    ('admin_icons', '&6&lÍcones do sistema', 54, 'admin_icons', '{}'::jsonb),
    -- O editor das montarias: o catálogo é DERIVADO (renderer `admin_mounts`),
    -- uma linha por número de jogo em `server_settings`. A moldura aqui é só o
    -- cabeçalho e a navegação.
    ('admin_mounts', '&6&lMontarias &8› &c&lCentral', 54, 'admin_mounts',
     '{}'::jsonb),
    ('profile', '&f&lMeu perfil', 54, 'profile', '{"head_slot": 27}'::jsonb),
    ('profile_mobs', '&c&lMobs mortos &8› &f&lMeu perfil', 54, 'profile_mobs',
     '{}'::jsonb),
    ('profile_blocks', '&b&lBlocos minerados &8› &f&lMeu perfil', 54, 'profile_blocks',
     '{}'::jsonb),
    ('profile_items', '&6&lItens usados &8› &f&lMeu perfil', 54, 'profile_items',
     '{}'::jsonb),
    -- The scoreboard. The list is derived per page (renderer `rank_*`); the
    -- hub is static. The cache is `player_stats`, filled by profile opens.
    ('ranks', '&6&lPlacar do servidor', 54, 'static', '{}'::jsonb),
    ('rank_playtime', '&e&lTempo jogado &8› &6&lPlacar', 54, 'rank_playtime',
     '{}'::jsonb),
    ('rank_mobs', '&c&lMobs mortos &8› &6&lPlacar', 54, 'rank_mobs',
     '{}'::jsonb),
    ('rank_blocks', '&b&lBlocos minerados &8› &6&lPlacar', 54, 'rank_blocks',
     '{}'::jsonb),
    ('rank_items', '&6&lItens usados &8› &6&lPlacar', 54, 'rank_items',
     '{}'::jsonb),
    ('rank_deaths', '&7&lMortes &8› &6&lPlacar', 54, 'rank_deaths',
     '{}'::jsonb),
    ('rank_distance', '&a&lDistância andada &8› &6&lPlacar', 54, 'rank_distance',
     '{}'::jsonb),
    ('rank_pvp', '&d&lJogadores mortos &8› &6&lPlacar', 54, 'rank_pvp',
     '{}'::jsonb),
    -- O carisma de profissão também é um eixo do Placar. As linhas vêm do plugin
    -- NDSProfessions no corpo do CLIQUE (o ranking não cabe na URL), e a
    -- profissão de cada jogador só se vê aqui.
    ('rank_professions', '&b&lCarisma de profissão &8› &6&lPlacar', 54, 'rank_professions',
     '{}'::jsonb),
    -- O placar de corações não lê o cache `player_stats` como os outros eixos:
    -- a posse é `nds_hearts_owners`, espelhada pelo plugin a cada mudança.
    ('rank_hearts', '&d&lCorações &8› &6&lPlacar', 54, 'rank_hearts',
     '{}'::jsonb),
    -- The wallet statement: every coin that entered or left, read from the
    -- tables that ARE the truth (sales, daily_claims).
    ('ledger', '&6&lExtrato &8› &f&lMeu perfil', 54, 'ledger',
     '{}'::jsonb),
    -- The inbox. The entries are DERIVED (sales since the watermark, owned
    -- polls that ended since it); the watermark lives in `inbox_reads`.
    -- As profissões. A verdade (carisma, nível, catálogo) mora no plugin
    -- NDSProfessions: o banco guarda só o esqueleto e o renderer desenha o
    -- retrato que veio no pedido — o mesmo desenho das estatísticas.
    ('professions', '&b&lProfissões', 54, 'professions',
     '{}'::jsonb),
    ('professions_choose', '&a&lEscolher profissão &8› &b&lProfissões', 54, 'professions_choose',
     '{}'::jsonb),
    ('professions_change', '&c&lTrocar de profissão &8› &b&lProfissões', 54, 'professions_change',
     '{}'::jsonb),
    ('inbox', '&e&lCaixa de entrada', 54, 'inbox',
     '{}'::jsonb),
    -- Voice. The skeleton lives here; session, groups, password and members
    -- come from the PLUGIN, which reads Simple Voice Chat and sends a snapshot
    -- with the request. The database stores no voice state: a copy would lie on
    -- the first restart, showing "parar voice" with no session at all.
    ('voice', '&b&lVoice Mobile', 54, 'voice',
     -- The 36-slot list is also the voice CONTROL band: the service draws
     -- start/stop, groups and leave inside 9..44, over the glass.
     '{}'::jsonb),
    ('voice_groups', '&b&lGrupos de voz &8› &b&lVoice Mobile', 54, 'voice_groups',
     '{}'::jsonb),
    ('voice_group', '&b&lGrupo de voz &8› &b&lGrupos', 54, 'voice_group',
     '{}'::jsonb),
    -- The market. ONE template (`shop`) draws every screen of the module: the
    -- market grouped by item, the offers of one item (`shop:item:<listing>`),
    -- and one player's own shelf (`shop:<uuid>`) — the same trick as polls, so a
    -- new seller never needs a new screen.
    -- A loja tem UMA barra de controles na última fileira (45..53), ao lado de
    -- Voltar e Fechar, e o pager mora nela como em toda lista (51/52). Os três
    -- filtros de ordem ficam nos cantos do cabeçalho (0..2), deixando a barra
    -- de baixo para as portas e as setas. Por isso a lista ocupa as quatro
    -- fileiras do meio, 9..44. A configuração viaja no banco porque a faixa é
    -- parte do contrato de layout, como o tamanho.
    ('shop', '&6&lLoja', 54, 'shop',
     '{"list_slots": [9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
                      24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38,
                      39, 40, 41, 42, 43, 44]}'::jsonb),
    ('forbes', '&6&lForbes &8› &6&lPlacar', 54, 'forbes',
     '{}'::jsonb),
    -- The virtual chest. 36 personal slots drawn in the middle three rows, the
    -- same grid as every other screen; the content is derived per player, so the
    -- database only holds the header and the buttons.
    ('storage', '&d&lBaú virtual', 54, 'storage',
     '{}'::jsonb),
    -- The selling shelf: the items a player put up BEFORE deciding a price. One
    -- template, drawn per player, same 36-slot grid.
    ('shop_shelf', '&6&lPrateleira de venda', 54, 'shop_shelf',
     '{}'::jsonb),
    -- The price screen of a selling bench: the player chooses unit or wholesale
    -- and the value itself is asked through the prompt. The template is only the
    -- skeleton and the controls; the renderer draws the two modes.
    ('shop_price', '&e&lDefinir preço', 54, 'shop_price', '{}'::jsonb),
    -- The trail of ONE profession, drawn from the plugin's catalog: the slug
    -- (`professions_trail:<id>`) says which, so one template serves all fifteen.
    ('professions_trail', '&b&lTrilha &8› &b&lProfissões', 54, 'professions_trail',
     '{}'::jsonb),
    -- Two cards side by side. The slug is `<name a>:<name b>`, and the ranking
    -- the plugin already sent is the whole source.
    ('professions_compare', '&b&lComparar &8› &b&lProfissões', 54, 'professions_compare',
     '{}'::jsonb),
    -- As guildas. Cada tela tem um renderer próprio porque a lista é derivada
    -- por espectador; a moldura (Voltar/Fechar) e os botões fixos vivem no seed.
    -- A mesma tela `guild` desenha qualquer guilda: o id viaja no slug.
    ('guilds', '&e&lGuildas &8› &fMenu', 54, 'guilds', '{}'::jsonb),
    ('guild', '&e&lGuilda &8› &e&lGuildas', 54, 'guild', '{}'::jsonb),
    ('guild_members', '&f&lMembros &8› &e&lGuilda', 54, 'guild_members', '{}'::jsonb),
    -- Os seletores de CABEÇA que substituíram o "digite o nome no chat".
    ('guild_invite_pick', '&a&lConvidar &8› &e&lGuilda', 54, 'guild_invite_pick', '{}'::jsonb),
    ('guild_coleader_pick', '&b&lCo-líder &8› &e&lGuilda', 54, 'guild_coleader_pick', '{}'::jsonb),
    ('guild_kick_confirm', '&c&lExpulsar &8› &f&lMembros', 54, 'guild_kick_confirm', '{}'::jsonb),
    ('guild_invites', '&e&lConvites &8› &e&lGuildas', 54, 'guild_invites', '{}'::jsonb),
    ('tags', '&b&lTags &8› &f&lMeu perfil', 54, 'tags', '{}'::jsonb),
    ('tag_colors', '&b&lCor da tag &8› &b&lTags', 54, 'tag_colors', '{}'::jsonb),
    ('admin_guilds', '&c&lGuildas &8› &c&lCentral', 54, 'admin_guilds', '{}'::jsonb),
    ('admin_guild', '&c&lGuilda &8› &c&lGuildas', 54, 'admin_guild', '{}'::jsonb),
    -- A lista de membros vista pelo staff: MESMO renderer da tela do jogador, e
    -- um prefixo só dela para o "Voltar" retornar ao painel do admin.
    ('admin_guild_members', '&c&lMembros &8› &c&lGuilda', 54, 'admin_guild_members', '{}'::jsonb),
    -- O placar por guilda. O hub é estático; cada eixo é uma tela dinâmica que
    -- soma os membros. `list_slots` começa em 10 para a primeira fileira nascer
    -- alinhada à esquerda, como uma tabela.
    ('rank_guilds', '&6&lPlacar de guildas &8› &6&lPlacar', 54, 'static', '{}'::jsonb),
    ('rank_guild_playtime', '&e&lTempo por guilda &8› &6&lPlacar', 54, 'rank_guild_playtime',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_mobs', '&c&lMobs por guilda &8› &6&lPlacar', 54, 'rank_guild_mobs',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_blocks', '&b&lBlocos por guilda &8› &6&lPlacar', 54, 'rank_guild_blocks',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_items', '&6&lItens por guilda &8› &6&lPlacar', 54, 'rank_guild_items',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_deaths', '&7&lMortes por guilda &8› &6&lPlacar', 54, 'rank_guild_deaths',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_distance', '&a&lDistância por guilda &8› &6&lPlacar', 54, 'rank_guild_distance',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_pvp', '&d&lPVP por guilda &8› &6&lPlacar', 54, 'rank_guild_pvp',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    -- Os três eixos que só existiam do lado de PESSOA: carisma de profissão,
    -- corações e o Forbes de NDSCoins. Cada um espelha a tela individual do
    -- mesmo nome, somando os membros.
    ('rank_guild_professions', '&b&lCarisma por guilda &8› &6&lPlacar', 54, 'rank_guild_professions',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_hearts', '&d&lCorações por guilda &8› &6&lPlacar', 54, 'rank_guild_hearts',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    ('rank_guild_forbes', '&6&lNDSCoins por guilda &8› &6&lPlacar', 54, 'rank_guild_forbes',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb)
-- DO UPDATE, not DO NOTHING: the size and the list slots of a screen are part of
-- the layout contract, and a database created before the 54-slot migration still
-- says 27. `DO NOTHING` would make the seed "apply" while every boot keeps the
-- old geometry — the worst kind of green.
ON CONFLICT (id) DO UPDATE
SET title = EXCLUDED.title, size = EXCLUDED.size, config = EXCLUDED.config,
    renderer = EXCLUDED.renderer, updated_at = now();

-- No poll is seeded on purpose: the list starts EMPTY and the players create
-- their own. A seeded poll reappears on every boot after being deleted, which is
-- why it is not here.

/* ------------------------------------------------------------------ main */

-- The seed also owns EVERY navigation control it generates: the `.back`,
-- `.close` and `.home` keys are built by the inserts below
-- (`t.screen_id || '.back'`). Their material CHANGED over time — "Voltar" was
-- an ARROW item and "Fechar" a BARRIER block before both became banners — and
-- an old database still holds those rows at the SAME slot and key, where
-- `ON CONFLICT DO NOTHING` cannot replace them: the old look would survive
-- every restart (seen in dev: the arrow and the barrier weeks after the
-- banner deploy). The seed reclaims the keys — delete, then every insert below
-- lands fresh. The banner-pattern update at the end of this file re-applies
-- the arrow and the X on the new rows.
--
-- Deleting by KEY and not by slot: these keys are all seed-generated, so no
-- custom item of the admin carries them. A filler (glass) that an older grid
-- left sitting on a control slot (45, 49, 53) goes too — every insert below
-- draws controls first and fillers after, so the glass is re-inserted only
-- where no control lives.
DELETE FROM screen_items
WHERE key LIKE '%.back' OR key LIKE '%.close' OR key LIKE '%.home'
   OR (key LIKE '%.filler.%' AND slot IN (45, 49, 53));

-- One item per column of the first row (slots 11..14 and 20..23, the centred
-- seven-column band). "Profissões" does not
-- open a screen: clicking it replies with a message, because an empty screen
-- looks like a bug and an honest message does not.
--
/* ---------------------------------------------------------------- profile */

-- The profile screen. The viewer head LEFT the screen: the entry stays in the
-- home menu, the profile shows only the statistics. The eight categories fill
-- the centred seven-column band: four per row, 11..14 and 20..23.
--
-- The `{st_*}` placeholders are filled by the service with what the plugin read
-- from Paper. If the plugin sends nothing they become "0": the profile opens
-- empty, never broken.
-- These rows MOVED twice: with the 54-slot migration (the categories were 9..16
-- around a head at 13) and again when the band became seven centred columns. A plain
-- `ON CONFLICT DO NOTHING` would leave every existing database with the old
-- geometry, so the owned rows are deleted first — the same trick as the home.
DELETE FROM screen_items
WHERE screen_id = 'profile'
  AND (key IN ('profile.playtime', 'profile.mobs', 'profile.blocks',
               'profile.items', 'profile.deaths', 'profile.distance',
               'profile.pvp', 'profile.ledger', 'profile.back', 'profile.close')
       OR (key LIKE 'profile.filler.%' AND slot IN (17, 45)))
  AND (key, slot) NOT IN (VALUES
        ('profile.playtime', 10), ('profile.mobs', 12), ('profile.blocks', 14),
        ('profile.items', 16), ('profile.deaths', 19),
        ('profile.distance', 21), ('profile.pvp', 23), ('profile.ledger', 25),
        ('profile.back', 45), ('profile.close', 53));

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('profile', 10, 'profile.playtime', 'CLOCK', '&e&lTempo jogado',
     '["&7Você já jogou &f{st_play_time}&7.","","&8Só o tempo com o servidor aberto."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile', 12, 'profile.mobs', 'IRON_SWORD', '&c&lMobs mortos',
     '["&7Total: &f{st_mobs}","{st_top_mob}","","&eClique para ver a lista."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile', 14, 'profile.blocks', 'DIAMOND_PICKAXE', '&b&lBlocos minerados',
     '["&7Total: &f{st_blocks}","{st_top_block}","","&eClique para ver a lista."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile', 16, 'profile.items', 'BRICKS', '&6&lItens usados',
     '["&7Total: &f{st_items}","","&eClique para ver a lista.","","&8Balde, comida, semente, bloco...","&8tudo o que saiu da mão."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile', 19, 'profile.deaths', 'SKELETON_SKULL', '&4&lMortes',
     '["&7Total: &f{st_deaths}","","&8Todo mundo morre. Nenhum juízo."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    -- PVP: PLAYERS killed, not your own deaths. No "click to see the list": the
    -- game does not record who you killed (only the total), and promising a
    -- screen that would show the same number again would be a lie.
    ('profile', 23, 'profile.pvp', 'NETHERITE_SWORD', '&d&lJogadores mortos',
     '["&7Total: &f{st_pvp}","","&8Jogadores derrubados por você.","&8As suas mortes ficam em Mortes."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    -- The wallet statement: every purchase, sale and daily claim, newest
    -- first. The rows come from the tables that recorded the money, so the
    -- statement cannot disagree with the balance.
    ('profile', 25, 'profile.ledger', 'BOOK', '&6&lExtrato',
     '["&7Tudo que passou pela sua carteira:","&7compras, vendas e resgates.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"ledger"}'::jsonb),
    ('profile', 21, 'profile.distance', 'LEATHER_BOOTS', '&a&lDistância andada',
     '["&7Total: &f{st_distance}","","&8A pé, não de barco nem de elytra."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile', 45, 'profile.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu principal."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('profile', 53, 'profile.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Border filler: grey glass. The click does nothing (`noop`) and the default
-- message is "Slot vazio." — better than a hole in the menu.
--
-- Slot 22 was the viewer head's; the head left the profile, and the filler
-- covers the slot so the centre row has no hole.

/* -------------------------------------------------------- profile detail */

-- The old geometry left filler rows at 45 and 49; the Back/Home rows replace
-- them, so the owned slots are cleared first (a plain DO NOTHING would keep the
-- glass and silently skip the buttons).
DELETE FROM screen_items
WHERE screen_id IN ('profile_mobs', 'profile_blocks', 'profile_items')
  AND (key LIKE 'profile_m%.filler.%' OR key LIKE 'profile_b%.filler.%' OR key LIKE 'profile_i%.filler.%'
       OR key LIKE 'profile_%.back' OR key LIKE 'profile_%.close' OR key LIKE 'profile_%.home')
  AND (key, slot) NOT IN (VALUES
        ('profile_mobs.back', 45), ('profile_mobs.home', 49), ('profile_mobs.close', 53),
        ('profile_blocks.back', 45), ('profile_blocks.home', 49), ('profile_blocks.close', 53),
        ('profile_items.back', 45), ('profile_items.home', 49), ('profile_items.close', 53));

-- Header of the three detail screens. The LIST (slots 18..50) is not here: the
-- service derives it from what the plugin sent on the click. With no data the
-- service puts a notice in the first slot instead of leaving a hole.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('profile_mobs', 4, 'profile_mobs.info', 'IRON_SWORD', '&c&lMobs mortos',
     '["&7Cada tipo de mob que você","&7matou, do maior para o menor.","","&7Total: &f{st_mobs}"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile_blocks', 4, 'profile_blocks.info', 'DIAMOND_PICKAXE', '&b&lBlocos minerados',
     '["&7Cada bloco que você minerou,","&7do maior para o menor.","","&7Total: &f{st_blocks}"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('profile_items', 4, 'profile_items.info', 'BRICKS', '&6&lItens usados',
     '["&7Cada item que saiu da sua mão,","&7do maior para o menor.","","&7Total: &f{st_items}"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Back (45), Home (49) and Close (53): the same row everywhere. From here,
-- "Voltar" goes up one level, to the profile; "Menu principal" jumps straight
-- to the home without walking back through the profile first.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
SELECT t.screen_id, 45, t.screen_id || '.back', 'BLACK_BANNER', '&cVoltar',
       '["&7Volta ao seu perfil."]'::jsonb, 1,
       '{"type":"open","screen":"profile"}'::jsonb
FROM (VALUES ('profile_mobs'), ('profile_blocks'), ('profile_items')) AS t(screen_id)
ON CONFLICT (screen_id, slot) DO NOTHING;

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
SELECT t.screen_id, 49, t.screen_id || '.home', 'NETHER_STAR', '&f&lMenu principal',
       '["&7Volta direto ao menu principal."]'::jsonb, 1,
       '{"type":"open","screen":"nds"}'::jsonb
FROM (VALUES ('profile_mobs'), ('profile_blocks'), ('profile_items')) AS t(screen_id)
ON CONFLICT (screen_id, slot) DO NOTHING;

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
SELECT t.screen_id, 53, t.screen_id || '.close', 'BLACK_BANNER', '&cFechar',
       '["&7Fecha o menu."]'::jsonb, 1,
       '{"type":"close"}'::jsonb
FROM (VALUES ('profile_mobs'), ('profile_blocks'), ('profile_items')) AS t(screen_id)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Glass border: everything outside the header, the list and the buttons.

/* --------------------------------------------------- old screens, gone */

-- The retired voting screens were replaced by polls: the owner defines N
-- options and everybody votes on one. The old screens and their rows are
-- removed here so the removal survives the restart, exactly like the Voice
-- Mobile button did on the home.
DELETE FROM screen_items WHERE screen_id IN ('elections', 'election', 'admin_election');
DELETE FROM screens WHERE id IN ('elections', 'election', 'admin_election');

/* ------------------------------------------------------------------ polls */

-- The list of polls. Each poll is DERIVED (renderer `polls`); the fixed items
-- are the header, the navigation and the CREATE button — anyone can create, so
-- the button is a plain database row whose action the poll module handles.
-- 51/52 stay glass: the pager arrows the service draws go over them.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('polls', 4, 'polls.info', 'PAPER', '&e&lComo funciona',
     '["&7Qualquer jogador cria uma enquete","&7com as opções que quiser;","&7quem criou controla os prazos.","","&7Enquetes abertas: &f{total_polls}"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('polls', 45, 'polls.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu principal."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('polls', 50, 'polls.create', 'EMERALD', '&a&lCriar enquete',
     '["&7Cria a sua: um nome, quantas","&7opções quiser, e todo mundo","&7vota.","","&eClique para criar."]'::jsonb, 1,
     '{"type":"poll_create"}'::jsonb),
    ('polls', 53, 'polls.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;


/* ------------------------------------------------------------------- poll */

-- One poll. The OPTIONS are derived (renderer `poll`): one item per option with
-- the live count in the lore, paginated over the whole band. The owner row is
-- drawn by the service OVER the glass at 46/47/48/49/50 — for everybody else those
-- stay glass, which is how a poll never shows controls that are not yours.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('poll', 4, 'poll.info', 'PAPER', '&e&lEnquete',
     '["&7Pergunta: &f{poll}","","&7Prazo: &f{deadline}","&7Seu voto: &f{my_vote}","","&7Clique numa opção para votar."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('poll', 45, 'poll.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a lista de enquetes."]'::jsonb, 1,
     '{"type":"open","screen":"polls"}'::jsonb),
    ('poll', 53, 'poll.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;


/* ----------------------------------------------------------------- admin */

-- The admin became a HUB, not a list. Every module behind it has its own
-- screen (admin_polls, admin_icons), so adding the next admin tool is adding a
-- button here and a screen below — the hub never turns into a wall.
--
-- The rite is the home's: every stored admin.* key is seed-owned, so the seed
-- deletes ALL of them and inserts the hub fresh. That is also what moves the
-- OLD panel out of the way: a database seeded before the split holds the old
-- list rows under screen `admin`, and the delete makes the rename survive the
-- restart (the old rows would otherwise sit forever under `ON CONFLICT DO
-- NOTHING`).
DELETE FROM screen_items
WHERE (screen_id = 'admin' AND key LIKE 'admin.%')
   OR screen_id IN ('admin_polls', 'admin_modules', 'admin_special',
                    'admin_special_item');
-- As duas telas da loja da prefeitura saem do banco: o seed não as cria mais, e
-- uma tela que só tem vidro ainda responde a um id antigo com uma grade vazia.
DELETE FROM screens WHERE id IN ('admin_special', 'admin_special_item', 'shop_special');

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('admin', 4, 'admin.info', 'PAPER', '&c&lCentral do admin',
     '["&7O painel central do servidor:","&7um módulo por botão.","","&cSó para admins."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin', 10, 'admin.polls', 'EMERALD', '&a&lEnquetes',
     '["&7Todas as enquetes do servidor.","&7Abra uma como dono, crie","&7ou veja o que está no ar.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_polls"}'::jsonb),
    ('admin', 13, 'admin.icons', 'NAME_TAG', '&6&lÍcones',
     '["&7Troca os ícones do sistema: Voltar,","&7números, loja, baú...","&7Segure um item na mão e clique.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_icons"}'::jsonb),
    ('admin', 16, 'admin.modules', 'COMMAND_BLOCK', '&4&lMódulos',
     '["&7Liga e desliga os módulos do","&7servidor, SEM deploy: enquetes,","&7loja, baú, voz, placar, caixa...","","&cDesligar não apaga nada:","&cos dados ficam guardados.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_modules"}'::jsonb),
    -- A coleção vista do lado do admin: escolher um jogador e dar/tirar
    -- corações. A tela é LOCAL (o inventário do NDSHearts); o plugin
    -- intercepta esta chave e nem chega a chamar a API. Os três módulos da
    -- linha de cima agora são 10/13/16 (a loja da prefeitura saiu): 13 é o do
    -- meio, e 22 fica embaixo dele.
    --
    -- Igual ao botão da home: nasce escondido enquanto o módulo `hearts` estiver
    -- desligado, e o kernel troca a linha por vidro.
    ('admin', 22, 'admin.hearts', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Escolha um jogador online e dê","&7ou tire corações um a um.","","&7O coração é único no servidor:","&7dar toma de quem já tem.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin', 53, 'admin.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

/* ------------------------------------------------------------- admin_polls */

-- The polls panel, where the old admin screen lives now. Clicking a row opens
-- the poll with the owner's controls (the admin badge counts as ownership
-- inside the poll). The list paginates like the polls screen, and "Nova
-- enquete" is the same prompt any player gets on the polls list.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('admin_polls', 4, 'admin_polls.info', 'PAPER', '&c&lPainel do admin',
     '["&7Todas as enquetes do servidor.","&7Clique numa para abrir como dono.","","&7Enquetes cadastradas: &f{total_polls}"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_polls', 45, 'admin_polls.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"admin"}'::jsonb),
    ('admin_polls', 50, 'admin_polls.create', 'EMERALD', '&a&lNova enquete',
     '["&7Cria uma enquete nova, com","&7você como dono.","","&eClique para criar."]'::jsonb, 1,
     '{"type":"poll_create"}'::jsonb),
    ('admin_polls', 53, 'admin_polls.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;


/* ----------------------------------------------------------- admin_modules */

-- The switchboard. The rows are derived per render (renderer `admin_modules`):
-- one per module, ON first; the skeleton here is the header and the controls.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('admin_modules', 4, 'admin_modules.info', 'LEVER', '&4&lMódulos do servidor',
     '["&7Liga e desliga cada módulo","&7sem deploy, na hora.","","&7Status atual: &f{enabled_modules}&7/","&f{total_modules}&7 ligados.","","&8Desligar não apaga nada."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_modules', 45, 'admin_modules.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"admin"}'::jsonb),
    ('admin_modules', 53, 'admin_modules.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;


/* ------------------------------------------------------------- admin_icons */

-- The icon editor. The catalog (43 ids, two pages) is drawn by the renderer
-- over slots 9..44 (36 per page); the skeleton is only the instruction header,
-- the reset button and the navigation.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('admin_icons', 4, 'admin_icons.info', 'PAINTING', '&6&lÍcones do sistema',
     '["&7Segure o item na mão e clique","&7num ícone para aplicá-lo a","&7TODOS os menus, para todo mundo.","","&7Mão vazia: volta ao padrão.","&7O brilho marca os trocados.","","&7A lore de um ícone trocado","&7mostra quem aplicou e quando."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_icons', 49, 'admin_icons.reset_all', 'TNT', '&c&lRestaurar tudo',
     '["&7Volta TODOS os ícones ao","&7padrão de uma vez.","","&cCuidado: não tem volta","&ce não pede confirmação."]'::jsonb, 1,
     '{"type":"icon_reset_all"}'::jsonb),
    ('admin_icons', 45, 'admin_icons.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"admin"}'::jsonb),
    ('admin_icons', 53, 'admin_icons.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- The catalog grew twice: 33..44 used to be glass when the editor stopped at
-- 24, then 28 ids. Page 1 now fills 9..44, and slot 49 is the reset button.
-- The DELETE-first is what keeps the filler from fighting the new rows.
DELETE FROM screen_items
WHERE screen_id = 'admin_icons'
  AND key LIKE 'admin_icons.filler.%'
  AND slot IN (33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 49);


/* ------------------------------------------------------------ admin_mounts */

-- O editor das montarias. A LISTA é derivada (renderer `admin_mounts`): uma
-- linha por número do catálogo, em duas páginas; o seed só garante o cabeçalho,
-- a saída e o vidro. Um número novo no plugin/API nasce visível sem migração,
-- pelo mesmo motivo do editor de ícones.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('admin_mounts', 4, 'admin_mounts.info', 'SADDLE', '&6&lMontarias',
     '["&7Doma, selas, velocidade, fôlego","&7e passivas das sete montarias.","","&7Tudo mora em &fserver_settings&7 e o","&7plugin aplica em segundos, sem","&7deploy e sem reiniciar.","","&8Sem valor = padrão do servidor."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_mounts', 45, 'admin_mounts.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('admin_mounts', 53, 'admin_mounts.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;


/* ------------------------------------------------------------------ voice */

-- The voice tab skeleton. Only what does NOT change with state is here:
--
--   session on?  the service swaps "iniciar" for "parar" in the SAME slot
--   groups       come from the plugin, one item per group, in the list slots
--   password     comes from the plugin as a boolean; the password itself never leaves it
--
-- A fixed item for "start" and another for "stop" would leave both visible at
-- the same time — the same reason as the poll panel.
-- The grid moved on all three screens: "Voltar" 51 -> 45, and the screens whose
-- Voltar does not go to the home gain "Menu principal" at 49.
DELETE FROM screen_items
WHERE screen_id IN ('voice', 'voice_groups', 'voice_group')
  AND ((key IN ('voice.back', 'voice.close', 'voice_groups.back', 'voice_groups.close',
                'voice_group.back', 'voice_group.close'))
       OR (key LIKE 'voice%.filler.%' AND slot IN (45, 49)))
  AND (key, slot) NOT IN (VALUES
        ('voice.back', 45), ('voice.close', 53),
        ('voice_groups.back', 45), ('voice_groups.close', 53),
        ('voice_group.back', 45), ('voice_group.close', 53));

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('voice', 4, 'voice.info', 'NOTE_BLOCK', '&b&lVoice Mobile',
     '["&7Sem o mod instalado, é por aqui","&7que você fala e ouve no celular.","","&8Inicie, pare e entre em grupos","&8de voz pelos botões abaixo."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('voice', 45, 'voice.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu principal."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('voice', 53, 'voice.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('voice_groups', 4, 'voice_groups.info', 'BELL', '&b&lGrupos de voz',
     '["&7Escolha um grupo para ver","&7quem está nele.","","&8Grupos são criados com","&8/voicechat"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('voice_groups', 45, 'voice_groups.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a tela de voz."]'::jsonb, 1,
     '{"type":"open","screen":"voice"}'::jsonb),
    ('voice_groups', 49, 'voice_groups.home', 'NETHER_STAR', '&f&lMenu principal',
     '["&7Volta direto ao menu principal."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('voice_groups', 53, 'voice_groups.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('voice_group', 4, 'voice_group.info', 'BELL', '&b&lGrupo de voz',
     '["&7Quem está aqui aparece nas","&7cabeças abaixo.","","&eClique em Juntar-se para","&eentrar no canal."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('voice_group', 45, 'voice_group.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a lista de grupos."]'::jsonb, 1,
     '{"type":"open","screen":"voice_groups"}'::jsonb),
    ('voice_group', 49, 'voice_group.home', 'NETHER_STAR', '&f&lMenu principal',
     '["&7Volta direto ao menu principal."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('voice_group', 53, 'voice_group.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Glass border. Every slot outside the header, Back and Close gets glass —
-- including the CONTROL slots (11, 13, 15, 18). The service draws over them
-- (`MergeBySlot` replaces the item in the same slot), so a control that does not
-- exist in that state leaves glass instead of a hole: a chest screen with a hole
-- looks like a defect, not like absence. On `voice`, "Voltar" went to 45 and 51
-- is now glass too; on the group screens, 45/49 are Back/Home and 51/52 are glass.

-- In the group list, the 36-slot band (9..44) belongs to the list, one item per
-- group or member. The glass stays there too and a group replaces it: without
-- that, a list with one group would leave thirty-five empty squares.

/* --------------------------------------------------------------- NDSCoins */

-- The market. Only what does NOT depend on state is here: the wallet item (its
-- `{balance}` is a placeholder), Back and Close. Everything else — the items on
-- sale (grouped by item), the offers of one item, one player's own shelf, the
-- chest button, the sort buttons and the daily coin's value — is drawn by the
-- service, because it depends on WHO is looking and on what is in the database
-- right now.
--
-- The glass covers every non-list slot, including the control slots: the service
-- draws over it (`MergeBySlot` replaces the item in the same slot), so a control
-- that does not apply leaves glass instead of a hole. That is how the chest
-- disappears inside somebody else's shop without leaving a gap.
-- The grid moved: "Voltar" 51 -> 45 and "Menu principal" at 49 (the Forbes'
-- Voltar goes to the loja, not to the home). The old glass at 45/49 is cleared
-- first, or the new rows would be silently skipped by `DO NOTHING`.
DELETE FROM screen_items
WHERE screen_id IN ('shop', 'forbes')
  AND (key IN ('forbes.back', 'forbes.home')
       OR (key LIKE '%.filler.%' AND slot IN (45, 48, 49)))
  AND (key, slot) NOT IN (VALUES ('forbes.back', 45));

-- A carteira/diária saiu da loja: o dinheiro agora mora na tela raiz
-- `ndscoin`. O DELETE por chave remove a linha de um banco já semeado, sem
-- depender do slot antigo.
DELETE FROM screen_items WHERE screen_id = 'shop' AND key = 'shop.wallet';

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('shop', 53, 'shop.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('forbes', 4, 'forbes.info', 'GOLD_BLOCK', '&6&lForbes',
     '["&7Quem tem mais NDSCoins","&7no servidor, do maior","&7para o menor.","","&7Seu saldo: &f{balance}"]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    -- "Voltar" goes to the PLACAR: the money ranking moved there, and a botão
    -- that returned to the loja would tell the player it still lives in the shop.
    ('forbes', 45, 'forbes.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para o placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('forbes', 53, 'forbes.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
-- DO UPDATE, not DO NOTHING: the wallet's lore CHANGED when the daily coin
-- became its click, and a database that already has the old row would keep
-- telling players to use a button that no longer exists. Icon overrides do not
-- live here (`ui_icons`), so overwriting these rows is safe.
ON CONFLICT (screen_id, slot) DO UPDATE
SET key = EXCLUDED.key, material = EXCLUDED.material, name = EXCLUDED.name,
    lore = EXCLUDED.lore, amount = EXCLUDED.amount, action = EXCLUDED.action;

-- Glass border of both screens: every slot outside the 36-slot list (9..44), the
-- header (4) and the buttons. Slot 48 is the shop's ex-Forbes button: the row
-- moved to the Placar, and the hole it left is filled with glass, not with a
-- second copy of the same door.

-- Glass of the chest, of the selling bench and of the price keypad.
--
-- The chest and the bench draw their own lists (36 slots in the middle rows) and
-- their own buttons, but the CORNERS and the gaps around the header would be
-- holes if the database did not fill them. The keypad is the extreme case: most
-- of its 54 slots are not keys, and a menu full of holes looks broken.


/* ------------------------------------------------- placar, extrato e caixa */

-- The scoreboard, the wallet statement and the inbox. Only what does NOT
-- depend on data is here: headers, buttons and the glass frame. Every list is
-- drawn by a renderer, because rows change per player and per second.
--
-- One rite for all six screens: they are all seed-owned, so the seed deletes
-- everything and inserts fresh. `inbox.read` sits at 49 where the filler glass
-- of the others is — the delete of the filler runs first, the same trick as the
-- Forbes' back.
DELETE FROM screen_items
WHERE screen_id IN ('ranks', 'rank_playtime', 'rank_mobs', 'rank_blocks',
                    'rank_items', 'rank_deaths', 'rank_distance', 'rank_pvp',
                    'rank_professions', 'rank_hearts', 'ledger', 'inbox');

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('ranks', 4, 'ranks.info', 'GOLD_BLOCK', '&6&lPlacar do servidor',
     '["&7Os recordes de quem joga:","&7tempo, mobs, blocos, mortes,","&7distância, PVP e profissão.","","&8Cada jogador atualiza a","&8própria linha ao abrir","&8o perfil."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('ranks', 10, 'ranks.playtime', 'CLOCK', '&e&lTempo jogado',
     '["&7Quem passou mais tempo com o","&7servidor aberto, do maior","&7para o menor.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_playtime"}'::jsonb),
    ('ranks', 12, 'ranks.mobs', 'IRON_SWORD', '&c&lMobs mortos',
     '["&7Quem derrubou mais mobs, do","&7maior para o menor.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_mobs"}'::jsonb),
    ('ranks', 13, 'ranks.blocks', 'DIAMOND_PICKAXE', '&b&lBlocos minerados',
     '["&7Quem minerou mais blocos, do","&7maior para o menor.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_blocks"}'::jsonb),
    ('ranks', 15, 'ranks.items', 'BREAD', '&6&lItens usados',
     '["&7Quem mais usou itens: comida,","&7poções, ferramentas.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_items"}'::jsonb),
    ('ranks', 16, 'ranks.deaths', 'SKELETON_SKULL', '&7&lMortes',
     '["&7Quem mais morreu, do maior","&7para o menor.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_deaths"}'::jsonb),
    ('ranks', 19, 'ranks.distance', 'LEATHER_BOOTS', '&a&lDistância andada',
     '["&7Quem andou mais longe, do","&7maior para o menor.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_distance"}'::jsonb),
    ('ranks', 21, 'ranks.pvp', 'NETHERITE_SWORD', '&d&lJogadores mortos',
     '["&7Quem derrubou mais jogadores","&7no PVP, do maior para o","&7menor.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_pvp"}'::jsonb),
    ('ranks', 23, 'ranks.professions', 'IRON_PICKAXE', '&b&lCarisma de profissão',
     '["&7Quem subiu mais alto na","&7profissão, com nível e carisma.","","&8É aqui que se vê a","&8profissão de cada jogador.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_professions"}'::jsonb),
    -- O eixo dos corações: a posse é uma tabela, não um retrato de perfil, então
    -- a linha de quem está offline também vale.
    ('ranks', 24, 'ranks.hearts', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Quem junta mais corações, do","&7maior para o menor.","","&8A posse vem do plugin e","&8vale para quem está offline.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_hearts"}'::jsonb),
    -- The money ranking left the shop and moved in here: the Placar is where a
    -- player looks for records, and the wallet is one more record.
    ('ranks', 25, 'ranks.forbes', 'GOLD_INGOT', '&6&lRanking de NDSCoins',
     '["&7Quem tem mais NDSCoins no","&7servidor, do maior para o","&7menor.","","&eClique para ver o Forbes."]'::jsonb, 1,
     '{"type":"open","screen":"forbes"}'::jsonb),
    ('ranks', 45, 'ranks.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu principal."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('ranks', 53, 'ranks.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('rank_playtime', 4, 'rank_playtime.info', 'CLOCK', '&e&lTempo jogado',
     '["&7Quem passou mais tempo com o","&7servidor aberto.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_mobs', 4, 'rank_mobs.info', 'IRON_SWORD', '&c&lMobs mortos',
     '["&7Quem derrubou mais mobs.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_blocks', 4, 'rank_blocks.info', 'DIAMOND_PICKAXE', '&b&lBlocos minerados',
     '["&7Quem minerou mais blocos.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_items', 4, 'rank_items.info', 'BREAD', '&6&lItens usados',
     '["&7Quem mais usou itens.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_deaths', 4, 'rank_deaths.info', 'SKELETON_SKULL', '&7&lMortes',
     '["&7Quem mais morreu.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_distance', 4, 'rank_distance.info', 'LEATHER_BOOTS', '&a&lDistância andada',
     '["&7Quem andou mais longe, em","&7metros e quilômetros.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_pvp', 4, 'rank_pvp.info', 'NETHERITE_SWORD', '&d&lJogadores mortos',
     '["&7Quem derrubou mais jogadores","&7no PVP.","","&8A linha de cada jogador é","&8a do último perfil que","&8ele abriu."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_professions', 4, 'rank_professions.info', 'IRON_PICKAXE', '&b&lCarisma de profissão',
     '["&7Quem escolheu o quê e em que","&7nível está, do maior para o","&7menor.","","&8Lido do banco do plugin: vale","&8para quem está offline."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_hearts', 4, 'rank_hearts.info', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Quem tem mais corações, do","&7maior para o menor.","","&8Lido da posse que o plugin","&8espelha: vale para quem está","&8offline. Quem está online","&8mostra ativos, selados e o","&8bônus de vida."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_playtime', 45, 'rank_playtime.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_mobs', 45, 'rank_mobs.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_blocks', 45, 'rank_blocks.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_items', 45, 'rank_items.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_deaths', 45, 'rank_deaths.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_distance', 45, 'rank_distance.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_pvp', 45, 'rank_pvp.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_professions', 45, 'rank_professions.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_hearts', 45, 'rank_hearts.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_playtime', 53, 'rank_playtime.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_mobs', 53, 'rank_mobs.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_blocks', 53, 'rank_blocks.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_items', 53, 'rank_items.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_deaths', 53, 'rank_deaths.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_distance', 53, 'rank_distance.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_pvp', 53, 'rank_pvp.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_professions', 53, 'rank_professions.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('rank_hearts', 53, 'rank_hearts.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('ledger', 4, 'ledger.info', 'BOOK', '&6&lExtrato da carteira',
     '["&7Compras, vendas e resgates,","&7do mais novo para o mais","&7antigo.","","&8Lido das mesmas tabelas que","&8guardam o dinheiro."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('ledger', 45, 'ledger.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao seu perfil."]'::jsonb, 1,
     '{"type":"open","screen":"profile"}'::jsonb),
    ('ledger', 53, 'ledger.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('inbox', 4, 'inbox.info', 'BELL', '&e&lCaixa de entrada',
     '["&7Novidades desde a sua última","&7visita: vendas e enquetes","&7encerradas.","","&7Marque como lidas para","&7limpar o aviso da home."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('inbox', 45, 'inbox.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às notificações."]'::jsonb, 1,
     '{"type":"open","screen":"notifications"}'::jsonb),
    ('inbox', 49, 'inbox.read', 'LIME_DYE', '&a&lMarcar como lidas',
     '["&7Tira o aviso da home: tudo","&7que está aqui fica marcado","&7como visto.","","&8O histórico completo fica","&8no extrato do perfil."]'::jsonb, 1,
     '{"type":"inbox_read_all"}'::jsonb),
    ('inbox', 53, 'inbox.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Glass frame of the list screens: every slot outside the 36-slot list (9..44),
-- the header (4) and the controls. The inbox keeps 49 free: "Marcar como
-- lidas" sits there.


/* ------------------------------------------------------------ profissões */

-- As telas de profissão. Só o esqueleto: cabeçalho, navegação e o vidro.
-- As LINHAS (a sua ficha, as quinze profissões, a trilha, o comparador) são
-- desenhadas pelo renderer a partir do retrato que o plugin manda no pedido.
--
-- A lista "profissão de cada jogador" saiu daqui: ela virou o eixo
-- `rank_professions` do Placar. As telas antigas (a sub e a lista velha) são
-- APAGADAS, não só ignoradas — um banco de antes do deploy ainda as teria, e
-- uma tela órfã ainda responde a um id antigo.
DELETE FROM screen_items
WHERE screen_id IN ('professions', 'professions_choose', 'professions_change',
                    'professions_sub', 'professions_ranking', 'professions_trail',
                    'professions_compare');
DELETE FROM screens WHERE id IN ('professions_ranking', 'professions_sub');

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('professions', 4, 'professions.info', 'IRON_PICKAXE', '&b&lProfissões',
     '["&7Níveis 10, 15 e 25 abrem uma","&7habilidade que fica para sempre.","","&8Nível, carisma e trilha moram","&8no plugin NDSProfessions."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('professions', 45, 'professions.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('professions', 53, 'professions.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('professions_choose', 4, 'professions_choose.info', 'EMERALD', '&a&lEscolher profissão',
     '["&7Quinze profissões. Cada uma sobe","&7de nível com um tipo de trabalho","&7e abre três habilidades.","","&8A escolha vale na hora."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('professions_choose', 45, 'professions_choose.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às suas profissões."]'::jsonb, 1,
     '{"type":"open","screen":"professions"}'::jsonb),
    ('professions_choose', 53, 'professions_choose.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('professions_change', 4, 'professions_change.info', 'REDSTONE_TORCH', '&c&lTrocar de profissão',
     '["&cTrocar apaga o progresso da","&cprofissão atual: nível e carisma.","","&7Você confirma digitando no","&7chat antes de qualquer coisa."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('professions_change', 45, 'professions_change.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta sem trocar nada."]'::jsonb, 1,
     '{"type":"open","screen":"professions"}'::jsonb),
    ('professions_change', 53, 'professions_change.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- A trilha de UMA profissão. O slug (`professions_trail:minerador`) diz
    -- qual; os três nós, os níveis e as descrições vêm do plugin no pedido.
    ('professions_trail', 4, 'professions_trail.info', 'EXPERIENCE_BOTTLE',
     '&b&lTrilha de habilidades',
     '["&7As habilidades abrem nos níveis","&710, 15 e 25 e ficam para sempre.","","&8Os nós vêm do plugin:","&8NDSProfessions."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('professions_trail', 45, 'professions_trail.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às suas profissões."]'::jsonb, 1,
     '{"type":"open","screen":"professions"}'::jsonb),
    ('professions_trail', 53, 'professions_trail.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- O comparador de dois jogadores. O slug traz os dois nomes
    -- (`professions_compare:ana:bruno`) e o plugin manda o ranking.
    ('professions_compare', 4, 'professions_compare.info', 'COMPARATOR',
     '&b&lComparar jogadores',
     '["&7Duas fichas lado a lado:","&7profissão, nível e habilidades.","","&8Escolha na lista de","&8quem tem profissão."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('professions_compare', 45, 'professions_compare.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às suas profissões."]'::jsonb, 1,
     '{"type":"open","screen":"professions"}'::jsonb),
    ('professions_compare', 53, 'professions_compare.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO UPDATE
SET key = EXCLUDED.key, material = EXCLUDED.material, name = EXCLUDED.name,
    lore = EXCLUDED.lore, amount = EXCLUDED.amount, action = EXCLUDED.action;

-- Vidro: tudo fora da faixa de lista (9..44), o cabeçalho (4) e os dois botões.

-- A loja da prefeitura saiu do servidor, e com ela o catálogo que morava aqui
-- (`special_shop_items`). A tela `shop_special` e o seed do catálogo foram
-- apagados: o que substituiu o item comprado por nível é a HABILIDADE que o
-- nível abre, e essa vive no plugin, não numa tabela.

-- Banner designs are part of the item contract, not just the material. The
-- updates are idempotent and cover static controls in every seeded screen.
UPDATE screen_items
SET banner_patterns = jsonb_build_array(
    jsonb_build_object('pattern', 'rhombus', 'color', 'white'),
    jsonb_build_object('pattern', 'half_vertical_right', 'color', 'black'),
    jsonb_build_object('pattern', 'border', 'color', 'black'))
WHERE key LIKE '%.back';

UPDATE screen_items
SET banner_patterns = jsonb_build_array(
    jsonb_build_object('pattern', 'cross', 'color', 'red'),
    jsonb_build_object('pattern', 'border', 'color', 'black'))
WHERE key LIKE '%.close';

-- One rite for the whole 54-slot grid: any slot a screen does not use becomes
-- glass. Before this, every screen carried its own hand-written list of filler
-- slots, and adding a button meant editing that list — which is how a screen
-- ended up with a hole in a corner nobody noticed.
--
-- It runs LAST, so nothing it fills can hide a real row: the conflict is on the
-- slot, and the real row already owns it. Renderers draw their own items OVER
-- the glass (`MergeBySlot`), so a dynamic list still lands in a slot that was
-- glass a moment ago.
--
-- The v2 screens are EXCLUDED: on Java they are skinned by the resource pack,
-- which already draws a card in every slot. Grey panes on top of that art are
-- noise, and the menu is supposed to breathe (a site layout, not a packed
-- chest). On Bedrock the same rows become a native form, where decorations do
-- not exist at all.
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
SELECT s.id, g.slot, s.id || '.glass.' || g.slot, 'GRAY_STAINED_GLASS_PANE', ' ', '[]'::jsonb, 1,
       '{"type":"noop"}'::jsonb
FROM screens s, generate_series(0, 53) AS g(slot)
WHERE s.size = 54
  AND s.id NOT IN ('nds', 'nds_canary', 'nds_shop', 'ndsa', 'admin_professions',
                   'hearts', 'hearts_catalog', 'hearts_transfer', 'hearts_admin', 'pix',
                   'ndscoin', 'contracts')
ON CONFLICT (screen_id, slot) DO NOTHING;

/* ---------------------------------------------------------------- guildas */

-- As guildas são um módulo de primeiro nível: a moldura e os botões fixos
-- vivem aqui; a lista, os membros, o chat e o placar são desenhados pelo
-- renderer (um por espectador). O DELETE por tela garante que uma mudança de
-- layout chegue a um banco já semeado — o INSERT sozinho não move linha.
DELETE FROM screen_items
WHERE screen_id IN ('guilds', 'guild', 'guild_members', 'guild_invites', 'tags',
                    'tag_colors',
                    'guild_invite_pick', 'guild_coleader_pick', 'guild_kick_confirm',
                    'admin_guilds', 'admin_guild', 'admin_guild_members',
                    'rank_guilds',
                    'rank_guild_playtime', 'rank_guild_mobs', 'rank_guild_blocks',
                    'rank_guild_items', 'rank_guild_deaths', 'rank_guild_distance',
                    'rank_guild_pvp', 'rank_guild_professions',
                    'rank_guild_hearts', 'rank_guild_forbes');

-- As portas de guildas em telas que já existem viajam por chave + slot errado:
-- um banco semeado antes deste módulo não tem a linha, e um banco semeado numa
-- versão anterior a mantém no slot antigo.
DELETE FROM screen_items
WHERE screen_id = 'ranks' AND key = 'ranks.guilds' AND slot <> 31;
DELETE FROM screen_items
WHERE screen_id = 'profile' AND key = 'profile.tags' AND slot <> 31;

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    -- O hub do jogador: as guildas DELE. Os botões Criar/Convites/Tags são
    -- derivados pelo renderer; aqui só a saída.
    ('guilds', 45, 'guilds.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('guilds', 53, 'guilds.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('guild', 45, 'guild.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às suas guildas."]'::jsonb, 1,
     '{"type":"open","screen":"guilds"}'::jsonb),
    ('guild', 53, 'guild.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('guild_members', 45, 'guild_members.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a guilda."]'::jsonb, 1,
     '{"type":"open","screen":"guild"}'::jsonb),
    ('guild_members', 53, 'guild_members.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    -- Os seletores carregam a guilda no slug; o "Voltar" real é montado pelo
    -- ResolveKey do módulo, que tem o slug à mão (o seed não guarda id).
    ('guild_invite_pick', 45, 'guild_invite_pick.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a guilda."]'::jsonb, 1,
     '{"type":"open","screen":"guild"}'::jsonb),
    ('guild_invite_pick', 53, 'guild_invite_pick.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('guild_coleader_pick', 45, 'guild_coleader_pick.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a guilda."]'::jsonb, 1,
     '{"type":"open","screen":"guild"}'::jsonb),
    ('guild_coleader_pick', 53, 'guild_coleader_pick.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('guild_kick_confirm', 45, 'guild_kick_confirm.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta sem expulsar."]'::jsonb, 1,
     '{"type":"open","screen":"guild_members"}'::jsonb),
    ('guild_kick_confirm', 53, 'guild_kick_confirm.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('guild_invites', 45, 'guild_invites.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às suas guildas."]'::jsonb, 1,
     '{"type":"open","screen":"guilds"}'::jsonb),
    ('guild_invites', 53, 'guild_invites.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('tags', 45, 'tags.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao seu perfil."]'::jsonb, 1,
     '{"type":"open","screen":"profile"}'::jsonb),
    ('tags', 53, 'tags.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('tag_colors', 45, 'tag_colors.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para as suas tags."]'::jsonb, 1,
     '{"type":"open","screen":"tags"}'::jsonb),
    ('tag_colors', 53, 'tag_colors.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('admin_guilds', 45, 'admin_guilds.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('admin_guilds', 53, 'admin_guilds.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('admin_guild', 45, 'admin_guild.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à lista de guildas."]'::jsonb, 1,
     '{"type":"open","screen":"admin_guilds"}'::jsonb),
    ('admin_guild', 53, 'admin_guild.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    -- O "Voltar" do admin usa a MESMA chave da lista do jogador: o handler do
    -- módulo lê o prefixo da tela e devolve ao painel do admin.
    ('admin_guild_members', 45, 'guild_members.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta para a guilda."]'::jsonb, 1,
     '{"type":"open","screen":"admin_guild"}'::jsonb),
    ('admin_guild_members', 53, 'guild_members.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    -- O hub do placar por guilda: um botão por eixo, no mesmo tom do placar
    -- individual.
    ('rank_guilds', 4, 'rank_guilds.info', 'SHIELD', '&6&lPlacar de guildas',
     '["&7A soma dos membros de cada","&7guilda, por eixo.","","&8Os números são do último","&8retrato de cada membro."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('rank_guilds', 10, 'rank_guilds.playtime', 'CLOCK', '&e&lTempo jogado',
     '["&7Quem somou mais tempo.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_playtime"}'::jsonb),
    ('rank_guilds', 11, 'rank_guilds.mobs', 'IRON_SWORD', '&c&lMobs mortos',
     '["&7Quem somou mais mobs.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_mobs"}'::jsonb),
    ('rank_guilds', 12, 'rank_guilds.blocks', 'DIAMOND_PICKAXE', '&b&lBlocos minerados',
     '["&7Quem somou mais blocos.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_blocks"}'::jsonb),
    ('rank_guilds', 13, 'rank_guilds.items', 'BREAD', '&6&lItens usados',
     '["&7Quem somou mais itens.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_items"}'::jsonb),
    ('rank_guilds', 14, 'rank_guilds.deaths', 'SKELETON_SKULL', '&7&lMortes',
     '["&7Quem somou mais mortes.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_deaths"}'::jsonb),
    ('rank_guilds', 15, 'rank_guilds.distance', 'LEATHER_BOOTS', '&a&lDistância andada',
     '["&7Quem somou mais distância.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_distance"}'::jsonb),
    ('rank_guilds', 16, 'rank_guilds.pvp', 'NETHERITE_SWORD', '&d&lJogadores mortos',
     '["&7Quem somou mais PVP.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_pvp"}'::jsonb),
    -- Os eixos que faltavam: profissão, corações e dinheiro. A fileira de baixo
    -- alinha com a de cima para o hub continuar lendo como tabela.
    ('rank_guilds', 19, 'rank_guilds.professions', 'IRON_PICKAXE', '&b&lCarisma de profissão',
     '["&7A soma dos níveis de","&7profissão dos membros.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_professions"}'::jsonb),
    ('rank_guilds', 20, 'rank_guilds.hearts', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Quem junta mais corações,","&7somando a guilda.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_hearts"}'::jsonb),
    ('rank_guilds', 21, 'rank_guilds.forbes', 'GOLD_INGOT', '&6&lRanking de NDSCoins',
     '["&7O Forbes somado por guilda:","&7o dinheiro de todos os","&7membros.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guild_forbes"}'::jsonb),
    ('rank_guilds', 45, 'rank_guilds.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('rank_guilds', 53, 'rank_guilds.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    -- Cada eixo: o cabeçalho (slot 4), a saída para o hub e o fechar. As linhas
    -- e o botão "Ver por pessoa" são desenhados pelo renderer.
    ('rank_guild_playtime', 4, 'rank_guild_playtime.info', 'CLOCK', '&e&lTempo por guilda',
     '["&7A soma do tempo jogado de","&7cada guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_playtime', 45, 'rank_guild_playtime.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_playtime', 53, 'rank_guild_playtime.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_mobs', 4, 'rank_guild_mobs.info', 'IRON_SWORD', '&c&lMobs por guilda',
     '["&7A soma de mobs de cada","&7guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_mobs', 45, 'rank_guild_mobs.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_mobs', 53, 'rank_guild_mobs.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_blocks', 4, 'rank_guild_blocks.info', 'DIAMOND_PICKAXE', '&b&lBlocos por guilda',
     '["&7A soma de blocos de cada","&7guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_blocks', 45, 'rank_guild_blocks.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_blocks', 53, 'rank_guild_blocks.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_items', 4, 'rank_guild_items.info', 'BREAD', '&6&lItens por guilda',
     '["&7A soma de itens usados de","&7cada guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_items', 45, 'rank_guild_items.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_items', 53, 'rank_guild_items.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_deaths', 4, 'rank_guild_deaths.info', 'SKELETON_SKULL', '&7&lMortes por guilda',
     '["&7A soma de mortes de cada","&7guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_deaths', 45, 'rank_guild_deaths.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_deaths', 53, 'rank_guild_deaths.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_distance', 4, 'rank_guild_distance.info', 'LEATHER_BOOTS', '&a&lDistância por guilda',
     '["&7A soma da distância de cada","&7guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_distance', 45, 'rank_guild_distance.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_distance', 53, 'rank_guild_distance.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_pvp', 4, 'rank_guild_pvp.info', 'NETHERITE_SWORD', '&d&lPVP por guilda',
     '["&7A soma de jogadores mortos","&7de cada guilda.","","&8A linha de cada membro é","&8a do último perfil aberto."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_pvp', 45, 'rank_guild_pvp.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_pvp', 53, 'rank_guild_pvp.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_professions', 4, 'rank_guild_professions.info', 'IRON_PICKAXE', '&b&lCarisma por guilda',
     '["&7A soma dos níveis de","&7profissão dos membros.","","&8O nível vem do plugin de","&8profissões a cada clique."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_professions', 45, 'rank_guild_professions.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_professions', 53, 'rank_guild_professions.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_hearts', 4, 'rank_guild_hearts.info', 'HEART_OF_THE_SEA', '&d&lCorações por guilda',
     '["&7A soma dos corações dos","&7membros de cada guilda.","","&8A posse vem do plugin e","&8vale para quem está offline."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_hearts', 45, 'rank_guild_hearts.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_hearts', 53, 'rank_guild_hearts.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    ('rank_guild_forbes', 4, 'rank_guild_forbes.info', 'GOLD_INGOT', '&6&lNDSCoins por guilda',
     '["&7A soma das carteiras dos","&7membros de cada guilda.","","&8O dinheiro é lido da","&8tabela de carteiras."]'::jsonb, 1, '{"type":"noop"}'::jsonb),
    ('rank_guild_forbes', 45, 'rank_guild_forbes.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao placar de guildas."]'::jsonb, 1, '{"type":"open","screen":"rank_guilds"}'::jsonb),
    ('rank_guild_forbes', 53, 'rank_guild_forbes.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1, '{"type":"close"}'::jsonb),

    -- A porta do placar individual para o de guildas, sozinha na fileira de
    -- baixo e centralizada: é uma TROCA de visão (guilda/pessoa), não mais um
    -- eixo da mesma grade.
    ('ranks', 31, 'ranks.guilds', 'SHIELD', '&e&lPor guilda',
     '["&7O placar somado por guilda:","&7mortes, tempo, blocos e mais.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"rank_guilds"}'::jsonb),

    -- A escolha da tag no perfil, também centralizada na fileira de baixo: as
    -- oito categorias ocupam as duas fileiras de cima.
    ('profile', 31, 'profile.tags', 'NAME_TAG', '&b&lTags',
     '["&7Escolha a tag que aparece","&7no seu perfil, entre as das","&7suas guildas e as do admin.","","&eClique para escolher."]'::jsonb, 1,
     '{"type":"open","screen":"tags"}'::jsonb)
ON CONFLICT (screen_id, slot) DO UPDATE
SET key = EXCLUDED.key, material = EXCLUDED.material, name = EXCLUDED.name,
    lore = EXCLUDED.lore, amount = EXCLUDED.amount, action = EXCLUDED.action;

/* ------------------------------------------------------------------ v2 --- */

-- A casa é a v2. Todo "Voltar"/"Menu principal" que ainda apontava para `main`
-- passa a apontar para `nds`, inclusive em bancos que já rodaram o seed: os
-- blocos acima usam `ON CONFLICT DO NOTHING` (as linhas pertencem ao banco), e
-- um INSERT novo não moveria uma linha existente. O UPDATE é o que faz a troca
-- de casa chegar sem apagar o ajuste de ninguém — e é idempotente.
UPDATE screen_items
SET action = '{"type":"open","screen":"nds"}'::jsonb
WHERE action = '{"type":"open","screen":"main"}'::jsonb;

-- A casa antiga ('main') não existe mais. O DROP é o que remove a tela de um
-- banco já semeado: `screen_items` cai junto (ON DELETE CASCADE), e o histórico
-- de ajustes do admin naquela tela não tem mais para onde voltar.
DELETE FROM screens WHERE id = 'main';

-- O botão "Voltar" do Pix agora leva à NDSCoin (é de lá que ele abre). O
-- INSERT acima é DO NOTHING: num banco já semeado a linha antiga continua
-- apontando para a home, então o UPDATE é o que move o destino.
UPDATE screen_items
SET action = '{"type":"open","screen":"ndscoin"}'::jsonb,
    lore   = '["&7Volta à NDSCoin."]'::jsonb
WHERE key = 'pix.back';

-- A porta v2 virou `nds` e a central virou `ndsa`. Num banco que rodou o seed
-- antigo, as ações gravadas ainda apontam para os ids velhos: o DELETE da tela
-- não conserta o destino do botão, então o UPDATE reescreve o destino ANTES de
-- a tela sumir. `jsonb_set` mexe no campo, não no texto: o espaçamento do
-- `jsonb::text` não é contrato.
UPDATE screen_items
SET action = jsonb_set(action, '{screen}', to_jsonb(
        CASE action->>'screen'
            WHEN 'ndsv2_shop' THEN 'nds_shop'
            WHEN 'ndsv2a'     THEN 'ndsa'
            WHEN 'ndsv2'      THEN 'nds'
        END))
WHERE action->>'screen' IN ('ndsv2_shop', 'ndsv2a', 'ndsv2');

DELETE FROM screens WHERE id IN ('ndsv2', 'ndsv2_shop', 'ndsv2a');

-- Os dois botões de corações nasceram como `noop`/interceptados no jar. Agora a
-- coleção é uma tela da API: o UPDATE alcança o banco que já tem as linhas.
UPDATE screen_items
SET action = '{"type":"open","screen":"hearts"}'::jsonb
WHERE key = 'main.hearts' AND action = '{"type":"noop"}'::jsonb;
UPDATE screen_items
SET action = '{"type":"open","screen":"hearts_admin"}'::jsonb
WHERE key = 'admin.hearts';

-- O menu v2: as MESMAS tabelas, os MESMOS itens e o MESMO /v1/click — a única
-- diferença é a superfície. No Bedrock o plugin desenha um formulário nativo
-- (Floodgate/Cumulus); no Java é o mesmo baú de 54 slots, agora com a skin do
-- resource pack (`gui-pack/`, o glyph de 176x222 no título). O slot 4 é o
-- CABEÇALHO (nome = subtítulo, lore = texto); todo outro item vira botão, em
-- ordem de slot.
--
-- ## O layout é o desenho
--
-- Um baú não desenha texto, então não existem títulos de seção: o que separa
-- os grupos é o ESPAÇO. São duas fileiras, 3 e 4, cada uma com CINCO colunas
-- (3..7): em cima a CONTA (perfil, placar, guildas, corações, profissões);
-- embaixo o SERVIDOR (enquetes, loja, NDSCoin, baú, notificações). O Voice
-- Mobile ocupa uma linha própria, centralizado no slot 40. As fileiras 1 e 2 e
-- as colunas 1, 2, 8 e 9 ficam vazias: a arte já desenha o card, e o menu
-- respira como uma página.
--
-- ## Por que DO NOTHING e não DO UPDATE
--
-- Estas linhas nascem aqui e depois pertencem ao BANCO: a ideia do v2 é poder
-- ajustar texto, ícone e destino com um UPDATE, e o próximo `/nds` já mostra
-- o novo. Um seed que sobrescreve a cada boot apagaria exatamente essa edição.
-- Para corrigir o layout no código, mude o slot e reinicie: o DELETE por
-- chave + slot errado (abaixo) move a linha e o INSERT a recria no lugar.
INSERT INTO screens (id, title, size, renderer, config) VALUES
    ('nds', '&6☀ &e&lNascer do Sol &8› &fMenu', 54, 'static', '{}'::jsonb),
    ('nds_shop', '&6&lLoja &8› &fMenu', 54, 'static', '{}'::jsonb),
    ('ndsa', '&c&lCentral do admin &8› &fMenu', 54, 'static', '{}'::jsonb),
    -- O feed das notificações recentes, desenhado pelo renderer no mesmo
    -- espaço das outras listas de quatro fileiras; a tela é só leitura.
    ('notifications', '&e&lNotificações', 54, 'notifications',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb),
    -- Os avisos do admin: uma tela estática, porque os dois botões não mudam.
    ('admin_notices', '&c&lAvisos &8› &c&lCentral', 54, 'static', '{}'::jsonb),
    -- O seletor de CABEÇA do "Avisar jogador": o nome digitado saiu do caminho
    -- principal e ficou no botão "Digitar nome" (alvo offline não tem cabeça).
    ('notice_pick', '&a&lAvisar jogador &8› &c&lAvisos', 54, 'notice_pick', '{}'::jsonb),
    ('admin_professions', '&c&lProfissões &8› &c&lAdmin', 54, 'admin_professions',
     '{}'::jsonb),
    -- O seletor de CABEÇA do dar/tirar XP: o verbo viaja no slug (`give`/`take`).
    ('admin_professions_pick', '&b&lDar XP &8› &c&lProfissões', 54, 'admin_professions_pick',
     '{}'::jsonb),
    -- A coleção v2: o catálogo vem do NDSHearts no payload; o seed garante a
    -- moldura (Voltar/Como usar/Fechar). Doar abre `hearts_transfer:<kind>`.
    ('hearts', '&d&lCorações', 54, 'hearts', '{}'::jsonb),
    -- O censo: uma carta por coração com dono, chance e habilidade. Renderiza
    -- do retrato do plugin, como a coleção; o seed garante só a moldura.
    ('hearts_catalog', '&d&lCorações &8› &fQuem tem', 54, 'hearts_catalog', '{}'::jsonb),
    ('hearts_transfer', '&d&lCorações &8› &fDoar', 54, 'hearts_transfer',
     '{}'::jsonb),
    -- O lado do staff: lista de jogadores e, no slug, a grade de um deles.
    ('hearts_admin', '&c&lCorações &8› &c&lAdmin', 54, 'hearts_admin',
     '{}'::jsonb),
    -- O Pix: o elenco online vem no retrato do clique, como nos corações; o
    -- saldo e o crédito são lidos do Postgres pelo módulo.
    ('pix', '&a&lPix &8› &fNDSCoins', 54, 'pix', '{}'::jsonb),
    -- A raiz da NDSCoin: saldo, a porta do Pix e as cinco missões do dia. O
    -- bônus de primeiro acesso também é creditado por trás desta tela.
    ('ndscoin', '&6&lNDSCoin', 54, 'ndscoin', '{}'::jsonb),
    -- Os contratos diários do vilarejo. Sem porta no /nds: a única entrada é o
    -- NPC aldeão do mundo, que abre esta tela pelo id.
    ('contracts', '&6&lContratos do vilarejo', 54, 'contracts', '{}'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- Os ids dos botões da casa são a IDENTIDADE deles no catálogo de ícones e no
-- badge da caixa de entrada: `main.profile`, `main.inbox`... Uma versão anterior
-- deste seed gravou `nds.*` nos mesmos slots. O DELETE (por chave, nunca por
-- slot) libera a vaga antes do INSERT; sem ele, a PK (screen_id, slot) faria o
-- `DO NOTHING` manter a chave velha e o editor de ícones apontaria para o nada.
DELETE FROM screen_items
WHERE screen_id = 'nds'
  AND key IN ('nds.profile', 'nds.polls', 'nds.shop', 'nds.mine',
              'nds.storage', 'nds.professions', 'nds.ranks');

-- "Minha loja" saiu da home (a prateleira própria agora só abre por dentro da
-- Loja). O Pix também: ele tem uma porta só, dentro da NDSCoin, CENTRADA na
-- fileira de cima — a mesma coluna do centro das missões (31). Sem guildas e
-- profissões, a home ficou com 21,22,23 em cima e 29,30,31,32,33 embaixo,
-- ambas as fileiras centradas na coluna do meio; o sino fecha a fileira de
-- baixo, na coluna 7, e a coluna 8 fica vazia. Pets ocupa o slot 41 ao lado do
-- Voice Mobile, abrindo o álbum em modo gerenciamento (`pets:@nds`).
--
-- Num banco já semeado as linhas estão nos slots antigos — o DELETE por chave +
-- slot errado libera a vaga sem apagar o texto de quem já está na coluna certa.
DELETE FROM screen_items
WHERE screen_id = 'nds'
  AND key = 'shop.mine';
-- A porta do Pix na home não existe mais: o DELETE por chave alcança o banco
-- que já foi semeado com ela no slot 22 (o slot fica vazio, sem vidro, porque
-- a home é uma tela v2 e o filler genérico não a desenha).
DELETE FROM screen_items
WHERE screen_id = 'nds'
  AND key = 'main.pix';
-- Guildas e profissões agora têm porta só nos aldeões das cabanas: nenhuma das
-- duas aparece no /nds, nem num banco que já foi semeado com elas.
DELETE FROM screen_items
WHERE screen_id = 'nds'
  AND key IN ('main.guilds', 'main.professions');
-- Pets volta à home como a porta do gerenciamento: abre o álbum no modo /nds
-- (`pets:@nds`), onde não há botão de compra. A loja continua exclusiva do
-- aldeão no spawn. O DELETE por chave reescreve a ação de um banco antigo
-- (que ainda apontava para o álbum com loja) e libera a vaga 41.
DELETE FROM screen_items
WHERE screen_id = 'nds' AND key = 'main.pets';
-- A porta da NDSCoin saiu da coluna da esquerda (20) para o centro (22), na
-- coluna das missões. O DELETE por chave + slot errado move a linha existente.
DELETE FROM screen_items
WHERE screen_id = 'ndscoin'
  AND key = 'ndscoin.pix'
  AND slot <> 22;
DELETE FROM screen_items
WHERE screen_id = 'nds'
  AND (
       (key = 'main.profile'     AND slot <> 21)
    OR (key = 'main.ranks'       AND slot <> 22)
    OR (key = 'main.hearts'      AND slot <> 23)
    OR (key = 'main.polls'       AND slot <> 29)
    OR (key = 'main.shop'        AND slot <> 30)
    OR (key = 'main.storage'     AND slot <> 32)
    OR (key = 'main.ndscoin'     AND slot <> 31)
    OR (key = 'main.notifications' AND slot <> 33)
    OR (key = 'main.voice'       AND slot <> 40)
    OR (key = 'main.pets'        AND slot <> 41)
  );
-- A caixa de entrada não tem mais porta própria na home: ela mora DENTRO da
-- tela de notificações. O DELETE por chave remove a linha de um banco já
-- semeado; sem ele, a home antiga continuaria com dois sinos (33 e 25).
DELETE FROM screen_items
WHERE screen_id = 'nds' AND key = 'main.inbox';
-- A porta das guildas na central do admin, pelo mesmo motivo: é uma linha v2,
-- então o seed move a existente e nunca sobrescreve o que o admin editou.
DELETE FROM screen_items
WHERE screen_id = 'ndsa' AND key = 'ndsa.guilds' AND slot <> 32;

-- A chave do botão "Minha Loja" da loja é `shop.mine`, a MESMA do catálogo de
-- ícones (ela nasceu como atalho da home e agora tema este botão). O DELETE
-- dispensa as duas chaves num banco já semeado; sem ele a vaga 20 ficaria com
-- as duas linhas, ou com a versão antiga em CHEST que o DO NOTHING não troca.
DELETE FROM screen_items
WHERE screen_id = 'nds_shop' AND key IN ('nds_shop.mine', 'shop.mine');

-- O seletor de cabeça do dar/tirar XP nasce depois do vidro genérico: num banco
-- já semeado o vidro ocuparia 20/45/53 e o `DO NOTHING` descartaria a moldura
-- de verdade. Vidro não carrega estado; o DELETE por tela devolve as vagas.
DELETE FROM screen_items WHERE screen_id = 'admin_professions_pick';

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    -- Cabeçalho e módulos da porta do jogador.
    ('nds', 4, 'nds.info', 'PAPER', '&f&lMenu do servidor',
     '["&7Tudo do Nascer do Sol em um lugar só.","&7Escolha uma opção abaixo."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('nds', 22, 'main.ranks', 'GOLD_BLOCK', '&6&lPlacar',
     '["&7Os recordes do servidor: tempo,","&7mobs, blocos, NDSCoins e profissão.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('nds', 21, 'main.profile', 'PLAYER_HEAD', '&f&lMeu Perfil',
     '["&7Jogador: &f{player}","","&7Seus números, sua profissão","&7e sua evolução.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"profile"}'::jsonb),
    -- O Pix: uma transferência de NDSCoins entre jogadores. A porta mora na
    -- tela raiz da NDSCoin, centrada na fileira de cima — a home não tem mais
    -- um atalho, para o jogador não ver o mesmo botão em dois lugares.
    ('nds', 29, 'main.polls', 'EMERALD', '&a&lEnquetes',
     '["&7As perguntas do servidor e","&7o resultado de cada uma.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"polls"}'::jsonb),
    ('nds', 30, 'main.shop', 'CHEST', '&6&lLoja',
     '["&7Compre e venda com outros","&7jogadores usando NDSCoins.","","&eClique para entrar."]'::jsonb, 1,
     '{"type":"open","screen":"nds_shop"}'::jsonb),
    ('nds', 32, 'main.storage', 'ENDER_CHEST', '&d&lBaú Virtual',
     '["&7Seu baú pessoal, acessível","&7de qualquer lugar.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"storage"}'::jsonb),
    -- A coleção agora é uma TELA da API (o plugin manda o catálogo e a posse no
    -- payload); o módulo `hearts` esconde a linha enquanto estiver desligado.
    ('nds', 23, 'main.hearts', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Sua coleção de corações.","&7Colete e ganhe vida e","&7habilidades. PvP não rouba.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"hearts"}'::jsonb),
    ('nds', 53, 'nds.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    -- A NDSCoin tem uma raiz própria, no centro da fileira de baixo: o saldo,
    -- a porta do Pix e as cinco missões diárias. A loja não mostra mais a
    -- carteira.
    ('nds', 31, 'main.ndscoin', 'GOLD_INGOT', '&6&lNDSCoin',
     '["&7Seu saldo e as missões","&7do dia em um lugar só.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"ndscoin"}'::jsonb),
    -- A porta das notificações fecha a fileira de baixo, na coluna 7: ali o
    -- jogador vê as notificações recentes, e a caixa de entrada mora LÁ
    -- DENTRO. Um sino só na home. O módulo esconde esta linha desligado e
    -- desenha o badge nela.
    ('nds', 33, 'main.notifications', 'BELL', '&e&lNotificações',
     '["&7O que chega para você:","&7avisos na tela e a caixa","&7de entrada.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"notifications"}'::jsonb),
    -- O Voice Mobile fecha a home numa fileira única, centralizada: o jogador
    -- sem mod no celular entra aqui e a tela devolve os comandos do /dvc
    -- (iniciar, parar, listar e entrar em grupos). O módulo `voice` esconde a
    -- linha quando desligado, sem apagar nada.
    ('nds', 40, 'main.voice', 'NOTE_BLOCK', '&b&lVoice Mobile',
     '["&7Fale e ouça no celular pela","&7ponte do Discord. Inicie, pare","&7e entre em grupos de voz.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"voice"}'::jsonb),
    -- Pets na home abre o álbum em modo gerenciamento: troca, ativa e renomeia
    -- os pets que o jogador já tem, sem porta para comprar. A compra fica no
    -- aldeão de Pets no spawn.
    ('nds', 41, 'main.pets', 'BONE', '&a&lPets',
     '["&7Troque, ative ou renomeie","&7os seus pets.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"pets:@nds"}'::jsonb),

    -- A moldura da raiz da NDSCoin. O cabeçalho e as missões são desenhados
    -- pelo renderer; aqui vivem o Pix e as saídas. O Pix fica no slot 22, a
    -- coluna do centro: ele aparece alinhado com a missão do meio (31).
    ('ndscoin', 22, 'ndscoin.pix', 'GOLD_NUGGET', '&a&lEnviar Pix',
     '["&7Envie NDSCoins para outro","&7jogador na hora.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"pix"}'::jsonb),
    ('ndscoin', 45, 'ndscoin.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu do servidor."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('ndscoin', 53, 'ndscoin.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- O NPC dos contratos: a tela não tem "Voltar" porque não fica dentro do
    -- /nds; o cabeçalho e os três contratos do dia são desenhados pelo renderer.
    ('contracts', 53, 'contracts.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- O submenu da loja: as duas portas que o v1 escondia dentro de `shop`.
    ('nds_shop', 4, 'nds_shop.info', 'GOLD_INGOT', '&6&lLoja',
     '["&7Compre e venda com outros jogadores.","&7Escolha onde quer ir."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('nds_shop', 20, 'shop.mine', 'PLAYER_HEAD', '&6&lMinha Loja',
     '["&7Sua prateleira: os itens que","&7você colocou à venda.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"shop_shelf"}'::jsonb),
    ('nds_shop', 24, 'nds_shop.all', 'GOLD_INGOT', '&6&lDemais Lojas',
     '["&7O catálogo com os itens","&7de todos os jogadores.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"shop"}'::jsonb),
    ('nds_shop', 45, 'nds_shop.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('nds_shop', 53, 'nds_shop.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- A central do admin: os controles que o v2 expõe. A taxa de imposto NÃO é
    -- uma linha daqui: ela mostra um VALOR que o banco guarda, então o módulo
    -- `shop` a desenha sobre o slot 26 (ver shop/tax.go). Uma linha estática
    -- mostraria um número que a próxima venda já não usaria.
    ('ndsa', 4, 'ndsa.info', 'PAPER', '&c&lCentral do admin',
     '["&7Os controles do servidor,","&7sem sair do jogo."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('ndsa', 20, 'ndsa.modules', 'COMMAND_BLOCK', '&4&lMódulos ativos',
     '["&7Ligue e desligue os módulos","&7do servidor em tempo real.","","&cDesligar não apaga dados.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_modules"}'::jsonb),
    ('ndsa', 22, 'ndsa.polls', 'EMERALD', '&a&lEnquetes',
     '["&7Crie, abra, feche e apure","&7as enquetes do servidor.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_polls"}'::jsonb),
    ('ndsa', 24, 'admin.hearts', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Escolha um jogador e dê","&7ou tire corações.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"hearts_admin"}'::jsonb),
    -- Os ícones: cada botão do servidor é editável sem deploy. O editor lê o
    -- MESMO item que os jogadores veem, então a prévia é a verdade.
    ('ndsa', 28, 'ndsa.icons', 'NAME_TAG', '&6&lÍcones',
     '["&7Troque o item de qualquer","&7botão do servidor.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_icons"}'::jsonb),
    -- O carisma de todo mundo: dar/tirar XP e o cap global.
    ('ndsa', 30, 'ndsa.professions', 'IRON_PICKAXE', '&b&lProfissões',
     '["&7Dê ou tire XP de qualquer","&7jogador e trave o rush","&7com um limite de nível.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_professions"}'::jsonb),
    -- A auditoria das guildas: todas, inclusive as inativas, com membros e chat.
    ('ndsa', 32, 'ndsa.guilds', 'SHIELD', '&c&lGuildas',
     '["&7Todas as guildas, membros e","&7o histórico do chat para","&7auditar e moderar.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_guilds"}'::jsonb),
    -- Os avisos: uma linha de chat que vira uma notificação na tela de todo
    -- mundo (ou de um jogador só). Não passa pelo broadcast do servidor: quem
    -- está offline vê depois, na caixa de entrada.
    ('ndsa', 34, 'ndsa.notices', 'BELL', '&e&lAvisos',
     '["&7Mande um recado para todos","&7ou para um jogador só.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_notices"}'::jsonb),
    -- As montarias: chances de doma, multiplicador das selas, velocidade,
    -- fôlego e passivas. Tudo em `server_settings`, aplicado pelo plugin sem
    -- deploy e sem restart — o mesmo ritmo dos outros painéis.
    ('ndsa', 38, 'ndsa.mounts', 'SADDLE', '&6&lMontarias',
     '["&7Chances de doma, selas,","&7velocidade, fôlego e passivas.","","&7O plugin aplica em segundos.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_mounts"}'::jsonb),
    ('ndsa', 45, 'ndsa.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu do jogador."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('ndsa', 53, 'ndsa.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- A moldura da coleção. O catálogo inteiro é derivado do payload; aqui só
    -- vivem os controles que não mudam com o plugin.
    ('hearts', 45, 'hearts.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu do servidor."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('hearts', 47, 'hearts.catalog', 'BOOK', '&d&lQuem tem cada',
     '["&7Todos os corações: dono,","&7chance de obter e o que","&7cada um faz.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"hearts_catalog"}'::jsonb),
    ('hearts', 49, 'hearts.howto', 'ENCHANTED_BOOK', '&dComo usar',
     '["&7PC: &ftecla F&7 (trocar de mão)","&7Celular: &f3 agachadas &7seguidas","","&7Dispara o primeiro coração &fpronto&7.","&7O nome aparece na barra de ação."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('hearts', 53, 'hearts.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('hearts_catalog', 45, 'hearts_catalog.back', 'BLACK_BANNER', '&cCorações',
     '["&7Volta para a sua coleção."]'::jsonb, 1,
     '{"type":"open","screen":"hearts"}'::jsonb),
    ('hearts_catalog', 53, 'hearts_catalog.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('hearts_transfer', 45, 'hearts_transfer.back', 'BLACK_BANNER', '&cCorações',
     '["&7Volta para a sua coleção."]'::jsonb, 1,
     '{"type":"open","screen":"hearts"}'::jsonb),
    ('hearts_transfer', 53, 'hearts_transfer.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    ('hearts_admin', 45, 'hearts_admin.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('hearts_admin', 53, 'hearts_admin.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- O Pix. O cabeçalho e o elenco são desenhados pelo renderer; o seed garante
    -- a moldura (o slot 51/52 é do pager quando a lista passa de uma página).
    -- "Voltar" leva à NDSCoin: é de lá que o jogador abre o Pix agora.
    ('pix', 45, 'pix.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à NDSCoin."]'::jsonb, 1,
     '{"type":"open","screen":"ndscoin"}'::jsonb),
    ('pix', 53, 'pix.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- O painel de cap/XP. O cabeçalho (slot 4) é desenhado pelo renderer com o
    -- cap em vigor; o seed só garante a moldura e a saída.
    ('admin_professions', 45, 'admin_professions.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('admin_professions', 53, 'admin_professions.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- A moldura do seletor de XP: o "Digitar nome" é o caminho de quem está
    -- offline; o resto da tela são as cabeças que o renderer desenha.
    ('admin_professions_pick', 49, 'admin_professions_pick.typed', 'NAME_TAG', '&e&lDigitar nome',
     '["&7Para dar ou tirar XP de quem","&7está offline, digite o nome","&7no campo.","","&eClique para escrever."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_professions_pick', 45, 'admin_professions_pick.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao painel de profissões."]'::jsonb, 1,
     '{"type":"open","screen":"admin_professions"}'::jsonb),
    ('admin_professions_pick', 53, 'admin_professions_pick.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

/* ------------------------------------------------------------ notificações */

-- O banco já semeado guarda o "Voltar" da caixa apontando para a home; a caixa
-- virou sub-tela das notificações. O INSERT abaixo não atualiza (DO NOTHING),
-- então a correção de quem já tem a linha é este UPDATE.
UPDATE screen_items
SET action = '{"type":"open","screen":"notifications"}'::jsonb
WHERE screen_id = 'inbox' AND key = 'inbox.back'
  AND action IS DISTINCT FROM '{"type":"open","screen":"notifications"}'::jsonb;

-- O preenchimento genérico de vidro roda bem ANTES deste bloco. Num banco
-- NOVO as telas `notifications` e `admin_notices` só nascem depois dele (o
-- INSERT de `screens` das telas v2 fica abaixo do vidro), então não há vidro
-- para conflitar. Num banco JÁ SEMEADO elas existiam, o vidro ocupou os slots
-- livres primeiro e o `ON CONFLICT DO NOTHING` abaixo descartou a linha de
-- verdade em silêncio — foi assim que a caixa de entrada (slot 8) e o
-- Voltar/Fechar das notificações sumiram em produção enquanto a suíte, que
-- semeia do zero, passava. Vidro não carrega estado: apagar os slots que este
-- bloco ocupa é só devolver a vaga.
DELETE FROM screen_items
WHERE key LIKE '%.glass.%'
  AND ((screen_id = 'notifications' AND slot IN (4, 8, 45, 53))
    OR (screen_id = 'admin_notices' AND slot IN (4, 20, 22, 45, 53)));

-- A moldura das notificações. A lista de notificações recentes é desenhada
-- pelo renderer; aqui só a porta da caixa de entrada, o texto do topo e as
-- saídas.
--
-- O seletor de cabeça nasce depois do vidro genérico: num banco já semeado o
-- vidro ocupa 20/45/53 e o `DO NOTHING` descartaria a linha de verdade. Vidro
-- não carrega estado, então o DELETE por tela devolve as vagas.
DELETE FROM screen_items WHERE screen_id = 'notice_pick';
-- O botão "Avisar jogador" mudou de texto (agora abre a lista de cabeças). Num
-- banco já semeado a linha velha ficaria para sempre por causa do DO NOTHING.
DELETE FROM screen_items
WHERE screen_id = 'admin_notices' AND key = 'notice.player';

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('notice_pick', 49, 'notice_pick.typed', 'NAME_TAG', '&e&lDigitar nome',
     '["&7Para avisar alguém que está","&7offline, digite o nome no campo.","","&eClique para escrever."]'::jsonb, 1,
     '{"type":"notice_player_typed"}'::jsonb),
    ('notice_pick', 45, 'notice_pick.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta aos avisos."]'::jsonb, 1,
     '{"type":"open","screen":"admin_notices"}'::jsonb),
    ('notice_pick', 53, 'notice_pick.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('notifications', 4, 'notifications.info', 'BELL', '&e&lNotificações',
     '["&7Suas notificações recentes:","&7vendas, compras, Pix, missões","&7e avisos aparecem aqui.","","&8Só para leitura."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    -- A caixa de entrada É uma linha desta tela: a home tem um sino só.
    ('notifications', 8, 'notifications.inbox', 'CHEST', '&e&lCaixa de entrada',
     '["&7Vendas, compras, Pix, missões","&7e enquetes encerradas desde","&7a sua última visita.","","&eClique para ver."]'::jsonb, 1,
     '{"type":"open","screen":"inbox"}'::jsonb),
    ('notifications', 45, 'notifications.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta ao menu do servidor."]'::jsonb, 1,
     '{"type":"open","screen":"nds"}'::jsonb),
    ('notifications', 53, 'notifications.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),

    -- Os dois botões do admin. O texto é pedido pelo prompt (bigorna no Java,
    -- campo no Bedrock); o handler do módulo guarda o aviso na tabela `notices`.
    ('admin_notices', 4, 'admin_notices.info', 'BELL', '&e&lAvisos',
     '["&7Um aviso aparece na barra","&7de ação de quem está jogando","&7e espera na tela de quem","&7está offline."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_notices', 20, 'notice.all', 'BELL', '&a&lAvisar todos',
     '["&7Manda o mesmo recado para","&7todos os jogadores.","","&eClique para escrever."]'::jsonb, 1,
     '{"type":"notice_all"}'::jsonb),
    ('admin_notices', 22, 'notice.player', 'PLAYER_HEAD', '&a&lAvisar jogador',
     '["&7Manda um recado para uma","&7pessoa só, escolhendo a","&7cabeça de quem está online.","","&eClique para escolher."]'::jsonb, 1,
     '{"type":"notice_player"}'::jsonb),
    ('admin_notices', 45, 'admin_notices.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('admin_notices', 53, 'admin_notices.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- ---------------------------------------------------------------------------
-- Ordens: telas aditivas. O renderer desenha o conteúdo; o seed só garante a
-- moldura (Voltar/Fechar) e a porta na Loja. `ON CONFLICT DO NOTHING` preserva
-- qualquer edição feita no banco.
INSERT INTO screens (id, title, size, renderer, config) VALUES
    ('shop_orders', '&6&lOrdens &8› &6&lLoja', 54, 'shop_orders',
     '{"list_slots": [9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
                      24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38,
                      39, 40, 41, 42, 43, 44]}'::jsonb),
    ('shop_order_pick', '&e&lEscolher item &8› &6&lOrdens', 54, 'shop_order_pick',
     '{"list_slots": [9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
                      24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38,
                      39, 40, 41, 42, 43, 44]}'::jsonb),
    ('shop_order_price', '&e&lPreço do pedido', 54, 'shop_order_price', '{}'::jsonb)
ON CONFLICT (id) DO NOTHING;

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('nds_shop', 22, 'shop.orders', 'WRITABLE_BOOK', '&6&lOrdens',
     '["&7Pedidos de compra de todos os","&7jogadores: atenda ou crie o seu.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"shop_orders"}'::jsonb),
    ('shop_orders', 45, 'orders.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à Loja."]'::jsonb, 1,
     '{"type":"open","screen":"nds_shop"}'::jsonb),
    ('shop_orders', 53, 'orders.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('shop_order_pick', 45, 'orders.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às ordens."]'::jsonb, 1,
     '{"type":"open","screen":"shop_orders"}'::jsonb),
    ('shop_order_pick', 53, 'orders.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('shop_order_price', 45, 'orders.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta às ordens."]'::jsonb, 1,
     '{"type":"open","screen":"shop_orders"}'::jsonb),
    ('shop_order_price', 53, 'orders.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- ---------------------------------------------------------------------------
-- Pets: telas do álbum, loja, gerenciar e painel admin. A lista é derivada do
-- retrato que o plugin manda; o seed só guarda a moldura e as portas.
INSERT INTO screens (id, title, size, renderer, config) VALUES
    ('pets', '&a&lPets', 54, 'pets', '{}'::jsonb),
    ('pets_shop', '&a&lLoja de Pets', 54, 'pets_shop', '{}'::jsonb),
    ('pets_manage', '&a&lMeu pet', 54, 'pets_manage', '{}'::jsonb),
    ('admin_pets', '&c&lPets &8› &c&lCentral', 54, 'admin_pets', '{}'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- Catálogo final de pets (v7): 16 espécies com preços 300–1500 NDSCoins.
-- O Corvo já existia em produção com o catálogo antigo (1500); o UPDATE
-- abaixo só o move quando os valores AINDA são os do seed antigo, para não
-- sobrescrever um preço/descrição que o admin tenha editado depois.
UPDATE pet_species
SET display_name = 'Corvo',
    description = 'Um corvo fiel que voa ao redor do dono e sai em defesa de quem ele acompanha.',
    price = 300,
    sort_order = 10,
    updated_at = now()
WHERE id = 'corvo' AND price = 1500 AND description = 'Um corvo fiel que voa ao seu redor e espanta o perigo.';

INSERT INTO pet_species (id, display_name, description, price, enabled, sort_order) VALUES
    ('corvo', 'Corvo', 'Um corvo fiel que voa ao redor do dono e sai em defesa de quem ele acompanha.', 300, TRUE, 10),
    ('capivara', 'Capivara', 'A capivara mais tranquila do servidor. Nada, descansa e encara todo mundo com a maior paz.', 400, TRUE, 20),
    ('panda_vermelho', 'Panda-vermelho', 'Um panda-vermelho fofinho de cauda listrada, sempre curioso e ágil como quem vive nas árvores.', 500, TRUE, 30),
    ('raposa_do_deserto', 'Raposa-do-deserto', 'Raposa de orelhas enormes e jeitinho esperto, sempre ligeira na areia.', 550, TRUE, 40),
    ('corgi', 'Corgi', 'O pãozinho de pernas curtas mais animado do NDS. Corre, senta e faz festa.', 500, TRUE, 50),
    ('coruja', 'Coruja', 'Coruja marrom de voo silencioso que observa tudo do alto.', 600, TRUE, 60),
    ('pinguim', 'Pinguim', 'Pinguim desengonçado no chão, mas com sela vira uma montaria anfíbia que mergulha como nautilus.', 550, TRUE, 70),
    ('lontra_marinha', 'Lontra-marinha', 'Lontra fofa que boia de costas na água e nada em volta do dono.', 600, TRUE, 80),
    ('guaxinim', 'Guaxinim', 'Guaxinim ladrãozinho de olheiras e mãos muito rápidas, sempre mexendo em tudo.', 400, TRUE, 90),
    ('cervo', 'Cervo-vermelho', 'Cervo adulto de galhada imponente e calmo; com sela, vira uma montaria terrestre veloz e equilibrada.', 700, TRUE, 100),
    ('falcao', 'Falcão-peregrino', 'Falcão veloz de peito listrado, o predador dos céus.', 700, TRUE, 110),
    ('wyvern', 'Filhote de Wyvern', 'Um dragãozinho alado com jeito de filhote: anda, voa e morde.', 1500, TRUE, 120),
    ('fenix', 'Fênix', 'Ave lendária de penas flamejantes que ilumina e protege o caminho do dono.', 1300, TRUE, 130),
    ('jabuti', 'Jabuti-do-deserto', 'Jabuti tranquilo de casco resistente, devagar e sempre.', 350, TRUE, 140),
    ('beija_flor', 'Beija-flor', 'Minúsculo e irrequieto, bate as asas tão rápido que quase some — e traz néctar curativo para o dono.', 900, TRUE, 150),
    ('coelho_lunar', 'Coelho Lunar', 'Coelho místico de pelo prateado que brilha sob a lua.', 1200, TRUE, 160)
ON CONFLICT (id) DO NOTHING;

-- Descrição técnica da habilidade de cada espécie (coluna `habilidade` do
-- catálogo). Só preenche quando ainda está vazia: edição feita no banco vence.
UPDATE pet_species AS p
SET ability_description = v.ability,
    updated_at = now()
FROM (VALUES
    ('corvo', 'Bicada do corvo: bica quem atacar você e mobs hostis que chegarem perto, causando 2 corações de dano e Lentidão I por 3 s (recarga de 2 s)'),
    ('capivara', 'Calma da capivara: Resistência II (40% menos dano) para o dono a até 16 blocos'),
    ('panda_vermelho', 'Pulo do panda-vermelho: Salto II (pula cerca de 2 blocos) para o dono a até 16 blocos'),
    ('raposa_do_deserto', 'Velocidade II (40% mais rápido) para o dono a até 16 blocos'),
    ('corgi', 'Mordida de guarda: fere mobs hostis próximos em 2 corações e aplica Fraqueza I por 6 s (recarga de 2,5 s)'),
    ('coruja', 'Visão Noturna para o dono a até 24 blocos'),
    ('pinguim', 'Montaria aquática: com sela, anda mais rápido na terra (velocidade 0,22, salto 0,45) e mergulha a até 14 blocos/s; sela com SADDLE, monte com a mão vazia e tire com tesoura'),
    ('lontra_marinha', 'Respiração aquática para o dono a até 24 blocos'),
    ('guaxinim', 'Mãos rápidas de guaxinim: Pressa I (mineração e ataque mais rápidos) para o dono a até 16 blocos'),
    ('cervo', 'Montaria terrestre: com sela, galopa mais rápido (velocidade 0,32, salto 0,62, perto do cavalo máximo); sela com SADDLE, monte com a mão vazia e tire com tesoura'),
    ('falcao', 'Bicada de caça: fere mobs hostis próximos em 3,5 corações e aplica Lentidão II por 5 s (recarga de 2 s)'),
    ('wyvern', 'Mordida dracônica: fere mobs hostis próximos em 5 corações e aplica Fraqueza II por 7 s (recarga de 2,5 s)'),
    ('fenix', 'Chama protetora: Resistência ao Fogo para o dono a até 24 blocos'),
    ('jabuti', 'Mordida teimosa: fere mobs hostis próximos em 2 corações e aplica Lentidão II por 5 s (recarga de 2,5 s)'),
    ('beija_flor', 'Néctar do beija-flor: a cada 8 s, o dono ganha Regeneração I por 3 s a até 16 blocos'),
    ('coelho_lunar', 'Pulo lunar: Velocidade II (40% mais rápido) para o dono a até 24 blocos')
) AS v(id, ability)
WHERE p.id = v.id AND p.ability_description = '';

-- O vidro genérico já ocupou o slot da porta admin num banco semeado antes
-- deste bloco; vidro não carrega estado, então a vaga é devolvida antes.
DELETE FROM screen_items
WHERE key LIKE '%.glass.%' AND screen_id = 'admin' AND slot = 25;

-- O vidro genérico (que roda antes deste bloco) também ocupou as vagas de
-- Voltar/Guia/Fechar (e da Loja) num banco já semeado com as telas de pets.
-- Vidro não carrega estado; as vagas são devolvidas antes dos controles.
DELETE FROM screen_items
WHERE key LIKE '%.glass.%' AND (
    (screen_id = 'pets' AND slot IN (45, 46, 49, 53)) OR
    (screen_id IN ('pets_shop', 'pets_manage', 'admin_pets') AND slot IN (45, 46, 53))
);

-- A tela de Pets agora é aberta só pelo NPC do mundo: "Voltar" fecha o menu em
-- vez de abrir o /nds. O DELETE por chave troca a linha de um banco antigo.
DELETE FROM screen_items
WHERE screen_id = 'pets' AND key = 'pets.back';

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('ndsa', 40, 'ndsa.pets', 'BONE', '&a&lPets',
     '["&7Dê ou solte pets de jogadores","&7e configure a loja.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_pets"}'::jsonb),
    ('admin', 25, 'admin.pets', 'BONE', '&a&lPets',
     '["&7Pets dos jogadores e catálogo.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_pets"}'::jsonb),
    ('pets', 45, 'pets.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('pets', 46, 'pets.guide', 'WRITTEN_BOOK', '&e&lComo funciona',
     '["&7Um livro com o passo a passo","&7dos pets, da loja e da sela.","","&eClique para ler."]'::jsonb, 1,
     '{"type":"guide","screen":"pets"}'::jsonb),
    ('pets', 49, 'pets.shop', 'EMERALD', '&a&lLoja de Pets',
     '["&7Compre novos pets com","&7NDSCoins.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"pets_shop"}'::jsonb),
    ('pets', 53, 'pets.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('pets_shop', 45, 'pets_shop.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta aos seus pets."]'::jsonb, 1,
     '{"type":"open","screen":"pets"}'::jsonb),
    ('pets_shop', 46, 'pets_shop.guide', 'WRITTEN_BOOK', '&e&lComo funciona',
     '["&7Um livro com o passo a passo","&7dos pets, da loja e da sela.","","&eClique para ler."]'::jsonb, 1,
     '{"type":"guide","screen":"pets"}'::jsonb),
    ('pets_shop', 53, 'pets_shop.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('pets_manage', 45, 'pets_manage.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta aos seus pets."]'::jsonb, 1,
     '{"type":"open","screen":"pets"}'::jsonb),
    ('pets_manage', 46, 'pets_manage.guide', 'WRITTEN_BOOK', '&e&lComo funciona',
     '["&7Um livro com o passo a passo","&7dos pets, da loja e da sela.","","&eClique para ler."]'::jsonb, 1,
     '{"type":"guide","screen":"pets"}'::jsonb),
    ('pets_manage', 53, 'pets_manage.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb),
    ('admin_pets', 45, 'admin_pets.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('admin_pets', 46, 'admin_pets.guide', 'WRITTEN_BOOK', '&e&lComo funciona',
     '["&7Um livro com o passo a passo","&7dos pets, da loja e da sela.","","&eClique para ler."]'::jsonb, 1,
     '{"type":"guide","screen":"pets"}'::jsonb),
    ('admin_pets', 53, 'admin_pets.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Moldura de vidro das telas novas (o preenchimento genérico roda antes delas
-- no seed; num banco já semeado as linhas reais acima vencem o conflito).
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
SELECT s.id, g.slot, s.id || '.glass.' || g.slot, 'GRAY_STAINED_GLASS_PANE', ' ', '[]'::jsonb, 1,
       '{"type":"noop"}'::jsonb
FROM screens s, generate_series(0, 53) AS g(slot)
WHERE s.id IN ('pets', 'pets_shop', 'pets_manage', 'admin_pets', 'contracts')
ON CONFLICT (screen_id, slot) DO NOTHING;

-- ---------------------------------------------------------------------------
-- Mural de avisos (changelog): a tela do admin e a porta no /ndsa.
INSERT INTO screens (id, title, size, renderer, config) VALUES
    ('admin_changelog', '&6&lMural de avisos &8› &c&lCentral', 54, 'admin_changelog',
     '{"list_slots": [10, 11, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 24, 25,
                      28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43]}'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- A tela nasce depois do preenchimento genérico de vidro; num banco já
-- semeado o vidro pode ocupar as vagas reais. Vidro não carrega estado:
-- apagar as vagas que este bloco usa é só devolver o slot.
DELETE FROM screen_items
WHERE key LIKE '%.glass.%'
  AND ((screen_id = 'admin_changelog' AND slot IN (4, 45, 49, 53))
    OR (screen_id = 'ndsa' AND slot = 36));

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    ('ndsa', 36, 'ndsa.changelog', 'WRITABLE_BOOK', '&e&lMural de avisos',
     '["&7Publique avisos que aparecem","&7no mural do servidor e no","&7histórico do painel.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"admin_changelog"}'::jsonb),
    ('admin_changelog', 4, 'admin_changelog.info', 'WRITABLE_BOOK', '&6&lMural de avisos',
     '["&7O mural no mundo exibe sempre","&7a entrada mais recente.","","&eClique em Publicar aviso","&epara criar uma nova."]'::jsonb, 1,
     '{"type":"noop"}'::jsonb),
    ('admin_changelog', 49, 'changelog.new', 'FEATHER', '&a&lPublicar aviso',
     '["&7Cria uma nova entrada no mural.","&7Você digita o título e depois","&7o texto do aviso.","","&eClique para escrever."]'::jsonb, 1,
     '{"type":"changelog_new"}'::jsonb),
    ('admin_changelog', 45, 'admin_changelog.back', 'BLACK_BANNER', '&cVoltar',
     '["&7Volta à central do admin."]'::jsonb, 1,
     '{"type":"open","screen":"ndsa"}'::jsonb),
    ('admin_changelog', 53, 'admin_changelog.close', 'BLACK_BANNER', '&cFechar',
     '["&7Fecha o menu."]'::jsonb, 1,
     '{"type":"close"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;

-- Moldura de vidro da tela nova do changelog (num banco novo o vidro genérico
-- roda antes da criação da tela).
INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action)
SELECT s.id, g.slot, s.id || '.glass.' || g.slot, 'GRAY_STAINED_GLASS_PANE', ' ', '[]'::jsonb, 1,
       '{"type":"noop"}'::jsonb
FROM screens s, generate_series(0, 53) AS g(slot)
WHERE s.id = 'admin_changelog'
ON CONFLICT (screen_id, slot) DO NOTHING;

-- ===========================================================================
-- CANARY da home nova (`/nds-canary`).
--
-- A home oficial (`nds`) continua no layout atual até o dono testar e mandar
-- promover. Esta cópia usa a grade 3x3 da imagem nova, e o comando do plugin
-- abre `nds_canary`; quando o teste passar, o layout sobe para `nds` e esta
-- tela some. As chaves são as MESMAS de propósito: o catálogo de ícones, o
-- head do jogador e os módulos derivados (corações, pets, voz, notificações,
-- NDSCoin) valem para as duas cópias pelo id da tela.
-- ===========================================================================
INSERT INTO screens (id, title, size, renderer, config) VALUES
    ('nds_canary', '&6☀ &e&lNascer do Sol &8› &fMenu', 54, 'static', '{}'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- Mesma regra de migração da home: move linhas que ficaram em slot antigo por
-- chave e larga as portas que não existem na grade nova.
DELETE FROM screen_items
WHERE screen_id = 'nds_canary'
  AND key IN ('nds.info', 'nds.close', 'main.guilds', 'main.polls',
              'main.professions');
DELETE FROM screen_items
WHERE screen_id = 'nds_canary'
  AND (
       (key = 'main.profile'       AND slot <> 1)
    OR (key = 'main.ranks'         AND slot <> 4)
    OR (key = 'main.hearts'        AND slot <> 7)
    OR (key = 'main.shop'          AND slot <> 19)
    OR (key = 'main.ndscoin'       AND slot <> 22)
    OR (key = 'main.storage'       AND slot <> 25)
    OR (key = 'main.notifications' AND slot <> 37)
    OR (key = 'main.voice'         AND slot <> 40)
    OR (key = 'main.pets'          AND slot <> 43)
  );

INSERT INTO screen_items (screen_id, slot, key, material, name, lore, amount, action) VALUES
    -- A grade 3x3 da home canary (teste antes de promover para `nds`): cada card ocupa 3 colunas x 2 fileiras, e o item
    -- clicável fica no slot de cima da coluna central do card. A arte do
    -- pacote (gui/nds_home.png) desenha os cards e os rótulos; o item só
    -- recebe o clique, o ícone e o tooltip.
    ('nds_canary', 1, 'main.profile', 'PLAYER_HEAD', '&f&lPerfil',
     '["&7Jogador: &f{player}","","&7Seus números, sua profissão","&7e sua evolução.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"profile"}'::jsonb),
    ('nds_canary', 4, 'main.ranks', 'GOLD_BLOCK', '&6&lPlacar',
     '["&7Os recordes do servidor: tempo,","&7mobs, blocos, NDSCoins e profissão.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"ranks"}'::jsonb),
    ('nds_canary', 7, 'main.hearts', 'HEART_OF_THE_SEA', '&d&lCorações',
     '["&7Sua coleção de corações.","&7Colete e ganhe vida e","&7habilidades. PvP não rouba.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"hearts"}'::jsonb),
    ('nds_canary', 19, 'main.shop', 'CHEST', '&6&lLoja',
     '["&7Compre e venda com outros","&7jogadores usando NDSCoins.","","&eClique para entrar."]'::jsonb, 1,
     '{"type":"open","screen":"nds_shop"}'::jsonb),
    ('nds_canary', 22, 'main.ndscoin', 'GOLD_INGOT', '&6&lCoins',
     '["&7Seu saldo e as missões","&7do dia em um lugar só.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"ndscoin"}'::jsonb),
    ('nds_canary', 25, 'main.storage', 'ENDER_CHEST', '&d&lBaú Virtual',
     '["&7Seu baú pessoal, acessível","&7de qualquer lugar.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"storage"}'::jsonb),
    ('nds_canary', 37, 'main.notifications', 'BELL', '&e&lNotificações',
     '["&7O que chega para você:","&7avisos na tela e a caixa","&7de entrada.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"notifications"}'::jsonb),
    -- O Voice Mobile tem card próprio na grade nova. O módulo `voice` esconde
    -- a linha quando desligado, sem apagar nada.
    ('nds_canary', 40, 'main.voice', 'NOTE_BLOCK', '&b&lVoiceMobile',
     '["&7Fale e ouça no celular pela","&7ponte do Discord. Inicie, pare","&7e entre em grupos de voz.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"voice"}'::jsonb),
    -- Pets abre o álbum no modo /nds (`pets:@nds`): a loja fica no aldeão do
    -- spawn, como na home oficial.
    ('nds_canary', 43, 'main.pets', 'BONE', '&a&lPets',
     '["&7Troque, ative ou renomeie","&7os seus pets.","","&eClique para abrir."]'::jsonb, 1,
     '{"type":"open","screen":"pets:@nds"}'::jsonb)
ON CONFLICT (screen_id, slot) DO NOTHING;
