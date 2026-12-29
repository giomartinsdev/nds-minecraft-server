Feature: Unit price and bulk price

  Whoever lists chooses how they want to charge: per unit (the buyer types how many
  they want in chat/Bigorna) or for the whole stock (the buyer takes everything at
  once). The sale starts at the chest: stacks enter through it, are grouped onto
  a shelf row and only become a listing after the price.

  The mode is NOT a screen detail. It is chosen on the price screen and
  confirmed together with the value typed in the prompt, and it is stored on the listing. A
  bulk listing does not open a quantity question: whoever clicks takes the
  whole batch at the agreed price.

  These two things go together for a money reason. If the mode were only
  visual, a quantity prompt opened before the listing became bulk would charge
  "1 unidade" for a price that belongs to the whole batch. The stale-prompt scenario
  exists to pin down that the client's quantity does not rule what is bulk: the
  listing rules.

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------- grouped chest sale

  Scenario: the sale chest groups identical stacks into a single row
    When the player "Alex" deposits in the selling chest:
      | slot | material  | name      | qty |
      | 0    | gunpowder | gunpowder | 10  |
      | 1    | gunpowder | gunpowder | 6   |
      | 2    | diamond   | diamond   | 3   |
    Then the response is ok
    And the open menu is the screen "shop_shelf"
    And the message mentions "Itens guardados"
    And the shelf of "Alex" has 2 rows
    And the shelf of "Alex" stores 16 units of "gunpowder"
    And the shelf of "Alex" stores 3 units of "diamond"

  Scenario: the sale chest splits the batch above the listing cap
    When the player "Alex" deposits in the selling chest:
      | slot | material  | name      | qty |
      | 0    | gunpowder | gunpowder | 64  |
      | 1    | gunpowder | gunpowder | 64  |
      | 2    | gunpowder | gunpowder | 64  |
      | 3    | gunpowder | gunpowder | 10  |
    Then the response is ok
    And the shelf of "Alex" has 2 rows
    And the shelf of "Alex" stores 202 units of "gunpowder"

  Scenario: opening the sale chest asks nothing in chat
    When the player "Alex" opens the selling chest
    Then the response is ok
    And the response does not ask for text in chat
    And the response opens the selling chest

  Scenario: cancelling the sale chest closes without storing anything
    When the player "Alex" opens the selling chest
    And the player "Alex" cancels the selling chest
    Then the response is ok
    And the response closes the menu
    And the shelf of "Alex" is empty

  # ------------------------------------------- the mode on the price screen

  Scenario: the price screen offers both modes, without a numeric keypad
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" clicks slot "0" of the shelf
    Then the open menu is the screen "shop_price"
    And the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"
    And the open menu does not have the item "1"
    # The mode is written on the screen before the number: whoever types 100 needs to know
    # whether they are asking 100 per unit or 100 for the batch.
    And the lore of slot 4 mentions "unidade"
    And the lore of slot 4 mentions "lote inteiro"

  Scenario: answering the unit price records the unit price
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" sets the shelf price in slot "0" to "5" in "unitário"
    Then the response is ok
    And the open menu is the shop of "Alex"
    And the message mentions "por unidade"
    And the message does not mention "lote inteiro"
    And the shelf of "Alex" has price "5" in slot "0"
    And the shelf of "Alex" has no wholesale price in slot "0"

  # The point of the order: bulk is an OPTION THAT IS CONFIRMED, not a price
  # typed somewhere else. Changing the mode and answering the prompt with the number is what
  # records it; choosing the mode and not answering records nothing.
  Scenario: bulk mode is confirmed together with the number in the prompt
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" clicks slot "0" of the shelf
    And the player "Alex" chooses wholesale mode on the price screen
    Then the response asks for text in chat
    And the prompt mentions "lote inteiro"
    When the player "Alex" answers "100" at the prompt that starts with "shelf_price:"
    Then the response is ok
    And the message mentions "pelo lote inteiro"
    And the message does not mention "cada"
    And the shelf of "Alex" has wholesale price "100" in slot "0"

  Scenario: choosing bulk and leaving without answering records no price
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" clicks slot "0" of the shelf
    And the player "Alex" chooses wholesale mode on the price screen
    Then the response asks for text in chat
    And the prompt mentions "lote inteiro"
    And the shelf of "Alex" has no price in slot "0"
    And the shelf of "Alex" has no wholesale price in slot "0"

  # ---------------------------------------------------- listing in bulk

  Scenario: listing in bulk takes the whole stock for the agreed price
    Given the player "Alex" deposits the "64" units of "gunpowder" in the selling chest
    When the player "Alex" announces the shelf in slot "0" at wholesale for "100"
    Then the response is ok
    And the message mentions "pelo lote inteiro"
    And the message does not mention "cada"
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 64 units
    And the listing of "Alex" is wholesale
    And the listing of "Alex" is worth 100 NDSC

  # ----------------------------------------------------- buying in bulk

  # Bulk REMOVES the quantity step. Clicking the listing is the purchase and is the
  # confirmation: the batch price is already written in the lore.
  Scenario: buying in bulk takes everything in a single click
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 64 units of "gunpowder" at wholesale for 100 NDSCoins
    When the player "Alex" buys the wholesale of "gunpowder" from "Bia"
    Then the response is ok
    And the response does not open a menu
    And the response delivers the item "gunpowder" with 64 units
    And the wallet of "Alex" has 0 NDSCoins
    # 100 sale, 5 tax.
    And the wallet of "Bia" has 95 NDSCoins
    And the player "Bia" has 0 listings

  Scenario: the bulk listing warns that it takes the whole stock
    Given the player "Bia" announced 64 units of "gunpowder" at wholesale for 100 NDSCoins
    When the player "Alex" opens the shop of "Bia"
    Then the lore of the item "gunpowder" mentions "estoque inteiro"
    And the lore of the item "gunpowder" mentions "100 NDSC"
    And the lore of the item "gunpowder" does not mention "cada"

  Scenario: buying in bulk without balance takes nothing
    Given the player "Alex" has 10 NDSCoins
    And the player "Bia" announced 64 units of "gunpowder" at wholesale for 100 NDSCoins
    When the player "Alex" buys the wholesale of "gunpowder" from "Bia"
    Then the response is not ok
    And the message mentions "saldo"
    And the wallet of "Alex" has 10 NDSCoins
    And the player "Bia" has 1 listing
    And the listing of "Bia" has 64 units
    And no sale was recorded

  # The money case: a quantity prompt may be left open from before (the
  # listing was unit and became bulk, or the menu is stale on screen). The
  # quantity the client sends does NOT rule for bulk — charging "1 unidade" for
  # a price that belongs to the whole batch would give the whole stock for 1/64 of the price.
  Scenario: a stale quantity prompt does not buy half the load for the batch price
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 64 units of "gunpowder" at wholesale for 100 NDSCoins
    When the player "Alex" confirms "1" units at the purchase prompt for the wholesale of "gunpowder" from "Bia"
    Then the response is ok
    And the response delivers the item "gunpowder" with 64 units
    And the wallet of "Alex" has 0 NDSCoins

  # ------------------------------------------------------------- edge

  Scenario: bulk for one unit works
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at wholesale for 7 NDSCoins
    When the player "Alex" buys the wholesale of "gunpowder" from "Bia"
    Then the response is ok
    And the response delivers the item "gunpowder" with 1 units
    And the wallet of "Alex" has 93 NDSCoins

  Scenario: the owner removes the bulk and the whole batch returns
    Given the player "Alex" announced 64 units of "gunpowder" at wholesale for 100 NDSCoins
    When the player "Alex" opens their own shop
    And the player "Alex" clicks the item "gunpowder"
    Then the response is ok
    And the response delivers the item "gunpowder" with 64 units
    And the player "Alex" has 0 listings

  # ----------------------------------------------- the unit did not change

  Scenario: unit price opens the quantity question in chat
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" clicks the listing of "gunpowder" from "Bia"
    Then the response is ok
    And the response asks for the prompt that starts with "shop_buy:"
    And the prompt mentions "unidades"
    And the response does not open a menu

  Scenario: buying part of a unit listing is not bulk
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is ok
    And the response delivers the item "gunpowder" with 4 units
    And the listing of "Bia" has 6 units

  # ------------------------------------------------------ invalid price

  Scenario: zero bulk price is rejected
    Given the player "Alex" deposits the "64" units of "gunpowder" in the selling chest
    When the player "Alex" tries to set the shelf price in slot "0" to "0" in wholesale mode
    Then the response is not ok
    And the shelf of "Alex" has no price in slot "0"
    And the player "Alex" has 0 listings

  Scenario: bulk price above the cap is rejected
    Given the player "Alex" deposits the "64" units of "gunpowder" in the selling chest
    When the player "Alex" tries to set the shelf price in slot "0" to "1000000001" in wholesale mode
    Then the response is not ok
    And the shelf of "Alex" has no price in slot "0"
    And the player "Alex" has 0 listings
