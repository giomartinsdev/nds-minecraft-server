Feature: The v2 menu is the same screen served on another surface
  /nds does not invent a second source of truth: it reads `nds`/`ndsa`
  from the same chest menu tables and returns the click on the same /v1/click. The
  plugin only swaps the surface (form on Bedrock, dialog on Java).

  Background:
    Given a test server with the seed applied

  Scenario: the player entry has the 3x3 grid of cards
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the open menu is "nds"
    And the open menu has the item "Perfil"
    And the open menu has the item "Placar"
    And the open menu has the item "Loja"
    And the open menu has the item "Coins"
    And the open menu has the item "Baú Virtual"

  Scenario: Rankings opens the scoreboard that already exists
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Placar"
    Then the response is ok
    And the open menu is "ranks"

  Scenario: "Loja" opens the submenu with "Minha Loja" and "Demais Lojas"
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Loja"
    Then the response is ok
    And the open menu is "nds_shop"
    And the open menu has the item "Minha Loja"
    And the open menu has the item "Demais Lojas"

  Scenario: the v2 admin central has the three requested controls
    When the admin "PedroDkk" opens the menu "ndsa"
    Then the response is 200
    And the open menu is "ndsa"
    And the open menu has the item "Módulos ativos"
    And the open menu has the item "Enquetes"
    # The `hearts` module is born disabled: the row exists in the database, but the kernel
    # hides the key — and v2 uses the SAME key as v1.
    And the open menu does not have the key "admin.hearts"

  # The /ndsa gate is in Paper, but the API does not trust that: the client
  # can request the screen directly. Closing here is what makes the staff panel staff.
  Scenario: the v2 admin entry does not open for a regular player
    When the player "Alex" opens the menu "ndsa"
    Then the response is 403

  # Without the `hearts` module enabled, the row disappears from the render — the key stays in the
  # database and the plugin keeps intercepting `main.hearts` when it is enabled.
  Scenario: v2's heart is the same local key as v1's
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the open menu does not have the key "main.hearts"
