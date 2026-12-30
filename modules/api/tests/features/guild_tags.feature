Feature: The guild tag in the TAB

  Everything about guilds lives in the /nds screens: creating, inviting, chatting, choosing
  the tag, the admin panel, and the ranking. The only thing a chest does not draw is the
  TAB line — PlaceholderAPI asks by UUID, and the API replies with the tag
  map.

  Only the tag the player decided to show goes out through here: no guild, no role,
  no members, no conversation.

  Background:
    Given a test server with the seed applied

  Scenario: the map includes only those who chose to show it
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" received the admin tag "VIP"
    And "Bia" chose the tag "VIP"
    When the plugin fetches the guild tags
    Then the guild tags include "Bia" with "VIP"
    And the guild tags do not include "Alex"

  Scenario: whoever removed the tag disappears from the map
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" received the admin tag "VIP"
    And "Bia" chose the tag "VIP"
    And "Bia" chose the tag ""
    When the plugin fetches the guild tags
    Then the guild tags do not include "Bia"

  Scenario: the map does not expose guild or members
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" received the admin tag "VIP"
    And "Bia" chose the tag "VIP"
    When the plugin fetches the guild tags
    Then the guild tags do not mention "Lobos"

  Scenario: /nds guild completes with the tags of active guilds
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    When the plugin fetches the guild tags
    Then the autocomplete for "/nds guild" includes "LOB"
    And the autocomplete for "/nds guild" includes "COR"

  Scenario: an inactive guild leaves autocomplete
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Configurações"
    And the player "Alex" clicks the item "Inativar guilda"
    And the player "Alex" types "INATIVAR" at the prompt "guild_deactivate"
    And the plugin fetches the guild tags
    Then the autocomplete for "/nds guild" does not include "LOB"

  # The tag color belongs to the GUILD, not the player: the owner (or a
  # co-leader) paints it, and every member who shows the tag sees the same color. The color travels in the TAB
  # map only when the plugin ASKS for it (`colors=1`) — an old plugin keeps
  # receiving the raw tag instead of drawing "&c" in the list.
  Scenario: the owner paints the tag and all members see the same color
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Alex" chose the tag "LOB"
    And "Bia" chose the tag "LOB"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    And the player "Alex" clicks the item "Cor da tag"
    Then the open menu is "tag_colors"
    And the open menu has the item "Vermelho"
    When the player "Alex" clicks the item "Vermelho"
    Then the response is ok
    And the message mentions "da guilda"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    Then the lore of the item "Cor da tag" mentions "Vermelho"
    When the player "Alex" clicks the item "Cor da tag"
    Then the lore of the item "Vermelho" mentions "em uso"
    When the plugin fetches the colored guild tags
    Then the guild tags include "Alex" with "&cLOB"
    And the guild tags include "Bia" with "&cLOB"

  Scenario: the co-leader paints the guild tag
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    And "Bia" chose the tag "LOB"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Tags"
    And the player "Bia" clicks the item "Cor da tag"
    And the player "Bia" clicks the item "Dourado"
    Then the response is ok
    When the plugin fetches the colored guild tags
    Then the guild tags include "Bia" with "&6LOB"

  Scenario: a regular member does not paint the guild tag
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" chose the tag "LOB"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Tags"
    And the player "Bia" clicks the item "Cor da tag"
    Then the open menu has the item "Sem permissão"
    And the lore of the item "Sem permissão" mentions "co-líder"
    When the player "Bia" tries to click the key "tags.color.red" of the menu "tag_colors"
    Then the response is not ok
    And the message mentions "co-líder"

  # The old per-player color no longer rules: the map paints the admin tag
  # white even if the player's historical row says "red".
  Scenario: the admin tag is always white
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Alex" chose the tag "LOB"
    And "Alex" painted the tag "red"
    And "Alex" received the admin tag "VIP"
    And "Alex" chose the tag "VIP"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    And the player "Alex" clicks the item "Cor da tag"
    Then the open menu has the item "Tag de admin"
    And the lore of the item "Tag de admin" mentions "sempre branca"
    When the player "Alex" tries to click the key "tags.color.red" of the menu "tag_colors"
    Then the response is not ok
    And the guild "Lobos" has the color ""
    When the plugin fetches the colored guild tags
    Then the guild tags include "Alex" with "&fVIP"

  Scenario: the old plugin keeps receiving the raw tag
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Alex" chose the tag "LOB"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    And the player "Alex" clicks the item "Cor da tag"
    And the player "Alex" clicks the item "Vermelho"
    When the plugin fetches the guild tags
    Then the guild tags include "Alex" with "LOB"

  Scenario: with no tag chosen the color button explains instead of painting
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    And the player "Alex" clicks the item "Cor da tag"
    Then the open menu has the item "Nenhuma tag escolhida"

  Scenario: switching tags shows the new tag's guild color
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    And "Alex" is a member of the guild "Corvos"
    And "Alex" chose the tag "LOB"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    And the player "Alex" clicks the item "Cor da tag"
    And the player "Alex" clicks the item "Vermelho"
    Then the response is ok
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Tags"
    And the player "Alex" clicks the item "[COR]"
    Then the response is ok
    When the plugin fetches the colored guild tags
    Then the guild tags include "Alex" with "&fCOR"

  # The per-player color stays in the database as history: on boot, a guild without a color
  # inherits the MOST USED color among active members who show its tag. Whoever already
  # has a color is never overwritten.
  Scenario: the old per-player color migrates to the guild
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Caio" is a member of the guild "Lobos"
    And "Alex" chose the tag "LOB"
    And "Bia" chose the tag "LOB"
    And "Caio" chose the tag "LOB"
    And "Alex" painted the tag "gold"
    And "Bia" painted the tag "red"
    And "Caio" painted the tag "red"
    When the database schema is applied again
    Then the guild "Lobos" has the color "red"

  Scenario: backfill does not overwrite a guild that already has a color
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" chose the tag "LOB"
    And "Bia" painted the tag "red"
    And the guild "Lobos" is painted with "blue"
    When the database schema is applied again
    Then the guild "Lobos" has the color "blue"
