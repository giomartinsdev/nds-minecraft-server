Feature: Profile statistics detail

  The profile shows the total of mobs killed, blocks mined, and items used, but
  a total alone does not tell a story: "2.216 mobs" does not say whether the player hunts
  endermen or cows. Clicking the category opens the LIST, from largest to smallest — the
  same number, now with a name.

  Where the list comes from: from the same place the totals come from. Whoever knows the
  per-mob count is Paper, so the PLUGIN builds the ranking and sends it along with the
  click, in the `stats` object that already carries the totals. It is the click (and not the
  GET query) that carries the list, because a list of names does not fit in a URL without
  inventing a new format.

  Design consequence: opening the detail screen DIRECTLY by URL works,
  but it opens without the names — the API has nowhere to get them from. It shows a warning
  instead of pretending the player killed nothing.

  Background:
    Given a test server with the seed applied

  # --------------------------------------------------------------- the mob list

  Scenario: clicking "Mobs mortos" opens the detail
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then the response is ok
    And the open menu is "profile_mobs"

  Scenario: the mob list comes from largest to smallest
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then the open menu is "profile_mobs"
    And the item "Enderman" appears before "Zombie"
    And the item "Zombie" appears before "Vaca"

  Scenario: the mob list shows each one's count
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then the lore of the item "Enderman" mentions "1.794"

  Scenario: the detail keeps the total visible
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then the lore of the item "Mobs mortos" mentions "2.216"

  # ---------------------------------------------------------- blocks and items

  Scenario: clicking "Blocos minerados" opens the block detail
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Blocos minerados" with the statistics
    Then the response is ok
    And the open menu is "profile_blocks"
    And the item "Stone" appears before "Dirt"

  Scenario: clicking "Itens usados" opens the item detail
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Itens usados" with the statistics
    Then the response is ok
    And the open menu is "profile_items"
    And the item "Bread" appears before "Bucket"

  Scenario: the block list does not mix with the mob list
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Blocos minerados" with the statistics
    Then the open menu does not have the item "Enderman"

  # -------------------------------------------------------------------- edges

  Scenario: a player with no mobs killed sees a warning, not an empty screen
    When the player "Bia" opens the menu "profile" with zeroed statistics
    And the player "Bia" clicks the item "Mobs mortos" with zeroed statistics
    Then the open menu is "profile_mobs"
    And the open menu has the item "Nada registrado"

  Scenario: opening the detail directly by URL does not break
    When the player "TaldoJovis" opens the menu "profile_mobs"
    Then the response is 200
    And the open menu is "profile_mobs"
    And the open menu has the item "Nada registrado"

  Scenario: a list larger than the screen is trimmed, not overflowed
    When the player "TaldoJovis" opens the menu "profile" with a list of 50 mobs
    And the player "TaldoJovis" clicks the item "Mobs mortos" with a list of 50 mobs
    Then the open menu is "profile_mobs"
    And the open menu does not have two items in the same slot
    And the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: one player's list does not leak to another
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    And the player "Bia" opens the menu "profile_mobs"
    Then the open menu does not have the item "Enderman"

  # ----------------------------------------------------------------- the icons

  # The list used a player head with the mob's name — that is why it looked
  # strange: Steve's head next to "Enderman". The game does not have a head
  # for every mob (only zombie, creeper, skeleton, piglin, and dragon), so the
  # choice is the SPAWN EGG, which has the mob's face and exists for all.

  Scenario: each mob in the list appears with its own spawn egg
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then the item "Enderman" has the material "ENDERMAN_SPAWN_EGG"
    And the item "Zombie" has the material "ZOMBIE_SPAWN_EGG"
    And the item "Vaca" has the material "COW_SPAWN_EGG"

  Scenario: the mob list no longer uses a player head
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then no item in the list has a head

  Scenario: the block list uses the game block
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Blocos minerados" with the statistics
    Then the item "Stone" has the material "STONE"
    And the item "Dirt" has the material "DIRT"

  Scenario: the item list uses the item itself
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Itens usados" with the statistics
    Then the item "Bread" has the material "BREAD"
    And the item "Bucket" has the material "BUCKET"

  # A block or item whose name matches no game material (new mob/version,
  # name translated by hand in the database) needs a neutral icon: BARRIER is
  # visible and the plugin already degrades unknown to it.

  Scenario: an impossible material does not bring down the list
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with a list of 1 mob
    Then the open menu is "profile_mobs"
    And the item "Coisa Inexistente" has the material "BARRIER"

  # ----------------------------------------------------------------- PVP

  # "Morrer" and "matar jogador" are different things: Mortes already existed and counts
  # YOUR deaths. PVP counts how many PLAYERS you took down.

  # A game limitation, and that is why there is no detail screen here: Paper stores
  # `player_kills` as a TOTAL, but does not record WHO was killed. Mobs, blocks, and
  # items have granularity (`killed` per type); PVP does not. Inventing a list
  # would require the plugin to count from now on — and then the historical number would be
  # left out.

  Scenario: the profile has the players killed category
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the open menu has the item "Jogadores mortos"

  Scenario: with no PVP the category shows zero, not a hole
    When the player "Bia" opens the menu "profile" with zeroed statistics
    Then the lore of the item "Jogadores mortos" mentions "0"

  Scenario: PVP is not confused with one's own deaths
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the lore of the item "Jogadores mortos" mentions "7"
    And the lore of the item "Mortes" mentions "2"

  Scenario: the PVP category does not promise a list the game does not have
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the lore of the item "Jogadores mortos" does not mention "lista"

  Scenario: clicking PVP does not open an empty screen
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Jogadores mortos" with the statistics
    Then the response is ok
    And the open menu is not "profile_pvp"

  # ----------------------------------------------------------------- navigation

  Scenario: the detail returns to the profile, not the home
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    And the player "TaldoJovis" clicks the item "Voltar"
    Then the open menu is "profile"

  Scenario: the detail has a close button
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    And the player "TaldoJovis" clicks the item "Fechar"
    Then the response closes the menu

  Scenario: clicking a ranking row does not say "Slot vazio"
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    And the player "TaldoJovis" clicks the item "Enderman"
    Then the response is ok
    And the message does not mention "vazio"
