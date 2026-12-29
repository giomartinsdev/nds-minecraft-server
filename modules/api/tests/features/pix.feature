Feature: Pix between players

  The balance lives in Postgres and the wallet is a single row. A Pix is an
  atomic transfer: the debit from the sender and the credit to the receiver
  happen in the SAME transaction. The transfer record is also the idempotency
  key — answering the same prompt twice does not move the money
  twice.

  ## Why the recipient comes from the online list

  The menu does not know UUIDs: the plugin is what knows the world, and it sends the online
  roster in the heart portrait that already travels on the home click. Choosing from the
  list avoids asking for a typed name and turning "Bia" into "bia" or into no player
  at all. Even so, Pix does not require the destination to stay online: the money
  lands in the wallet and waits for them.

  ## Why the amount is a prompt

  A click does not carry a quantity. The prompt returns the typed text and the API
  validates before opening the transaction: zero, negative, text and insufficient balance
  are rejected without touching any wallet.

  Background:
    Given a test server with the seed applied
    And the module "pix" is on

  Scenario: Pix has a single door, inside NDSCoin
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the key "main.pix"
    And the open menu does not have the item "Pix"
    When the player "Alex" opens the menu "ndscoin"
    Then the open menu has the key "ndscoin.pix"
    And the item in slot 22 is "Enviar Pix"
    And slot 20 has a weekly mission

  Scenario: in an already seeded database, Pix leaves the home and moves to the center of NDSCoin
    # Dev was seeded with Pix on the home (slot 22) and the NDSCoin door in the
    # left column (slot 20). The seed runs on every boot: the DELETE by
    # key and the INSERT by slot carry the change without erasing the text edit.
    Given a database with Pix on the home and the NDSCoin door in the left column
    When the server starts and applies the seed again
    And the player "Alex" opens the menu "nds"
    Then the open menu does not have the key "main.pix"
    And the open menu does not have the item "Guildas"
    When the player "Alex" opens the menu "ndscoin"
    Then the item in slot 22 is "Enviar Pix"
    And slot 20 has a weekly mission

  Scenario: Pix opens the list of who is online, without the player themselves
    Given the wallet of "Alex" has 500 coins
    When the player "Alex" opens pix
    Then the response is ok
    And the open menu is "pix"
    And the open menu has the item "Bia"
    And the open menu has the item "PedroDkk"
    And the open menu does not have the item "Alex"
    And the lore of the item "Bia" mentions "Saldo: 0 NDSC"
    And the lore of the item "Pix" mentions "Seu saldo: 500 NDSC"

  Scenario: a Pix debits the sender and credits the receiver
    Given the wallet of "Alex" has 500 coins
    And the wallet of "Bia" has 50 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    Then pix asks for the amount for "Bia"
    When the player "Alex" answers the text "120"
    Then the response is ok
    And the message mentions "Pix enviado"
    And the wallet of "Alex" in the database has 380 coins
    And the wallet of "Bia" in the database has 170 coins
    And the database recorded 1 pix

  Scenario: the receiver finds out about the Pix in chat
    # The click returns a message only to WHO sent it. Without a notice, the receiver sees the
    # wallet grow without knowing where the money came from. The notice is PRIVATE: the
    # amount of a Pix is a matter for two people, not server news.
    Given the wallet of "Alex" has 500 coins
    And the wallet of "Bia" has 50 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Alex" answers the text "120"
    Then the response is ok
    And the chat receives a private notice for "Bia"
    And the notice mentions "120 NDSC"
    And the notice mentions "Alex"
    And the notice mentions "170 NDSC"

  Scenario: the receiver does not need a wallet yet
    Given the wallet of "Alex" has 100 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Alex" answers the text "40"
    Then the response is ok
    And the wallet of "Bia" in the database has 40 coins
    And the database recorded 1 pix

  Scenario: insufficient balance does not move money
    Given the wallet of "Alex" has 30 coins
    And the wallet of "Bia" has 10 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Alex" answers the text "100"
    Then the response is not ok
    And the message mentions "saldo"
    And the wallet of "Alex" in the database has 30 coins
    And the wallet of "Bia" in the database has 10 coins
    And the database recorded 0 pix

  Scenario Outline: invalid values move nothing
    Given the wallet of "Alex" has 100 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Alex" answers the text "<valor>"
    Then the response is not ok
    And the message mentions "valor"
    And the wallet of "Alex" in the database has 100 coins
    And the database recorded 0 pix

    Examples:
      | valor |
      | 0     |
      | -3    |
      | abc   |
      | 10.5  |

  Scenario: you cannot send to yourself
    Given the wallet of "Alex" has 100 coins
    When the player "Alex" opens pix
    And the player "Alex" clicks the key "pix.send.11111111-1111-1111-1111-111111111111.Alex" in pix
    Then the response is not ok
    And the message mentions "si mesmo"
    And the wallet of "Alex" in the database has 100 coins

  Scenario: repeating the same answer does not pay twice
    Given the wallet of "Alex" has 100 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Alex" answers the text "40" twice
    Then the response is ok
    And the message mentions "já"
    # The notice went out on the FIRST answer. Repeating the answer does not pay again nor
    # notify again: the recipient would see the same Pix twice.
    And the chat does not receive a notice for "Bia"
    And the wallet of "Alex" in the database has 60 coins
    And the wallet of "Bia" in the database has 40 coins
    And the database recorded 1 pix

  Scenario: the recipient who left the server still receives
    Given the wallet of "Alex" has 100 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Bia" leaves the server
    And the player "Alex" answers the text "25"
    Then the response is ok
    And the wallet of "Bia" in the database has 25 coins
    # The notice is built even with her offline: `execute as` on an empty
    # selector runs zero times and stays quiet, instead of Pix failing because of
    # chat.
    And the chat receives a private notice for "Bia"

  Scenario: the NDSCoin door does not draw hearts, but the list cannot be empty
    # The click that OPENS Pix comes from NDSCoin — and NDSCoin is not a
    # hearts screen, so the plugin does not send the portrait on that click. Without the portrait the
    # list would come empty and Pix would say "Ninguém online" with the server full.
    # The API remembers the last portrait THAT player sent (the previous click,
    # in the menu) and uses it for the list.
    Given the wallet of "Alex" has 500 coins
    When the player "Alex" opens pix through the menu without a portrait on the door
    Then the response is ok
    And the open menu is "pix"
    And the open menu has the item "Bia"
    And the open menu has the item "PedroDkk"

  Scenario: nobody online is a notice, not an empty list
    When the player "Alex" opens pix with nobody online
    Then the open menu has the item "Ninguém online"
    And the open menu does not have the item "Bia"
    And the open menu does not have the item "PedroDkk"

  Scenario: the list paginates when there are more players than the grid
    When the player "Alex" opens pix with 40 players online
    Then the open menu has the key "pix.page.next"
    And the open menu does not have the key "pix.page.prev"
    When the player "Alex" clicks the item "Próxima página" in pix
    Then the open menu is "pix:2"
    And the open menu has the key "pix.page.prev"

  Scenario: Pix returns to NDSCoin, not to the home
    # Pix opened from inside NDSCoin: "Voltar" undoes one step, it does not jump to
    # the server menu. Leaving the menu is "Fechar".
    When the player "Alex" opens pix
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is "ndscoin"

  Scenario: the disabled module disappears from NDSCoin
    Given the module "pix" is off
    When the player "Alex" opens the menu "ndscoin"
    Then the open menu does not have the key "ndscoin.pix"
    And the item in slot 22 is glass
    When the player "Alex" opens the menu "pix"
    Then the open menu has the item "Módulo desligado"

  Scenario: the statement shows both sides of the Pix
    Given the wallet of "Alex" has 100 coins
    When the player "Alex" opens pix
    And the player "Alex" chooses "Bia" in pix
    And the player "Alex" answers the text "40"
    Then the response is ok
    When the player "Alex" opens the menu "ledger"
    Then the open menu has the item "Pix enviado"
    And the lore of the item "Pix enviado" mentions "Para: Bia"
    When the player "Bia" opens the menu "ledger"
    Then the open menu has the item "Pix recebido"
    And the lore of the item "Pix recebido" mentions "De: Alex"
