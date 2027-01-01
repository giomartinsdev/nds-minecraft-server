Feature: Virtual chest and sale shelf

  The virtual chest is each player's personal locker: 36 slots, theirs alone, opened
  from anywhere. It is the only place on the server where an item can be kept without
  being in the backpack — so every rule here exists for one thing only: NO
  ITEM MAY DISAPPEAR.

  ## How this is guaranteed

  - Deposit: Postgres writes the row FIRST, and only then does the plugin take the
    item from the hand (`take_held`). If the row does not write, the hand is not touched.
  - Withdraw: the row is MARKED as removed (not deleted) and the payload returns in the
    response. If it does not fit in the backpack, the plugin returns it by id, and the row
    becomes valid again. A repeated withdrawal does not return the item twice.
  - There is no "save the whole chest": each movement is a transaction of ONE
    item. An error in the middle cannot erase the other 35 slots.
  - One player's chest does not appear in, does not count for, and is not touched by another.

  The sale shelf uses the SAME mechanism, with one extra floor: the sale chest
  groups identical stacks and writes the shelf rows in the SAME
  transaction; the price is chosen on the price screen and answered in the prompt; and
  announcing moves the row to `shop.listings` in the SAME transaction, so there is
  never an instant when the item is not in custody.

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------------- deposit

  Scenario: depositing an item stores it in the chest
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the response is ok
    And the chest of "Alex" has 64 units of "diamond"
    And the response tells to take the item out of the hand

  Scenario: depositing two stacks of the same item takes two slots
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    And the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the response is ok
    And the chest of "Alex" has 128 units of "diamond"
    And the chest of "Alex" uses 2 slots

  Scenario: different items go into different slots
    Given the player "Alex" has 1 units of "diamond" in the backpack
    When the player "Alex" deposits the "1" units of "diamond" in the chest
    And the player "Alex" deposits the "3" units of "gunpowder" in the chest
    Then the chest of "Alex" has 1 units of "diamond"
    And the chest of "Alex" has 3 units of "gunpowder"
    And the chest of "Alex" uses 2 slots

  Scenario: the payload comes back byte for byte
    Given the player "Alex" has 1 units of "diamond_sword" in the backpack
    When the player "Alex" deposits the "1" units of "diamond_sword" in the chest
    Then the payload stored in the chest of "Alex" equals the one sent

  # ------------------------------------------------------------- withdraw

  Scenario: withdrawing returns the item and frees the slot
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    Then the response is ok
    And the response delivers the item "diamond" with 64 units
    And the chest of "Alex" is empty

  Scenario: withdrawing from an empty slot is refused
    When the player "Alex" tries to withdraw slot "0" from the chest
    Then the response is not ok
    And the message mentions "vazio"

  Scenario: withdrawing does not duplicate the item
    Given the player "Alex" stored 10 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    And the player "Alex" tries to withdraw slot "0" from the chest
    Then the response is not ok
    And the chest of "Alex" is empty

  # The withdrawal happens in the API and the DELIVERY happens in the plugin, which is the only
  # one that knows whether the backpack has room. If the delivery fails, the slot becomes
  # valid again — by the withdrawal id, never by "the last slot".

  Scenario: a withdrawal whose delivery failed goes back into the chest
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    And the item delivery fails and the slot is restored
    Then the response is ok
    And the chest of "Alex" has 64 units of "diamond"

  Scenario: restoring a withdrawal that never happened duplicates nothing
    When the player "Alex" restores a withdrawal that does not exist
    Then the response is not ok

  Scenario: the withdrawal returns the id that can be restored
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    Then the response is ok
    And the response carries the withdrawal id

  Scenario: a withdrawal already delivered cannot be restored again
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    And the player "Alex" restores the last withdrawal
    And the player "Alex" restores the last withdrawal again
    Then the chest of "Alex" has 64 units of "diamond"

  # The WORST restore case: the withdrawal freed the slot, another deposit took the
  # same slot, and ONLY THEN does the plugin discover that delivery failed and asks for the
  # restore. The original row has to come back — and it cannot come back into the slot that
  # now belongs to another item, nor be refused by a unique index. Refusing here is
  # losing the item: it left custody, the backpack did not accept it, and the database does not
  # let it come back.

  Scenario: the withdrawal comes back even after another deposit takes the slot
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    And the player "Alex" stored 32 units of "emerald" in the chest
    And the item delivery fails and the slot is restored
    Then the response is ok
    And the chest of "Alex" has 64 units of "diamond"
    And the chest of "Alex" has 32 units of "emerald"
    And the chest of "Alex" uses 2 slots

  # And what if the chest is FULL when delivery fails? The row stays in the database,
  # marked as removed — nothing is deleted — and the response says what to do. Losing
  # the item is the only forbidden thing; the slot is not.

  Scenario: restoring into a full chest is refused and the row stays stored
    Given the chest of "Alex" is almost full with "diamond", with one free slot
    When the player "Alex" withdraws slot "0" from the chest
    And the player "Alex" stored 32 units of "emerald" in the chest
    And the player "Alex" stored 32 units of "emerald" in the chest
    And the item delivery fails and the slot is restored
    Then the response is not ok
    And the message mentions "cheio"
    And the withdrawal row is still kept

  Scenario: the restored item goes back into the first free slot
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    And the player "Alex" stored 32 units of "emerald" in the chest
    And the item delivery fails and the slot is restored
    Then the chest of "Alex" uses 2 slots
    And the chest of "Alex" does not have two items in slot "0"

  # The deposit writes the row FIRST, and the plugin takes the stack AFTER. If the
  # stack is no longer whole in the backpack (thrown on the ground, stored elsewhere,
  # died halfway through), the chest would end up with units the player never
  # handed over — items out of nowhere. Reporting what actually left is the fix.

  Scenario: the deposit returns the id of the row that can be corrected
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the response is ok
    And the response carries the withdrawal id

  Scenario: depositing to the shelf stores the rows without asking for text in chat
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    Then the response is ok
    And the message mentions "Itens guardados"
    And the response does not ask for text in chat
    And the open menu is the screen "shop_shelf"
    And the shelf of "Alex" has 64 units of "diamond"

  Scenario: a deposit whose item did not leave the hand is cancelled
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    And the deposit removal fails and 0 units left
    Then the response is ok
    And the chest of "Alex" is empty

  Scenario: a deposit that only took part of the backpack keeps what left
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    And the deposit removal fails and 40 units left
    Then the response is ok
    And the chest of "Alex" has 40 units of "diamond"
    And the chest of "Alex" uses 1 slots

  Scenario: depositing to the shelf that only took part keeps what left
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the shelf deposit removal fails and 10 units left
    Then the response is ok
    And the shelf of "Alex" has 10 units of "diamond"

  Scenario: reporting more units than the deposit has inflates nothing
    Given the player "Alex" has 4 units of "diamond" in the backpack
    When the player "Alex" deposits the "4" units of "diamond" in the chest
    And the deposit removal fails and 64 units left
    Then the response is not ok
    And the chest of "Alex" has 4 units of "diamond"

  Scenario: nobody cancels another player's deposit
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    And the player "Bia" reports that 0 units left the deposit of "Alex"
    Then the response is not ok
    And the chest of "Alex" has 64 units of "diamond"

  # ------------------------------------------------ the chest belongs to each one

  Scenario: one player's chest does not appear in another's
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" opens the menu "storage"
    Then the open menu has the item "diamond"
    And the chest of "Bia" is empty

  Scenario: opening an empty chest shows a warning, not a hole
    When the player "Alex" opens the menu "storage"
    Then the response is 200
    And the open menu has the item "Baú vazio"

  # --------------------------------------------------------------- limits

  Scenario: depositing more than one stack is refused
    Given the player "Alex" has 100 units of "diamond" in the backpack
    When the player "Alex" tries to deposit the "65" units of "diamond" in the chest
    Then the response is not ok
    And the chest of "Alex" is empty

  Scenario: depositing an item without a payload is refused
    When the player "Alex" tries to deposit an item without payload in the chest
    Then the response is not ok
    And the chest of "Alex" is empty

  Scenario: depositing zero units is refused
    Given the player "Alex" has 1 units of "diamond" in the backpack
    When the player "Alex" tries to deposit the "0" units of "diamond" in the chest
    Then the response is not ok
    And the chest of "Alex" is empty

  Scenario: a full chest refuses the whole deposit without eating the item
    Given the chest of "Alex" is full with "diamond"
    When the player "Alex" tries to deposit the "1" units of "gunpowder" in the chest
    Then the response is not ok
    And the message mentions "cheio"
    And the chest of "Alex" uses 36 slots

  # One slot holds ONE stack, and a deposit occupies a whole slot. When there is no
  # free slot, a deposit of 64 is refused as a whole instead of being split
  # between the last slot halfway and the rest nowhere.

  Scenario: a deposit with no free slot is refused as a whole
    Given the chest of "Alex" is full with "diamond" and only one slot with 63 units
    When the player "Alex" tries to deposit the "64" units of "diamond" in the chest
    Then the response is not ok
    And the chest of "Alex" uses 36 slots
    And the chest of "Alex" has 2303 units of "diamond"

  Scenario: a slot out of range is refused
    When the player "Alex" tries to withdraw slot "36" from the chest
    Then the response is not ok

  Scenario: a negative slot is refused
    When the player "Alex" tries to withdraw slot "-1" from the chest
    Then the response is not ok

  # ------------------------------------------------- sale shelf

  Scenario: putting the item on the shelf through the sale chest does not tell to take the item from the hand
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" puts the item in hand on the shelf
    Then the response is ok
    And the response does not ask for text in chat
    And the response does not tell to take the item out of the hand
    And the open menu is the screen "shop_shelf"
    And the shelf of "Alex" has 64 units of "diamond"

  Scenario: depositing to the shelf puts nothing in the chest
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    Then the response is ok
    And the shelf of "Alex" has 64 units of "diamond"
    And the chest of "Alex" is empty

  Scenario: the chest and the shelf are independent
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" deposits the "3" units of "gunpowder" on the shelf
    Then the chest of "Alex" has 64 units of "diamond"
    And the shelf of "Alex" has 3 units of "gunpowder"

  # The price is not typed on a keyboard inside the menu: the price screen chooses
  # PER UNIT or WHOLE BATCH and the click opens a question in chat/Bigorna.
  # The number travels in the prompt response, with no half-typed state stored
  # anywhere.

  Scenario: clicking an item without a price opens the price screen
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" clicks slot "0" of the shelf
    Then the response is ok
    And the open menu is the screen "shop_price"
    And the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"
    And the open menu does not have the item "1"
    And the player "Alex" has 0 listings

  Scenario: choosing the mode and answering the price in the prompt stores the price
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    Then the response is ok
    And the message mentions "Preço definido"
    And the shelf of "Alex" has price "5" in slot "0"
    And the open menu is the shop of "Alex"

  Scenario: confirming without typing anything is refused and the item stays on the shelf
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" clicks slot "0" of the shelf
    And the player "Alex" confirms the price without typing anything
    Then the response is not ok
    And the message mentions "preço"
    And the shelf of "Alex" has 64 units of "diamond"
    And the player "Alex" has 0 listings

  Scenario: announcing moves the item from the shelf to the shop
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    And the player "Alex" announces slot "0" of the shelf
    Then the response is ok
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 64 units
    And the shelf of "Alex" is empty

  Scenario: announcing is a single transaction — no item or half an announcement is left behind
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    And the player "Alex" announces the last item of the shelf
    And the player "Alex" announces the last item of the shelf again
    Then the response is not ok
    And the player "Alex" has 1 listing
    And the shelf of "Alex" is empty

  Scenario: a price of zero is not accepted on the shelf
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" tries to set the price of slot "0" of the shelf to "0"
    Then the response is not ok
    And the shelf of "Alex" has 64 units of "diamond"

  Scenario: a price above the cap is not accepted on the shelf
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" tries to set the price of slot "0" of the shelf to "1000000001"
    Then the response is not ok

  Scenario: another person's shelf is not touched
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Bia" tries to set the price of slot "0" of the shelf of "Alex" to "5"
    Then the response is not ok
    And the shelf of "Alex" has 64 units of "diamond"

  Scenario: removing an item from the shelf returns it to the backpack
    Given the player "Alex" has 64 units of "DIAMOND" in the backpack
    When the player "Alex" deposits the "64" units of "DIAMOND" on the shelf
    And the player "Alex" removes the item from slot "0" of the shelf
    Then the response is ok
    And the shelf of "Alex" is empty
    And the response delivers the item "DIAMOND" with 64 units
    And the response carries the shelf id

  Scenario: the shelf shows the item and the price
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    And the player "Alex" opens the menu "shop_shelf"
    Then the response is 200
    And the open menu has the item "diamond"
    And the lore of the item "diamond" mentions "5 NDSC"

  Scenario: the price screen has Back, Guide, Remove from shelf and Close
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" clicks slot "0" of the shelf
    Then the open menu has the item "Voltar"
    And the item named "Voltar" has the patterns "rhombus:white,half_vertical_right:black,border:black"
    And the open menu has the item "Como funciona"
    And the open menu has the item "Tirar da prateleira"
    And the open menu has the item "Fechar"
    And the item named "Fechar" has the patterns "cross:red,border:black"
    And the open menu does not have two items in the same slot

  Scenario: on the price screen, Back leads to the shelf
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" clicks slot "0" of the shelf
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is the screen "shop_shelf"

  Scenario: the shelf has Back, Guide and Close
    When the player "Alex" opens the menu "shop_shelf"
    Then the open menu has the item "Voltar"
    And the open menu has the item "Como funciona"
    And the open menu has the item "Fechar"
    And the open menu does not have two items in the same slot

  Scenario: buying a unit listing asks for the quantity in chat
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Alex" opens the shop of "Bia"
    And the player "Alex" clicks the item "gunpowder"
    Then the response is ok
    And the response does not open a menu
    And the response asks for the prompt that starts with "shop_buy:"
    When the player "Alex" answers "2" at the prompt that starts with "shop_buy:"
    Then the response is ok
    And the wallet of "Alex" has 80 NDSCoins
    And the listing of "Bia" has 3 units

  # ------------------------------------------------------------- navigation

  Scenario: the chest has Back, Guide and Close
    When the player "Alex" opens the menu "storage"
    Then the open menu has the item "Voltar"
    And the open menu has the item "Como funciona"
    And the open menu has the item "Fechar"

  Scenario: in the chest, Back leads to the main menu
    When the player "Alex" opens the menu "storage"
    And the player "Alex" clicks the item "Voltar"
    Then the response is ok
    And the open menu is "nds"

  # A book only opens with the MENU INVENTORY CLOSED. In Java, `openBook` with an
  # inventory open is swallowed by the client (the book stays behind the screen); in
  # Bedrock/Geyser, the container screen takes precedence and the book does not appear.
  # The response must close before naming the guide — it is the plugin that opens, but
  # the one that orders the close is the API, as in every other navigation.
  Scenario: the chest guide opens the book in the plugin
    When the player "Alex" opens the menu "storage"
    And the player "Alex" clicks the item "Como funciona"
    Then the response is ok
    And the response tells to open the guide
    And the response closes the menu

  Scenario: the shelf guide also closes the menu before opening
    When the player "Alex" opens the menu "shop_shelf"
    And the player "Alex" clicks the item "Como funciona"
    Then the response is ok
    And the response tells to open the guide
    And the response closes the menu

  Scenario: the main menu opens the chest in place of the suggestions
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Baú Virtual"
    And the open menu does not have the item "Profissões"
    And the open menu does not have the item "Sugestões"

  # ------------------------------------------------------------- native chest (sync and anti-dupe)

  Scenario: getting the native chest content returns the version and slots
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" queries the items of the native chest
    Then the chest items response is 200
    And the chest version is 1
    And the native chest has the item "diamond" with 64 units in slot 0

  Scenario: syncing the native chest updates slots atomically and advances the version
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" syncs the native chest version 1 with the items:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 5    | diamond  | Diamante | 10  |
    Then the sync status is 200
    And the chest version of "Alex" becomes 2
    And the chest of "Alex" has 32 units of "emerald"
    And the chest of "Alex" has 10 units of "diamond"
    And the chest of "Alex" does not have the old item in slot 0
    And the chest audit log of "Alex" has 1 entries of "SYNC"

  Scenario: syncing with an outdated version is rejected to avoid duplication
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" syncs the native chest version 1 with the items:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
    And the player "Alex" tries to sync the native chest old version 1 with the items:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then the sync status is 409
    And the response mentions "versão desatualizada"
    And the chest of "Alex" keeps 32 units of "emerald"
    And the chest of "Alex" does not have "diamond"
    And the chest audit log of "Alex" has 1 entries of "SYNC_CONFLICT"

  Scenario: syncing invalid or duplicated slots rolls back completely
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" syncs the native chest version 1 with the invalid items:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 0    | gold     | Ouro     | 10  |
    Then the sync status is 400
    And the chest of "Alex" keeps 64 units of "diamond"
    And the chest version of "Alex" stays 1

  # ------------------------------------------------- native shelf (sync)

  Scenario: getting the native shelf returns the version and the slots
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" queries the items of the native shelf
    Then the shelf items response is 200
    # The deposit bumps the version: a native chest opened before the deposit cannot
    # save an old snapshot over it.
    And the shelf version is 2
    And the native shelf has the item "diamond" with 64 units in slot 0

  Scenario: syncing the native shelf replaces the slots and advances the version
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" syncs the native shelf version 2 with the items:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 5    | diamond  | Diamante | 10  |
    Then the sync status is 200
    And the shelf version of "Alex" becomes 3
    And the shelf of "Alex" has 32 units of "emerald"
    And the shelf of "Alex" has 10 units of "diamond"
    And the chest audit log of "Alex" has 1 entries of "SHELF_SYNC"

  Scenario: syncing the shelf accepts a grouped batch above 64 and then reduces it on withdrawal
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" syncs the native shelf version 2 with the items:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 128 |
    Then the sync status is 200
    And the shelf version of "Alex" becomes 3
    And the shelf of "Alex" has 128 units of "diamond"
    When the player "Alex" syncs the native shelf version 3 with the items:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then the sync status is 200
    And the shelf version of "Alex" becomes 4
    And the shelf of "Alex" has 64 units of "diamond"

  Scenario: syncing the shelf preserves the slot price when the item is the same
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    And the player "Alex" syncs the native shelf version 3 with the items:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 32  |
    Then the sync status is 200
    And the shelf of "Alex" has price "5" in slot "0"

  Scenario: syncing the shelf clears the price when the item changes
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    And the player "Alex" syncs the native shelf version 3 with the items:
      | slot | material | name    | qty |
      | 0    | emerald  | Esmeralda| 32 |
    Then the sync status is 200
    And the shelf of "Alex" has no price in slot "0"

  Scenario: syncing the shelf with an outdated version is rejected
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" syncs the native shelf version 2 with the items:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
    And the player "Alex" tries to sync the native shelf old version 2 with the items:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then the sync status is 409
    And the response mentions "versão desatualizada"
    And the shelf of "Alex" keeps 32 units of "emerald"
    And the chest audit log of "Alex" has 1 entries of "SHELF_SYNC_CONFLICT"

  Scenario: syncing invalid shelf slots rolls back completely
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" syncs the native shelf version 2 with the invalid items:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 0    | gold     | Ouro     | 10  |
    Then the sync status is 400
    And the shelf of "Alex" keeps 64 units of "diamond"
    And the shelf version of "Alex" stays 2

  # The new selling flow: the shelf is a native chest (moving happens there), and the
  # "Minha loja" screen is where the item appears, gets a price and becomes a listing.
  Scenario: my shop shows the shelf, sets the price and announces
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    And the player "Alex" opens the shop of "Alex"
    Then the open menu has the item "diamond"
    And the lore of the item "diamond" mentions "Sem preço"
    When the player "Alex" clicks the item "diamond"
    Then the open menu is the screen "shop_price"
    And the player "Alex" sets the price of slot "0" of the shelf to "5"
    Then the open menu is the shop of "Alex"
    And the lore of the item "diamond" mentions "5 NDSC"
    When the player "Alex" clicks the item "diamond"
    Then the response is ok
    And the player "Alex" has 1 listing
    And the shelf of "Alex" is empty
    And the open menu is the shop of "Alex"

  # The seed now opens the shop and chest FOR REAL: the launch closing is the
  # plugin's business (configmap `shop-enabled`), not the database's — a restart never again
  # re-locks the buttons. The table keeps becoming screen; the plugin decides whether it
  # responds.
  Scenario: the main menu buttons open the screens for real
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Loja"
    Then the open menu is "nds_shop"
    And the open menu has the item "Minha Loja"
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Baú Virtual"
    Then the open menu is "storage"
