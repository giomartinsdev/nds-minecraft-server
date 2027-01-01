Feature: Heart leaderboard

  Heart ownership lives in Postgres (`hearts.owners`): the plugin mirrors
  every change, so the Leaderboard also ranks offline players. What only the
  world knows — which are ACTIVE, which are SEALED and the health bonus — arrives
  in the plugin snapshot and appears on the line of whoever is online.

  ## Why this axis is not a `rank_*` in the stats module

  The other axes read the `content.player_stats` cache, which only knows whoever opened the
  profile. Heart ownership is already a real table, written by the plugin on
  every change: its ranking is not a snapshot of the last profile, it is the current
  ownership. That is why an offline player's line remains correct.

  Background:
    Given a test server with the seed applied
    And the module "hearts" is on

  Scenario: the leaderboard opens the heart ranking
    When the player "Alex" opens the menu "ranks"
    Then the open menu has the item "Corações"
    When the player "Alex" clicks the item "Corações"
    Then the open menu is "rank_hearts"
    And the open menu has the item "Voltar"

  Scenario: the ranking counts hearts and sorts from highest to lowest
    Given that "Bia" has the hearts "zombie, blaze, creeper"
    And that "Alex" has the hearts "skeleton"
    And that "PedroDkk" has no hearts
    When the player "Alex" opens the menu "rank_hearts"
    Then the item in slot 10 is "Bia"
    And the lore of the item "Bia" mentions "Corações: 3"
    And the item in slot 16 is "Alex"
    And the lore of the item "Alex" mentions "Corações: 1"
    And the lore of the item "Alex" mentions "Este é você."
    And the open menu does not have the item "PedroDkk"

  Scenario: the snapshot adds active, sealed and health bonus
    Given that "Bia" has the hearts "zombie, blaze, creeper"
    When the player "Alex" opens the menu "rank_hearts" with the portrait
    Then the lore of the item "Bia" mentions "Corações: 3"
    And the lore of the item "Bia" mentions "Ativos: 1"
    And the lore of the item "Bia" mentions "Selados: 2"
    And the lore of the item "Bia" mentions "Bônus: +2 HP"

  Scenario: a leaderboard with no hearts at all is a warning
    When the player "Alex" opens the menu "rank_hearts"
    Then the open menu has the item "Ninguém ainda"
    And the lore of the item "Ninguém ainda" mentions "Nenhum coração saiu"

  Scenario: the heart leaderboard pages and goes back
    Given "40" players have hearts
    When the player "Alex" opens the menu "rank_hearts"
    Then the open menu has "28" players in the hearts scoreboard
    And the item in slot 52 is "Próxima página"
    And the item in slot 52 uses a control banner
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu is "rank_hearts:2"
    And the open menu has "12" players in the hearts scoreboard
    And the open menu does not have the item "Próxima página"
    And the item in slot 51 is "Página anterior"
    And the item in slot 51 uses a control banner
    When the player "Alex" clicks the item "Página anterior"
    Then the open menu is "rank_hearts"
    And the open menu has "28" players in the hearts scoreboard
