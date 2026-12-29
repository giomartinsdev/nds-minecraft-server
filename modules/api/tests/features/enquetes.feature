Feature: Poll list
  Voting became a POLL: each poll is a row in the `polls` table, created
  by any player, with the options the owner defines. Registering a new one is
  an INSERT (or a click on the "Criar enquete" button), never a jar deploy.

  Background:
    Given a test server with the seed applied

  Scenario: the main menu has the agreed items
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the open menu has the item "Perfil"
    And the open menu has the item "Placar"
    And the open menu has the item "Loja"
    And the open menu has the item "Coins"
    # Admin left the home: the module has its own door (/ndsa) and the player
    # no longer sees admin stuff in the menu.
    And the open menu does not have the item "Painel do admin"
    And the open menu does not have the item "Minha loja"
    And the open menu has the item "VoiceMobile"
    And the open menu has the item "Baú Virtual"
    And the open menu does not have the item "Profissões"
    And the open menu does not have the item "Guildas"
    And the open menu does not have the item "Enquetes"

  Scenario: the poll list opens through its own screen
    When the player "Alex" opens the menu "polls"
    Then the response is 200
    And the open menu is "polls"

  Scenario: the list shows the seeded poll
    When the player "Alex" opens the menu "polls"
    Then the response is 200
    And the open menu has the item "Melhor mob do servidor"

  Scenario: clicking a poll opens that poll's screen
    When the player "Alex" opens the menu "polls"
    And the player "Alex" clicks the item "Melhor mob do servidor"
    Then the response is ok
    And the open menu is "poll:mayor"
    And the open menu has the title "&e&lEnquete &8› &e&lEnquetes"

  Scenario: the list shows the deadline when there is an end date
    Given the poll "mayor" ends in 2 hours
    When the player "Alex" opens the menu "polls"
    Then the lore of the item "Melhor mob do servidor" mentions "Encerra em"

  Scenario: without an end date the list does not invent a deadline
    When the player "Alex" opens the menu "polls"
    Then the lore of the item "Melhor mob do servidor" mentions "Sem prazo"

  Scenario: the list says how many options the poll has
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    When the player "Alex" opens the menu "polls"
    Then the lore of the item "Melhor mob do servidor" mentions "2"

  Scenario: a new poll registered in the database appears in the list
    Given a poll "syndic" called "Melhor bloco do servidor"
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Melhor bloco do servidor"

  Scenario: "Profissões" opens the real screen, not a warning
    # The screen no longer has a door in /nds: the villager in the cabin is the entrance. The
    # screen itself still responds by direct id.
    When the player "Alex" opens the menu "professions"
    Then the response is 200
    And the open menu is "professions"
