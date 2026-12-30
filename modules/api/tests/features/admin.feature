Feature: Admin hub
  The admin enters a HUB (the `admin` screen, static): one module per button,
  shaped like the home. Polls are the `admin_polls` module — the list of ALL
  polls, like the old panel, now one screen behind the hub. Clicking a
  row opens the poll itself, with the owner controls — the admin counts as owner
  inside it. Creating a poll uses the same prompt as any player. The hub and the
  panel are only accessible to those who have `nascerdosol.admin` — the plugin sends
  `admin: true` in the click body, and the API refuses the rest.

  Background:
    Given a test server with the seed applied

  Scenario: a regular player does not open the hub
    When the player "Alex" opens the menu "admin"
    Then the response is 403

  Scenario: a regular player does not open the polls panel
    When the player "Alex" opens the menu "admin_polls"
    Then the response is 403

  Scenario: the hub leads to the polls panel
    When the player "PedroDkk" opens the menu "admin"
    Then the response is 200
    And the open menu has the item "Enquetes"
    And the open menu has the item "Ícones"
    When the player "PedroDkk" clicks the item "Enquetes"
    Then the response is ok
    And the open menu is "admin_polls"
    And the open menu has the item "Melhor mob do servidor"
    And the open menu has the item "Nova enquete"
    And the item named "Nova enquete" uses the model "icons/formulario"

  Scenario: clicking a poll in the panel opens the poll as owner
    When the player "PedroDkk" opens the menu "admin_polls"
    And the player "PedroDkk" clicks the item "Melhor mob do servidor"
    Then the response is ok
    And the open menu is "poll:mayor"
    And the open menu has the item "Adicionar opção"

  Scenario: the admin hides the count from inside the poll
    Given the poll "mayor" has the option "Zumbi"
    And the player "Bia" votes for "Zumbi"
    When the admin "PedroDkk" opens the menu "poll:mayor"
    And the player "PedroDkk" clicks the item "Contagem visível"
    Then the response is ok
    And the message mentions "escondida"
    And the result of the poll "mayor" is hidden in the database
    When the player "Bia" opens the menu "poll:mayor"
    Then the option for "Zumbi" does not show the count

  Scenario: the hub does not have the hearts button
    When the player "PedroDkk" opens the menu "ndsa"
    Then the response is 200
    And the open menu does not have the item "Corações"
    And the open menu does not have the key "admin.hearts"

  Scenario: a regular player cannot use the panel
    # Clicking an item derived from the panel resolves BEFORE the database, but the kernel
    # refuses the entire `admin_polls` screen to non-admins — including the
    # key.
    When the player "Alex" tries to click the key "admin_polls.item.mayor" of the menu "admin_polls"
    Then the response is not ok
    And the message mentions "permissão"

  Scenario: the admin creates a new poll from the menu
    When the admin "PedroDkk" creates the poll "&e&lMelhor bloco"
    Then the response is ok
    And the response plays the sound "block.note_block.chime"
    And the message mentions "criada"
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Melhor bloco"

  Scenario: the panel pages like the poll list
    Given the admin "PedroDkk" creates "40" polls
    When the player "PedroDkk" opens the menu "admin_polls"
    Then the open menu has "28" polls
    When the player "PedroDkk" clicks the item "Próxima página"
    Then the open menu has "13" polls
    And the open menu does not have the item "Próxima página"

  Scenario: the panel lists one item per poll in the database
    Given a poll "syndic" called "Melhor bloco do servidor"
    When the player "PedroDkk" opens the menu "admin_polls"
    Then the poll list has one item per poll in the database
