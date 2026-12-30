Feature: The plugin renders what the API sends
  The Minecraft plugin is dumb on purpose: it asks for the menu, draws the slots
  and returns the click. Whoever decides what appears in each slot is the API, reading the
  `screens` and `screen_items` tables. A new menu is an INSERT, not a jar
  deploy.

  Background:
    Given a test server with the seed applied

  Scenario: the main menu uses the title and size from the database
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the open menu is "nds"
    And the open menu has the title "&6☀ &e&lNascer do Sol &8› &fMenu"
    And the open menu has 54 slots

  Scenario: the Coins item opens the NDSCoin screen
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Coins"
    Then the response is 200
    And the response is ok
    And the open menu is "ndscoin"

  Scenario: the close item closes without opening another menu
    When the player "Alex" opens the menu "polls"
    And the player "Alex" clicks the item "Fechar"
    Then the response is ok
    And the response closes the menu
    And the response does not open a menu

  # The "Como funciona" book explained the voting model — and sat on the HOME, where
  # nobody is voting. Whoever opens the home sees polls, shop, ranking; the
  # explanation belongs on the polls screen, next to what it explains.
  Scenario: the home has no voting book
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Como funciona"

  Scenario: the polls book stays on the polls tab
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Como funciona"

  # The hearts module is born OFF: the row exists in the seed, but the kernel
  # hides it while the admin does not release the mechanic.
  Scenario: the home has no hearts button with the module disabled
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Corações"
    And the open menu does not have the key "main.hearts"

  Scenario: clicking a filler slot does nothing
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks slot 0
    Then the response is 200
    And the response is not ok
    And the message mentions "vazio"

  Scenario: a nonexistent menu is 404
    When the player "Alex" opens the menu "nao_existe"
    Then the response is 404

  Scenario: the old v2 ids no longer exist
    # /nds is the single entry; the `v2` suffix left the database and no link can
    # keep pointing to it.
    When the player "Alex" opens the menu "ndsv2"
    Then the response is 404
    When the player "Alex" opens the menu "ndsv2_shop"
    Then the response is 404

  Scenario: without the API key nothing is served
    When I request the menu "nds" without the API key
    Then the response is 401

  Scenario: the wrong API key is refused
    When I request the menu "nds" with the wrong API key
    Then the response is 401

  Scenario: an invalid uuid is 400
    When I request the menu "nds" with the uuid "nao-e-uuid"
    Then the response is 400

  Scenario: a new menu is just an INSERT
    Given a menu "extra" defined only in the database with the item in slot 13 opening "nds"
    When the player "Alex" opens the menu "extra"
    Then the response is 200
    And the open menu has the title "&aExtra"
    And the item in slot 13 has the action "open"

  Scenario: the player placeholder is resolved in the lore
    Given a menu "extra" with the item in slot 13 showing the player's name
    When the player "Alex" opens the menu "extra"
    Then the lore of slot 13 mentions "Alex"

  Scenario: the click can come from the item key, not only from the slot
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the key of slot 1
    Then the response is ok
    And the open menu is "profile"
