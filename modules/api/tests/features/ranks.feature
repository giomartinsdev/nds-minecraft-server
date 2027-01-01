Feature: Server scoreboard

  The API cannot reach the world: totals come from Paper in the body of each request. The
  scoreboard reads the CACHE (`content.player_stats`) — each player's row is from the last
  profile they opened, and the lore says so instead of pretending to be live numbers. It is the
  honest price of not having the world: the scoreboard is a snapshot, not a clock.

  Background:
    Given a test server with the seed applied

  Scenario: the home leads to the scoreboard and the scoreboard to all lists
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Placar"
    Then the open menu is "ranks"
    And the open menu has the item "Tempo jogado"
    And the open menu has the item "Mobs mortos"
    And the open menu has the item "Blocos minerados"
    And the open menu has the item "Itens usados"
    And the open menu has the item "Mortes"
    And the open menu has the item "Distância andada"
    And the open menu has the item "Jogadores mortos"
    And the open menu has the item "Carisma de profissão"
    And the open menu has the item "Ranking de NDSCoins"
    When the player "Alex" clicks the item "Tempo jogado"
    Then the open menu is "rank_playtime"
    And the open menu has the item "Voltar"
    When the player "Alex" clicks the item "Voltar"
    Then the open menu is "ranks"

  # An axis without a screen is a dead button. Each hub door has to open ITS OWN
  # list — the same name on two screens would hide a copied door.
  Scenario: each scoreboard axis opens its own screen
    When the player "Alex" opens the menu "ranks"
    And the player "Alex" clicks the item "Mobs mortos"
    Then the open menu is "rank_mobs"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Blocos minerados"
    Then the open menu is "rank_blocks"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Itens usados"
    Then the open menu is "rank_items"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Mortes"
    Then the open menu is "rank_deaths"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Distância andada"
    Then the open menu is "rank_distance"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Jogadores mortos"
    Then the open menu is "rank_pvp"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Carisma de profissão"
    Then the open menu is "rank_professions"

  Scenario: the scoreboard opens the money ranking, and it returns to the scoreboard
    When the player "Alex" opens the menu "ranks"
    And the player "Alex" clicks the item "Ranking de NDSCoins"
    Then the open menu is "forbes"
    When the player "Alex" clicks the item "Voltar"
    Then the open menu is "ranks"

  Scenario: the scoreboard and its rankings use the pack's ranking icon
    When the player "Alex" opens the menu "nds"
    Then the item named "Placar" uses the model "icons/ranking"
    When the player "Alex" opens the menu "ranks"
    Then the item named "Ranking de NDSCoins" uses the model "icons/ranking"
    And the model "icons/ranking" exists in the resource pack

  Scenario: an empty scoreboard is a warning, not an error
    When the player "Alex" opens the menu "rank_mobs"
    Then the open menu has the item "Placar vazio"
    And the lore of the item "Placar vazio" mentions "Ninguém abriu o perfil ainda."
    And the open menu does not have two items in the same slot

  Scenario: rows come from the cache, sorted, and the viewer's row shines
    Given the row of "Bia" on the scoreboard has time "3600", mobs "30" and blocks "500"
    And the row of "Alex" on the scoreboard has time "18000", mobs "10" and blocks "90"
    When the player "Alex" opens the menu "rank_playtime"
    Then the item in slot 10 is "Alex"
    And the item in slot 16 is "Bia"
    And the lore of the item "Alex" mentions "Este é você."
    And the lore of the item "Bia" does not mention "Este é você."
    # The skin comes from the name and UUID: without them Paper draws Steve for everyone.
    And the item "Alex" has the head of "Alex"
    And the item "Bia" has the head of "Bia"
    When the player "Alex" opens the menu "rank_mobs"
    Then the item in slot 10 is "Bia"
    And the item in slot 16 is "Alex"
    When the player "Alex" opens the menu "rank_blocks"
    Then the item in slot 10 is "Bia"
    And the lore of the item "Bia" mentions "500"

  # Each new axis sorts by ITS OWN column: a swapped column in SQL would make
  # everyone appear in the previous axis's order, and the lore number would contradict
  # the position — the kind of bug only a scenario per axis catches.
  Scenario: the new axes sort and format by their own column
    Given the row of "Bia" on the scoreboard has items "40", deaths "2", distance "120000" and pvp "0"
    And the row of "Alex" on the scoreboard has items "7", deaths "9", distance "5000" and pvp "3"
    When the player "Alex" opens the menu "rank_items"
    Then the item in slot 10 is "Bia"
    And the lore of the item "Bia" mentions "40"
    When the player "Alex" opens the menu "rank_deaths"
    Then the item in slot 10 is "Alex"
    And the lore of the item "Alex" mentions "9"
    When the player "Alex" opens the menu "rank_pvp"
    Then the item in slot 10 is "Alex"
    And the lore of the item "Alex" mentions "3"
    # Centimeters become "1.2 km": the raw number would be faithful and unreadable.
    When the player "Alex" opens the menu "rank_distance"
    Then the item in slot 10 is "Bia"
    And the lore of the item "Bia" mentions "1.2 km"

  Scenario: opening the profile updates the scoreboard row
    When the player "Alex" opens the menu "profile" with the statistics
    Then the player "Alex" opens the menu "rank_playtime"
    And the open menu has the item "Alex"
    And the lore of the item "Alex" mentions "Este é você."

  # The scoreboard arrow is the screen's only navigation. The row prefix is `rank.`
  # and the arrow's is `rank_deaths.`: treating them in the same branch made every arrow
  # reply "só leitura" and the list never left page 1.
  Scenario: the scoreboard pages forward and back
    Given the scoreboard has 30 players with deaths from 1 to 30
    When the player "Alex" opens the menu "rank_deaths"
    Then the item in slot 10 is "Jogador30"
    And the open menu has the item "Próxima página"
    And the open menu does not have the item "Página anterior"
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu is "rank_deaths:2"
    And the item in slot 10 is "Jogador02"
    And the item in slot 16 is "Jogador01"
    And the open menu has the item "Página anterior"
    And the open menu does not have the item "Próxima página"
    When the player "Alex" clicks the item "Página anterior"
    Then the open menu is "rank_deaths"
    And the item in slot 10 is "Jogador30"

  Scenario: clicking a scoreboard row does nothing beyond reading
    Given the row of "Alex" on the scoreboard has time "60", mobs "1" and blocks "2"
    When the player "Alex" opens the menu "rank_playtime"
    And the player "Alex" clicks the item "Alex"
    Then the response is ok
    And the message mentions "só leitura"

  # --- profession charisma ---------------------------------------------------

  # The truth of charisma lives in the NDSProfessions plugin, and the ranking arrives in the body of
  # the CLICK. The screen belongs to the Scoreboard — each player's profession is only seen here.
  Scenario: the scoreboard ranks profession charisma and shows each one's profession
    When the player "Alex" opens the menu "ranks" with three players
    And the player "Alex" clicks the item "Carisma de profissão" with the professions ranking
    Then the open menu is "rank_professions"
    # Level 12 ahead of level 6, and the tiebreaker is charisma: TaldoJovis has more
    # charisma than UkesleyJ at the SAME level, so comes first.
    And the item "Alex" appears before "TaldoJovis"
    And the item "TaldoJovis" appears before "UkesleyJ"
    And the lore of the item "TaldoJovis" mentions "Agricultor"
    And the lore of the item "TaldoJovis" mentions "Nível: 6"
    And the lore of the item "TaldoJovis" mentions "999"
    And the lore of the item "Alex" mentions "Este é você."
    And the item "TaldoJovis" has the head of "TaldoJovis"

  Scenario: nobody with a profession is an honest empty list
    When the player "Alex" opens the menu "ranks" without a profession
    And the player "Alex" clicks the item "Carisma de profissão" without a professions ranking
    Then the open menu is "rank_professions"
    And the open menu has the item "Ninguém ainda"

  # Clicking ANOTHER person's row opens their trail: the ranking already brings level and
  # charisma, and "quem é essa pessoa?" is the question the row provokes. The
  # comparison lives INSIDE the trail ("Comparar comigo"), so it remains one
  # click away and the name travels in the SCREEN ID — no hidden state.
  Scenario: clicking a ranking row opens the player's trail
    When the player "Alex" opens the menu "ranks" with three players
    And the player "Alex" clicks the item "Carisma de profissão" with the professions ranking
    And the player "Alex" clicks the item "TaldoJovis" with the professions ranking
    Then the response is ok
    And the open menu is "professions_trail:TaldoJovis"
    And the lore of the item "Trilha de TaldoJovis" mentions "Nível: 6"
    When the player "Alex" clicks the item "Comparar comigo" with the profession
    Then the open menu is "professions_compare:Alex:TaldoJovis"
    And the lore of the item "TaldoJovis" mentions "Agricultor"
