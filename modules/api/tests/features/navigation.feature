Feature: Close and back on every screen

  A menu with no exit traps the player. Before this the buttons were inconsistent:
  the polls list had no "Fechar", the profile had no "Voltar". The rule
  is now a single one:

    - "Fechar" exists on every screen except the home, and closes the menu.
    - "Voltar" exists on every screen except the home, and goes up ONE level.

  Why "one level" and not "to the home": on the top screens (polls, profile)
  going up one level IS the home. On the deep screens (a poll, the detail view,
  the admin polls panel) going straight to the home would erase the natural path —
  someone inside a poll wants to go back to the polls list, not
  start over. From any screen you reach the home by clicking "Voltar" repeatedly.
  The admin central is a root like the home: from it you go down, to it you go back.

  The home has no "Voltar" because there is nowhere to go back to: a button that
  reloads the same screen looks like a defect.

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------------------- the home

  Scenario: the home has neither "Fechar" nor "Voltar"
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Fechar"
    And the open menu does not have the item "Voltar"

  # ------------------------------------------------------------- top screens

  Scenario: the polls list has "Voltar" and "Fechar"
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: going back from the polls list goes to the home
    When the player "Alex" opens the menu "polls"
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is "nds"

  Scenario: closing on the polls list closes the menu
    When the player "Alex" opens the menu "polls"
    And the player "Alex" clicks the item "Fechar"
    Then the response closes the menu

  Scenario: on the NPC's Pets screen, Voltar closes the menu
    When the player "Alex" opens the menu "pets"
    And the player "Alex" clicks the item "Voltar"
    Then the response closes the menu

  Scenario: in the Pets album opened from /nds, Voltar goes to the home
    When the player "Alex" opens the menu "pets:@nds"
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is "nds"

  Scenario: the profile has "Voltar" and "Fechar"
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: going back from the profile goes to the home
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Voltar"
    Then the open menu is "nds"

  Scenario: closing on the profile closes the menu
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Fechar"
    Then the response closes the menu

  # ---------------------------------------------------------- deep screens

  Scenario: an open poll has "Voltar" and "Fechar"
    When the player "Alex" opens the menu "poll:mayor"
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: going back from a poll goes to the list, not to the home
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is "polls"

  Scenario: closing inside a poll closes the menu
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Fechar"
    Then the response closes the menu

  Scenario: the detail view has "Voltar" and "Fechar"
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: going back from the detail view goes to the profile, not to the home
    When the player "TaldoJovis" opens the menu "profile" with the statistics
    And the player "TaldoJovis" clicks the item "Mobs mortos" with the statistics
    And the player "TaldoJovis" clicks the item "Voltar"
    Then the open menu is "profile"

  # ------------------------------------------------------------ admin central

  Scenario: the admin central has "Fechar" and the polls panel has "Voltar"
    When the player "PedroDkk" opens the menu "admin"
    Then the open menu has the item "Fechar"
    And the open menu does not have the item "Voltar"
    When the player "PedroDkk" opens the menu "admin_polls"
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: going back from the polls panel goes to the central
    When the player "PedroDkk" opens the menu "admin_polls"
    And the player "PedroDkk" clicks the item "Voltar"
    Then the open menu is "admin"

  Scenario: the admin polls panel has the create button
    When the player "PedroDkk" opens the menu "admin_polls"
    Then the open menu has the item "Nova enquete"
