Feature: My profile and player statistics

  The profile used to be a "em breve" item: it opened a message and the main menu lore
  showed votes — which is a matter for voting, not the profile. Whoever is on the
  home screen is not voting, so the number there is confusing noise.

  Now the profile is a SCREEN. It shows, around the center, one statistic category
  per item: time played, mobs killed, blocks mined, blocks
  placed, deaths, and distance walked. Each item can
  have a "destaque" — the mob most killed, the block most mined — so the
  big number is not just a number.

  Where the numbers come from: the PLUGIN is the only one that knows. Paper stores the
  player's statistics, the API has no way to read the world. So the plugin sends
  the statistics along with the menu request, and the API only draws what it received.
  Nothing is saved to the database: the number is always from the instant of the click, never
  grows stale waiting for synchronization.

  Background:
    Given a test server with the seed applied

  # ---------------------------------------------------------------- the menu lore

  Scenario: the profile in the main menu does not talk about voting
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the lore of the item "Perfil" does not mention "Votos"

  Scenario: the profile in the main menu still says who the player is
    When the player "Alex" opens the menu "nds"
    Then the lore of the item "Perfil" mentions "Jogador"
    And the lore of the item "Perfil" mentions "Alex"

  Scenario: clicking "Perfil" opens the profile screen
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Perfil"
    Then the response is ok
    And the open menu is "profile"

  # ------------------------------------------------------- the screen without numbers

  Scenario: the profile screen opens even without the plugin sending statistics
    When the player "Alex" opens the menu "profile"
    Then the response is 200
    And the open menu is "profile"
    And the open menu has the item "Tempo jogado"

  Scenario: without statistics the profile shows zero, not a hole
    When the player "Alex" opens the menu "profile"
    Then the lore of the item "Tempo jogado" mentions "0"
    And the lore of the item "Mobs mortos" mentions "0"
    And the lore of the item "Blocos minerados" mentions "0"

  Scenario: the profile shows all categories combined
    When the player "Alex" opens the menu "profile"
    Then the open menu has the item "Tempo jogado"
    And the open menu has the item "Mobs mortos"
    And the open menu has the item "Blocos minerados"
    And the open menu has the item "Itens usados"
    And the open menu has the item "Mortes"
    And the open menu has the item "Distância andada"

  # ---------------------------------------------------------- the screen with numbers

  Scenario: the statistics sent by the plugin appear formatted
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the lore of the item "Tempo jogado" mentions "18h 2m"
    And the lore of the item "Mobs mortos" mentions "2.216"
    And the lore of the item "Blocos minerados" mentions "10.750"
    And the lore of the item "Mortes" mentions "2"
    And the lore of the item "Itens usados" mentions "16.966"

  Scenario: the big number is readable, with a thousands separator
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the lore of the item "Mobs mortos" does not mention "2216"
    And the lore of the item "Mobs mortos" mentions "1.794"

  Scenario: the profile shows the highlight, not just the total
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the lore of the item "Mobs mortos" mentions "Enderman"
    And the lore of the item "Blocos minerados" mentions "Stone"
    And the lore of the item "Blocos minerados" mentions "3.647"

  Scenario: distance is converted from centimeters to a readable unit
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the lore of the item "Distância andada" mentions "km"

  Scenario: the profile does not draw the head
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the profile has no head

  # -------------------------------------------------------------------- edges

  Scenario: a zero number does not become an invented highlight
    When the player "Bia" opens the menu "profile" with zeroed statistics
    Then the lore of the item "Mobs mortos" mentions "0"
    And the lore of the item "Mobs mortos" does not mention "mais morto"

  Scenario: one extra second does not become one extra hour
    When the player "Bia" opens the menu "profile" with 3599 seconds played
    Then the lore of the item "Tempo jogado" mentions "59m"

  Scenario: one player's statistics do not leak to another
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "Bia" opens the menu "profile"
    Then the lore of the item "Mobs mortos" mentions "0"
