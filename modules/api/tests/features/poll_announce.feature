Feature: End-of-poll announcement

  A poll ends in silence: the clock passes `ends_at`, the count becomes
  public, and only the owner finds out. The voters — who are the reason the poll
  exists — never learn the result, and the whole server loses the only
  collective event it has.

  The announcement is the chat broadcast, done by the plugin (only it has an audience). The API
  delivers the LINE and stores `announced_at`: the same end is announced only once,
  even if the plugin restarts in the middle of it.

  The notice in the inbox is different from the broadcast: the broadcast is for everyone,
  the notice is for whoever voted. It is still derived from the clock — there is no
  message table.

  Background:
    Given a test server with the seed applied

  Scenario: an ended poll enters the announcement queue with the result
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    And "Caio" has already voted for the option "Zumbi" of the poll "mayor"
    And the poll "mayor" has already ended
    When the plugin fetches the pending announcements
    Then the response is 200
    And the announcement queue has 1 line
    And the announcement line mentions "Melhor mob do servidor"
    And the announcement line mentions "Zumbi"
    And the announcement line mentions "2 votos"

  Scenario: an open poll is not announced
    Given the poll "mayor" has the option "Zumbi"
    When the plugin fetches the pending announcements
    Then the response is 200
    And the announcement queue is empty

  Scenario: an ended poll with no votes does not invent a winner
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has already ended
    When the plugin fetches the pending announcements
    Then the announcement queue has 1 line
    And the announcement line mentions "sem votos"
    And the announcement line does not mention "Vencedor"

  Scenario: a tie says it is a tie, does not pick a side
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    And "Caio" has already voted for the option "Esqueleto" of the poll "mayor"
    And the poll "mayor" has already ended
    When the plugin fetches the pending announcements
    Then the announcement queue has 1 line
    And the announcement line mentions "Empate"
    And the announcement line mentions "Zumbi"
    And the announcement line mentions "Esqueleto"

  Scenario: the same end is announced only once
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has already ended
    When the plugin fetches the pending announcements
    And the plugin marks the poll "mayor" as announced
    Then the response is ok
    When the plugin fetches the pending announcements
    Then the announcement queue is empty

  Scenario: marking as announced twice does not break
    Given the poll "mayor" has already ended
    When the plugin marks the poll "mayor" as announced
    And the plugin marks the poll "mayor" as announced
    Then the response is ok

  Scenario: reopening an already announced poll announces the new end
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has already ended
    And the plugin marks the poll "mayor" as announced
    When the plugin fetches the pending announcements
    Then the announcement queue is empty
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Prazo: +1 dia"
    Then the response is ok
    And the poll "mayor" has already ended
    When the plugin fetches the pending announcements
    Then the announcement queue has 1 line

  Scenario: announcing a poll that does not exist is refused
    When the plugin marks the poll "nao-existe" as announced
    Then the response is not ok

  Scenario: the announcement queue requires the API key
    Given the poll "mayor" has already ended
    When the plugin fetches the pending announcements without the key
    Then the response is 401

  Scenario: voters are notified in the inbox even without ever opening it
    Given the poll "mayor" has the option "Zumbi"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    And the poll "mayor" has already ended
    When the player "Bia" opens the menu "nds"
    Then the lore of the item "Notificações" mentions "novidades"
    When the player "Bia" opens the menu "inbox"
    Then the open menu has the item "Enquete encerrada"
    And the lore of the item "Enquete encerrada" mentions "Zumbi"

  Scenario: a voter who already read the inbox after the end is not notified again
    Given the poll "mayor" has the option "Zumbi"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    And the poll "mayor" has already ended
    When the player "Bia" opens the menu "inbox"
    And the player "Bia" clicks the item "Marcar como lidas"
    Then the response is ok
    When the player "Bia" opens the menu "nds"
    Then the lore of the item "Notificações" does not mention "novidades"

  Scenario: the owner still knows about their own end
    Given the poll "mayor" has already ended
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Enquete encerrada"
