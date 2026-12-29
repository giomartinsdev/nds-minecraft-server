Feature: Topic poll
  Each poll has its own options and votes. The OWNER (who created it) manages everything
  inside the poll: adds options, hides the count and extends the
  deadline. One vote per player PER poll, changeable — changing your mind means clicking
  another option; there is no "remove vote" button. The count is derived from
  `poll_votes` on every read — there is no counter column, so changing the
  vote fixes itself.

  Background:
    Given a test server with the seed applied

  Scenario: the empty poll opens without breaking
    When the player "Alex" opens the menu "poll:mayor"
    Then the response is 200
    And the open menu has the title "&e&lEnquete &8› &e&lEnquetes"
    And the lore of the item "Enquete" mentions "Melhor mob do servidor"

  Scenario: the owner sees the controls inside the poll
    When the player "Alex" opens the menu "poll:mayor"
    Then the open menu has the item "Adicionar opção"
    And the open menu has the item "Contagem visível"
    And the open menu has the item "Prazo: +1 dia"
    And the open menu has the item "Prazo: +7 dias"
    And the open menu has the item "Apagar enquete"

  Scenario: non-owners do not see the controls
    When the player "Bia" opens the menu "poll:mayor"
    Then the response is 200
    And the open menu does not have the owner control

  Scenario: the admin acts as owner in any poll
    When the admin "PedroDkk" opens the menu "poll:mayor"
    Then the open menu has the item "Adicionar opção"

  Scenario: any player can vote
    Given the poll "mayor" has the option "Zumbi"
    When the player "Bia" opens the menu "poll:mayor"
    And the player "Bia" clicks the option "Zumbi"
    Then the response is ok
    And the response plays the sound "entity.arrow.hit_player"
    And the message mentions "registrado"
    And the option for "Zumbi" has 1 vote
    And the option for "Zumbi" is glowing

  Scenario: voting twice on the same option does not count twice
    Given the poll "mayor" has the option "Zumbi"
    When the player "Bia" votes for "Zumbi"
    And the player "Bia" votes for "Zumbi"
    Then the response is ok
    And the message mentions "já"
    And the option for "Zumbi" has 1 vote
    And the votes table has 1 row of "Bia"

  Scenario: changing the vote moves the vote to the other option
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    When the player "Bia" votes for "Zumbi"
    And the player "Bia" votes for "Esqueleto"
    Then the option for "Zumbi" has 0 votes
    And the option for "Zumbi" is not glowing
    And the option for "Esqueleto" has 1 vote
    And the option for "Esqueleto" is glowing
    And the votes table has 1 row of "Bia"

  Scenario: the most voted appears first
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    When the player "Bia" votes for "Esqueleto"
    Then "Esqueleto" appears before "Zumbi"

  Scenario: a repeated option is not added twice
    Given the poll "mayor" has the option "Zumbi"
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Adicionar opção"
    Then the response closes the menu
    When the player "Alex" types "Zumbi" at the prompt "poll_option"
    Then the response is ok
    And the message mentions "já existia"
    And the open menu has only one option for "Zumbi"

  Scenario: the owner adds an option through the chat prompt
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Adicionar opção"
    Then the response asks for text in chat
    When the player "Alex" types "Creeper" at the prompt "poll_option"
    Then the response is ok
    And the message mentions "adicionada"
    And the open menu has the option for "Creeper"
    And the option for "Creeper" has 0 votes

  Scenario: an option that is too long is rejected
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Adicionar opção"
    And the player "Alex" types "uma opção que passa do limite de trinta e dois caracteres" at the prompt "poll_option"
    Then the response is not ok
    And the message mentions "longa demais"
    And the poll list has 1 poll

  Scenario: non-owners cannot add an option
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Adicionar opção"
    When the player "Bia" tries to click the key "poll.add" of the menu "poll:mayor"
    Then the response is not ok
    And the message mentions "dono"

  Scenario: the owner hides the count and the numbers disappear
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    And the player "Bia" votes for "Esqueleto"
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Contagem visível"
    Then the response is ok
    And the message mentions "escondida"
    And the result of the poll "mayor" is hidden in the database
    When the player "Bia" opens the menu "poll:mayor"
    Then the option for "Zumbi" does not show the count
    And the option for "Esqueleto" does not show the count

  Scenario: with suspense enabled voting still works
    Given the poll "mayor" has its results hidden
    And the poll "mayor" has the option "Zumbi"
    When the player "Bia" opens the menu "poll:mayor"
    And the player "Bia" clicks the option "Zumbi"
    Then the response is ok
    And the option for "Zumbi" does not show the count
    And the votes table has 1 row of "Bia"

  Scenario: with suspense enabled the order does not reveal the result
    Given the poll "mayor" has its results hidden
    And the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    When the player "Bia" votes for "Esqueleto"
    Then "Zumbi" appears before "Esqueleto"

  Scenario: the owner shows the count again
    Given the poll "mayor" has its results hidden
    And the poll "mayor" has the option "Zumbi"
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Contagem escondida"
    Then the response is ok
    And the message mentions "visível"
    And the result of the poll "mayor" is visible in the database

  Scenario: extending adds time, it does not replace it
    Given the poll "mayor" ends in 2 hours
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Prazo: +1 dia"
    Then the response is ok
    And the message mentions "estendido"
    And the deadline of the poll "mayor" ends after 2 hours

  Scenario: extending a poll with no deadline sets the deadline
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Prazo: +7 dias"
    Then the response is ok
    And the deadline of the poll "mayor" ends after 167 hours

  Scenario: after the end voting is rejected
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has already ended
    When the player "Bia" opens the menu "poll:mayor"
    And the player "Bia" clicks the option "Zumbi"
    Then the response is not ok
    And the message mentions "encerrada"
    And the votes table has 0 row of "Bia"

  Scenario: once ended, the count becomes public
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has its results hidden
    And the poll "mayor" has already ended
    When the player "Bia" opens the menu "poll:mayor"
    Then the option for "Zumbi" has 0 votes

  Scenario: extending an ended poll reopens it
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has already ended
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Prazo: +1 dia"
    Then the response is ok
    And the message mentions "reaberta"
    When the player "Bia" opens the menu "poll:mayor"
    And the player "Bia" clicks the option "Zumbi"
    Then the response is ok
    And the option for "Zumbi" has 1 vote

  Scenario: different polls do not share options or votes
    Given the poll "mayor" has the option "Zumbi"
    And a poll "building" called "Melhor bloco do servidor"
    And the poll "building" has the option "Zumbi"
    When the player "Bia" votes for "Zumbi"
    Then the option for "Zumbi" has 1 vote
    When the player "Bia" opens the menu "poll:building"
    Then the option for "Zumbi" has 0 votes

  Scenario: an option that does not exist is rejected
    Given a menu "quebrado" with the item in slot 0 voting for the option 999
    When the player "Alex" opens the menu "quebrado"
    And the player "Alex" clicks slot 0
    Then the response is not ok
    And the message mentions "não existe"

  Scenario: any player creates their own poll
    When the player "Bia" opens the menu "polls"
    And the player "Bia" clicks the item "Criar enquete"
    Then the response asks for text in chat
    When the player "Bia" types "Melhor comida do servidor" at the prompt "poll_title"
    Then the response is ok
    And the message mentions "criada"
    And the open menu is "poll:melhor-comida-do-servidor"
    And the open menu has the item "Adicionar opção"

  Scenario: answering "cancelar" creates nothing
    When the player "Bia" opens the menu "polls"
    And the player "Bia" clicks the item "Criar enquete"
    And the player "Bia" types "cancelar" at the prompt "poll_title"
    Then the response is ok
    And the message mentions "Nada foi criado"
    And the poll list has 1 poll

  Scenario: a name that is too long is rejected
    When the player "Bia" opens the menu "polls"
    And the player "Bia" clicks the item "Criar enquete"
    And the player "Bia" types "um nome de enquete que definitivamente passa do limite de quarenta e oito caracteres permitidos" at the prompt "poll_title"
    Then the response is not ok
    And the message mentions "longo demais"
    And the poll list has 1 poll

  Scenario: hovering over the option shows who voted
    Given the poll "mayor" has the option "Zumbi"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    And "Caio" has already voted for the option "Zumbi" of the poll "mayor"
    When the player "Alex" opens the menu "poll:mayor"
    Then the lore of the item "Zumbi" mentions "Bia"
    And the lore of the item "Zumbi" mentions "Caio"

  Scenario: an option with no votes says nobody voted
    Given the poll "mayor" has the option "Zumbi"
    When the player "Alex" opens the menu "poll:mayor"
    Then the lore of the item "Zumbi" mentions "Ninguém votou"

  Scenario: with suspense enabled the lore does not reveal who voted
    Given the poll "mayor" has its results hidden
    And the poll "mayor" has the option "Zumbi"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    When the player "Alex" opens the menu "poll:mayor"
    Then the lore of the item "Zumbi" does not mention "Bia"
    And the lore of the item "Zumbi" does not mention "Quem votou"

  Scenario: once ended, the lore shows who voted even with suspense
    Given the poll "mayor" has its results hidden
    And the poll "mayor" has the option "Zumbi"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    And the poll "mayor" has already ended
    When the player "Alex" opens the menu "poll:mayor"
    Then the lore of the item "Zumbi" mentions "Bia"

  Scenario: many people voting does not overflow the lore
    Given the poll "mayor" has the option "Zumbi"
    And 12 players have already voted for the option "Zumbi" of the poll "mayor"
    When the player "Alex" opens the menu "poll:mayor"
    Then the lore of the item "Zumbi" mentions "Votante01"
    And the lore of the item "Zumbi" mentions "e mais 2"
    And the lore of the item "Zumbi" does not mention "Votante12"

  Scenario: the owner deletes the poll and the votes go with it
    Given the poll "mayor" has the option "Zumbi"
    And "Bia" has already voted for the option "Zumbi" of the poll "mayor"
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Apagar enquete"
    Then the response asks for text in chat
    And the prompt expects the text "confirmar"
    When the player "Alex" types "confirmar" at the prompt "poll_delete"
    Then the response is ok
    And the message mentions "apagada"
    And the poll list has 0 polls
    And the votes table has 0 row of "Bia"

  Scenario: a word other than confirmar cancels deletion
    Given the poll "mayor" has the option "Zumbi"
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Apagar enquete"
    And the player "Alex" types "talvez" at the prompt "poll_delete"
    Then the response is ok
    And the message mentions "Cancelado"
    And the poll list has 1 poll
    And the open menu has the option for "Zumbi"

  Scenario: non-owners cannot delete
    When the player "Bia" tries to click the key "poll.delete" of the menu "poll:mayor"
    Then the response is not ok
    And the message mentions "dono"
    And the poll list has 1 poll

  Scenario: the admin deletes any poll
    Given the poll "mayor" has the option "Zumbi"
    When the admin "PedroDkk" opens the menu "poll:mayor"
    And the admin "PedroDkk" clicks the item "Apagar enquete"
    And the player "PedroDkk" types "confirmar" at the prompt "poll_delete"
    Then the response is ok
    And the poll list has 0 polls

  Scenario: deleting an ended poll removes the pending announcement
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has already ended
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Apagar enquete"
    And the player "Alex" types "confirmar" at the prompt "poll_delete"
    Then the response is ok
    When the plugin fetches the pending announcements
    Then the announcement queue is empty

  Scenario: deleting twice says it no longer exists
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Apagar enquete"
    And the player "Alex" types "confirmar" at the prompt "poll_delete"
    Then the response is ok
    When the player "Alex" tries to click the key "poll.delete" of the menu "poll:mayor"
    Then the response is not ok
    And the message mentions "não existe"

  Scenario: opening an already deleted poll does not break
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the item "Apagar enquete"
    And the player "Alex" types "confirmar" at the prompt "poll_delete"
    Then the response is ok
    When the player "Alex" opens the menu "poll:mayor"
    Then the response is 200

  # The form is the drawing of the button that opens a text prompt (anvil).
  Scenario: the create poll button uses the pack's form
    When the player "Alex" opens the menu "polls"
    Then the item named "Criar enquete" uses the model "icons/formulario"
    And the model "icons/formulario" exists in the resource pack
