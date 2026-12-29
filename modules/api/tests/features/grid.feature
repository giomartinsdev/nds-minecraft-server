Feature: One grid on every screen

  The player should not have to relearn where the buttons are. Before this, the
  server had two grids: the new screens (shop, chest, shelf, price screen,
  Forbes, admin, detailed profile) with 54 slots, and the old ones (home, polls,
  profile, voice) with 27. "Voltar" and "Fechar" changed places from one screen to
  the other, and the same menu opened higher or lower depending on the tab.

  The rule now is a single one, and it applies to EVERY screen:

    - the screen has 54 slots (6 rows of 9), the format of a large chest;
    - the content lives in the middle rows, a continuous band starting at slot 9;
    - "Voltar" goes in slot 45, "Fechar" in slot 53, the same on every screen;
    - "Menu principal" goes in slot 49 — only where the "Voltar" does not already go to
      home (from the profile detail and from Forbes); on the open poll the shortcut left:
      "Voltar" already covers the path in two clicks (poll → list → home);
    - long lists paginate: "‹" in slot 51 and "›" in slot 52, and outside them
      those slots are glass; the arrows use the same banner as Voltar (mirrored
      for the next page) on EVERY list, including the shop;
    - no slot is drawn twice (the plugin draws one map per slot: the
      second item would silently erase the first).

  The 27-slot screens were not "migrated for aesthetics": they are the menu the
  player opens most, and they were precisely where the home's "Fechar" (slot 26) was not
  where the shop's "Fechar" (slot 53) is.

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------------------- home

  Scenario: home uses the 54-slot grid
    When the player "Alex" opens the menu "nds"
    Then the open menu has 54 slots
    And the open menu has the title "&6☀ &e&lNascer do Sol &8› &fMenu"

  Scenario: on home, there is no Close or Back
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Fechar"
    And the open menu does not have the item "Voltar"

  Scenario: the navigation controls use banner materials
    When the player "Alex" opens the menu "profile"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses a control banner
    And the item in slot 45 has the patterns "rhombus:white,half_vertical_right:black,border:black"
    And the item in slot 53 is "Fechar"
    And the item in slot 53 uses a control banner
    And the item in slot 53 has the patterns "cross:red,border:black"

  Scenario: the seed rescues the controls from an old database
    # A database seeded before the banners stores Voltar = ARROW and Fechar =
    # BARRIER in the SAME slots and keys as today. ON CONFLICT DO NOTHING does not
    # replace a row that already exists: without the seed's rescue, the arrow and the
    # barrier survive every restart (that is what showed up in dev).
    Given an old database with Voltar of "ARROW" and Fechar of "BARRIER" in the usual slots
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "profile"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses the material "BLACK_BANNER"
    And the item in slot 45 has the patterns "rhombus:white,half_vertical_right:black,border:black"
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses the material "BLACK_BANNER"
    When the player "Alex" opens the menu "shop"
    Then the item in slot 53 is "Fechar"
    And the item in slot 53 uses the material "BLACK_BANNER"
    And the item in slot 53 has the patterns "cross:red,border:black"

  Scenario: the seed gives back the inbox of an old database
    # In an ALREADY seeded database the `notifications` and `admin_notices` screens existed
    # when the generic glass fill ran: the glass took the free slots
    # BEFORE the INSERT of the fixed rows, and `ON CONFLICT DO NOTHING`
    # silently discarded the real row. In a new database the screens are only
    # born after the glass — that is why the suite passed and production lost the
    # inbox (slot 8) and the notifications' Voltar/Fechar.
    Given an old database with only the notifications glass
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "notifications"
    Then the item in slot 4 is "Notificações"
    And the item in slot 8 is "Caixa de entrada"
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"

  Scenario: a control without patterns remains compatible
    When the player "Alex" opens the menu "nds"
    Then the item named "Loja" has empty patterns

  Scenario: the price screen uses the same corners and control banners
    # There is no more numeric keypad: the price screen chooses the mode and the value
    # comes from the prompt. The controls remain in the usual corners.
    When the player "Alex" deposits the "1" units of "diamond" on the shelf
    And the player "Alex" clicks slot "0" of the shelf
    Then the open menu is the screen "shop_price"
    And the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"
    And the open menu does not have the item "Confirmar preço"
    And the open menu does not have the item "1"
    And the item in slot 45 is "Voltar"
    And the item in slot 45 uses a control banner
    And the item in slot 45 has the patterns "rhombus:white,half_vertical_right:black,border:black"
    And the item in slot 47 is "Tirar da prateleira"
    And the item in slot 53 is "Fechar"
    And the item in slot 53 uses a control banner
    And the item in slot 53 has the patterns "cross:red,border:black"
    And the open menu does not have two items in the same slot

  Scenario: home has the nine cards of the 3x3 grid
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Perfil"
    And the open menu has the item "Placar"
    And the open menu has the item "Loja"
    And the open menu has the item "Coins"
    And the open menu has the item "Baú Virtual"
    And the open menu has the item "Notificações"
    And the open menu has the item "VoiceMobile"
    And the open menu has the item "Pets"
    # The admin also left: it lives in /ndsa, not on the player's home.
    And the open menu does not have the item "Painel do admin"
    And the open menu does not have the item "Profissões"
    And the open menu does not have the item "Guildas"
    And the open menu does not have the item "Enquetes"
    And the open menu does not have the item "Fechar"
    # "Minha loja" left home: the player's own shelf lives inside the Shop.
    And the open menu does not have the item "Minha loja"
    And the open menu does not have two items in the same slot

  Scenario: home uses the 3x3 card grid
    # Each card occupies 3 columns x 2 rows; the clickable item goes in the top
    # slot of the central column. The pack art (gui/nds_home.png) draws the
    # cards and labels.
    Given the module "hearts" is on
    When the player "Alex" opens the menu "nds"
    Then the open menu has 54 slots
    And the open menu has the title "&6☀ &e&lNascer do Sol &8› &fMenu"
    And the item in slot 1 is "Perfil"
    And the item in slot 4 is "Placar"
    And the item in slot 7 is "Corações"
    And the item in slot 19 is "Loja"
    And the item in slot 22 is "Coins"
    And the item in slot 25 is "Baú Virtual"
    And the item in slot 37 is "Notificações"
    And the item in slot 40 is "VoiceMobile"
    And the item in slot 43 is "Pets"
    And the slot 0 is empty
    And the slot 20 is empty
    And the slot 53 is empty
    And the home does not have "Voltar", because there is nowhere to go back to
    And the open menu does not have two items in the same slot

  Scenario: the Pets door in an old database is rewritten to the /nds album
    Given an old database with the Pets door in slot 41
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "nds"
    Then the item in slot 43 is "Pets"
    When the player "Alex" clicks the item "Pets"
    Then the open menu is "pets:@nds"

  Scenario: an old database with a scattered home adopts the new grid
    # Dev was already seeded with the doors in the old layout. The seed runs on
    # every boot: the DELETE by wrong key/slot moves the rows without deleting whoever
    # is already on the right card.
    Given the module "hearts" is on
    And an old database with the spread-out home and the shortcut "Minha loja"
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "nds"
    Then the item in slot 1 is "Perfil"
    And the item in slot 4 is "Placar"
    And the item in slot 7 is "Corações"
    And the item in slot 19 is "Loja"
    And the item in slot 22 is "Coins"
    And the item in slot 37 is "Notificações"
    And the open menu does not have the item "Minha loja"
    And the open menu does not have the item "Caixa de entrada"
    And the open menu does not have two items in the same slot

  # ------------------------------------------------------------ promoted home

  Scenario: the retired canary screen no longer exists
    When the player "Alex" opens the menu "nds_canary"
    Then the response is 404

  Scenario: the new home icons exist in the resource pack
    When the player "Alex" opens the menu "nds"
    Then the item named "Perfil" uses the model "icons/perfil"
    And the item named "Baú Virtual" uses the model "icons/bau_virtual"
    And the item named "Notificações" uses the model "icons/notificacoes"
    And the item named "VoiceMobile" uses the model "icons/voice"
    And the item named "Pets" uses the model "icons/pets"
    And the model "icons/perfil" exists in the resource pack
    And the model "icons/bau_virtual" exists in the resource pack
    And the model "icons/notificacoes" exists in the resource pack
    And the model "icons/voice" exists in the resource pack
    And the model "icons/pets" exists in the resource pack

  # ---------------------------------------------------------------- polls

  Scenario: the poll list uses the 54-slot grid
    When the player "Alex" opens the menu "polls"
    Then the open menu has 54 slots
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot

  Scenario: the poll list keeps listing the polls from the database
    Given a poll "prefeito" called "Melhor bloco do servidor"
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Melhor bloco do servidor"
    And the open menu does not have two items in the same slot

  Scenario: an open poll uses the 54-slot grid
    Given the poll "mayor" has the option "Zumbi"
    When the player "Alex" opens the menu "poll:mayor"
    Then the open menu has 54 slots
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    # The Nether Star of "Menu principal" left: Voltar already covers the path
    # (poll -> list -> home). Slot 49, which used to be leftover glass, is now the
    # "Apagar enquete" — the owner's row goes from 46 to 50.
    And the slot 49 does not have "Menu principal"
    And the item in slot 49 is not glass
    And the open menu does not have two items in the same slot

  # ----------------------------------------------------------------- profile

  Scenario: the profile uses the 54-slot grid
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the open menu has 54 slots
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot

  Scenario: the profile keeps showing the six categories, without a head
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the open menu has the item "Tempo jogado"
    And the open menu has the item "Mobs mortos"
    And the open menu has the item "Blocos minerados"
    And the open menu has the item "Itens usados"
    And the open menu has the item "Mortes"
    And the open menu has the item "Distância andada"
    And the open menu has the item "Extrato"
    And the profile has no head

  Scenario: profile detail goes back to the profile and has a shortcut to home
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos"
    Then the item in slot 45 is "Voltar"
    And the item in slot 49 is "Menu principal"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot
    When the player "TaldoJovis" clicks the item "Menu principal"
    Then the open menu is "nds"

  # -------------------------------------------------------------------- voice

  Scenario: the voice screen uses the 54-slot grid
    When the player "Alex" opens the voice screen with an active session
    Then the open menu has 54 slots
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot

  Scenario: the voice group list uses the 54-slot grid
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the open menu has 54 slots
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot

  Scenario: the group list keeps listing the open groups
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the open menu has the item "Sala do café"
    And the open menu does not have two items in the same slot

  Scenario: a group detail uses the 54-slot grid
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala do café"
    Then the open menu has 54 slots
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot
    And the open menu has the item "Juntar-se"

  # ------------------------------------------------------- the already large screens

  # The screens that were already 54 cannot regress: the scenario exists so that a
  # change in the seed does not shrink the shop or the chest without anyone noticing.

  Scenario: the shop, the chest and Forbes stay in the 54 grid
    When the player "Alex" opens the menu "shop"
    Then the open menu has 54 slots
    When the player "Alex" opens the menu "storage"
    Then the open menu has 54 slots
    When the player "Alex" opens the menu "forbes"
    Then the open menu has 54 slots

  # ------------------------------------------------------------ breadcrumb

  # The title says where the player is INSIDE the section: an open poll is
  # "Enquete › Enquetes", Forbes is "Forbes › Placar". Without this, two levels with
  # the same screen name look like the same screen opened twice.

  Scenario: an open poll shows the section in the title
    When the player "Alex" opens the menu "poll:mayor"
    Then the open menu has the title "&e&lEnquete &8› &e&lEnquetes"

  Scenario: Forbes shows the section in the title
    When the player "Alex" opens the menu "forbes"
    Then the open menu has the title "&6&lForbes &8› &6&lPlacar"

  Scenario: profile detail shows the section in the title
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos"
    Then the open menu has the title "&c&lMobs mortos &8› &f&lMeu perfil"

  # ------------------------------------------------- the seven-column band

  # Nine items per row touch both borders, and a list whose last item
  # falls alone in column 1 reads as crooked. The band is SEVEN columns, centered on the
  # row: columns 1..7 (slots 10..16 on a 54 screen), with glass at each end.

  Scenario: a full list draws seven columns per row
    Given the admin "PedroDkk" creates "28" polls
    When the player "Alex" opens the menu "polls"
    Then the item in slot 9 is glass
    And the item in slot 10 is not glass
    And the item in slot 16 is not glass
    And the item in slot 17 is glass
    And the open menu does not have two items in the same slot

  # Eight items become 4+4, not 7+1: the last row is centered on its own row
  # instead of starting in column 1.
  Scenario: the last row of a short list is centered
    When the player "Alex" opens the menu "profile"
    Then the item in slot 10 is not glass
    And the item in slot 16 is not glass
    And the item in slot 17 is glass
    And the item in slot 19 is not glass
    And the item in slot 25 is not glass
    And the item in slot 26 is glass
    And the open menu does not have two items in the same slot

  # The missing proof: the tests above check COUNT and ORDER, which pass
  # with the whole block one column out of place. The left glass has to
  # be <= the right one, or the list reads crooked — that is what happened with four
  # items (3 glass on the left, 2 on the right).
  Scenario: every list row is centered on the row
    Given the admin "PedroDkk" creates "8" polls
    When the player "Alex" opens the menu "polls"
    Then row 1 of the list is centered
    And row 2 of the list is centered
    When the player "Alex" opens the menu "profile"
    Then row 1 of the list is centered
    And row 2 of the list is centered
    When the player "Alex" opens the menu "ranks"
    Then row 1 of the list is centered
    And row 2 of the list is centered
    When the admin "PedroDkk" opens the menu "admin"
    Then row 1 of the list is centered

  # Centered is not enough: four items squeezed into 2..5 leave two glass on
  # each side and the block reads squeezed in the middle. The band has to be occupied — one
  # glass at each end and the items spread between them (1, 3, 5, 7).
  # --------------------------------------------------------------- pagination

  # A list larger than the content band (36 slots, 9..44) does not vanish: page
  # 1 shows the first 36 and "›" leads to the next page. Outside pagination, slots
  # 51/52 are glass — an arrow that leads nowhere is a lie.

  Scenario: a list inside the band has no page arrows
    Given a poll "prefeito" called "Melhor bloco do servidor"
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Melhor bloco do servidor"
    And the open menu does not have the item "Próxima página"

  Scenario: a list larger than the band paginates
    Given the admin "PedroDkk" creates "40" polls
    When the player "Alex" opens the menu "polls"
    Then the open menu has "28" polls
    And the item in slot 52 is "Próxima página"
    And the item in slot 52 uses a control banner
    And the item in slot 52 has the patterns "rhombus:white,half_vertical_left:black,border:black"
    And the item named "Próxima página" uses the model "icons/avancar"
    And the model "icons/avancar" exists in the resource pack
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu has the title "&e&lEnquetes"
    And the open menu has "13" polls
    And the open menu does not have the item "Próxima página"
    And the item in slot 51 is "Página anterior"
    And the item in slot 51 uses a control banner
    And the item in slot 51 has the patterns "rhombus:white,half_vertical_right:black,border:black"
    And the item named "Página anterior" uses the model "icons/voltar"
    And the model "icons/voltar" exists in the resource pack

  Scenario: page 2 goes back to 1
    Given the admin "PedroDkk" creates "40" polls
    When the player "Alex" opens the menu "polls:2"
    Then the open menu has "13" polls
    When the player "Alex" clicks the item "Página anterior"
    Then the open menu has "28" polls

  Scenario: a page that does not exist falls back to the last real page
    Given a poll "prefeito" called "Melhor bloco do servidor"
    When the player "Alex" opens the menu "polls:9"
    Then the open menu has "2" polls
    And the open menu does not have the item "Próxima página"

  Scenario: Forbes paginates like the polls
    Given "40" players have NDSCoins
    When the player "Alex" opens the menu "forbes"
    Then the open menu has "28" wallets
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu has "12" wallets
    And the open menu does not have the item "Próxima página"

  # The shop lost its middle control row: the whole bar moved down to
  # 45..53, so the list band is 9..44: 36 items per page.
  Scenario: the marketplace paginates like the polls
    Given "40" players each have a listing of a different item
    When the player "Alex" opens the menu "shop"
    Then the open menu has "36" groups
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu has "4" groups
    And the open menu does not have the item "Próxima página"

  Scenario: a shop's listings paginate
    Given the shop of "Alex" has "40" listings
    When the player "Alex" opens the shop of "Alex"
    Then the open menu has "36" listings
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu has "4" listings
    And the open menu does not have the item "Próxima página"

  # ------------------------------------------- migrating a database that already exists

  # The seed runs on EVERY boot, against a database that already has data. An `ON CONFLICT DO
  # NOTHING` would make the seed "apply" and the database keep the old geometry
  # forever: green in CI, 27 slots in the game. This scenario builds the BEFORE database (home
  # with 27 and "Fechar" in 26) and proves the seed moves it — it is the path that will run
  # on the server with real players' worlds.

  # The hand-written glass from the OLD seed falls exactly in 21..24, which is where the
  # four bottom cards of the profile went to live when the band shrank from nine
  # columns to seven. Without deleting the filler, `DO NOTHING` swallows the cards.
  Scenario: an old database does not let the old glass hide the profile cards
    Given an old database with the nine-column band in the profile
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "profile"
    Then the item in slot 19 is "Mortes"
    And the item in slot 25 is "Extrato"
    And the item in slot 10 is not glass

  # The seed moves rows by changing the SLOT, and the DELETE guard only deletes what has
  # (key, slot) outside the new layout. A key that changed column has to be
  # named in the DELETE: without that the old row survives and the INSERT dies on
  # UNIQUE (screen_id, key) — the API does not even come up. That is what happened in dev when
  # "Minha loja" moved from 14 to 13.
  # The generic glass of the current seed carries the key `glass`, not `filler` — and the
  # top cleanup only deleted `%.filler.%`. In an already seeded database the old glass
  # stayed at 11 and 20, which is exactly where "Tempo jogado" and "Mortes" came to
  # live, and the profile's `ON CONFLICT DO NOTHING` skipped both rows: the screen
  # opened with six of the eight cards (seen in dev).
  Scenario: an old database does not lose the cards that changed column in the profile
    Given an old database with the profile one column to the left
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "profile"
    Then the item in slot 10 is "Tempo jogado"
    And the item in slot 19 is "Mortes"
    And the item in slot 16 is "Itens usados"
    And the item in slot 25 is "Extrato"
    And the open menu does not have two items in the same slot

  # The admin polls panel also honors the corners: Voltar in 45,
  # Fechar in 53. The center is root, like home — only Fechar.
  Scenario: the admin polls panel also uses the usual corners
    When the admin "PedroDkk" opens the menu "admin_polls"
    Then the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"
    And the open menu does not have two items in the same slot
