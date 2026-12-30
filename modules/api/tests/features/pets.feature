Feature: Pets in /nds without a door to the shop

  The player swaps, activates, deactivates, and renames pets they already have through /nds.
  Buying pets remains exclusive to the villager at spawn: in the album opened
  by /nds the old "Loja de Pets" button becomes a warning pointing to the NPC,
  and clicking it does not open the shop.

  Background:
    Given a test server with the seed applied

  Scenario: /nds has the Pets door that opens the album in management mode
    Given the player "Alex" has a pet "capivara" named "Capy" active
    When the player "Alex" opens the menu "nds"
    Then the item in slot 43 is "Pets"
    When the player "Alex" clicks the item "Pets"
    Then the open menu is "pets:@nds"
    And the open menu has the item "Capy"
    And the open menu has the item "Loja no spawn"
    And the open menu does not have the item "Loja de Pets"
    And the open menu has the item "Voltar"

  Scenario: clicking the shop warning inside the /nds album does not open the shop
    Given the player "Alex" has a pet "capivara" named "Capy" active
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Pets"
    And the player "Alex" clicks the item "Loja no spawn"
    Then the open menu is not "pets_shop"
    And the message mentions "spawn"

  Scenario: the pet opened via /nds swaps and returns to the /nds album
    Given the player "Alex" has a pet "capivara" named "Capy" active
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Pets"
    And the player "Alex" clicks the item "Capy"
    Then the open menu is "pets_manage:@nds:pet-1"
    And the open menu has the item "Desativar pet"
    When the player "Alex" clicks the item "Desativar pet"
    Then the response returns the command "pets desequipar pet-1"
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is "pets:@nds"

  Scenario: pagination of the album opened via /nds preserves the origin
    Given the player "Alex" has 46 pets in the portrait
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Pets"
    Then the open menu is "pets:@nds"
    And the open menu has the item "Pet 01"
    And the open menu does not have the item "Loja de Pets"
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu is "pets:@nds:2"
    And the open menu has the item "Pet 46"
    And the open menu does not have the item "Loja de Pets"
    When the player "Alex" clicks the item "Página anterior"
    Then the open menu is "pets:@nds"
    And the open menu has the item "Pet 01"

  Scenario: the NPC screen keeps the pet shop
    Given the player "Alex" has a pet "capivara" named "Capy" active
    When the player "Alex" opens the menu "pets"
    Then the open menu has the item "Loja de Pets"
    When the player "Alex" clicks the item "Loja de Pets"
    Then the open menu is "pets_shop"
