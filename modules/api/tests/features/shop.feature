Feature: Player shop and NDSCoins

  NDSCoin is the server's money. Whoever saves up buys; whoever has an item sells.
  Everything that touches money or an item goes through ONE transaction in Postgres, and the
  scenarios below pin down exactly that: a rejected purchase does not leave a balance
  changed, a repeated refund does not pay twice, and a purchase burns only the
  5% tax — the rest goes from the buyer to the seller.

  What the API stores and what it does NOT store:

  - balance, listings, sales and tax: here, in Postgres;
  - the item in custody: the bytes serialized by the plugin, tied to the listing.
    The item and the money live on the SAME timeline, in the same transaction;
  - inventory space: only the plugin knows. That is why the item delivery comes back in
    the click result (`item`) and it is the plugin that puts it in the backpack.

  Background:
    Given a test server with the seed applied

  # --------------------------------------------------------------- the entrance

  Scenario: the main menu item opens the shop
    # The shop is open in the seed: the click opens the market. Shutting it down at
    # launch is now the plugin's job (configmap `shop-enabled`), not the
    # database.
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Loja"
    Then the open menu is "nds_shop"

  Scenario: the shop icon comes from the resource pack
    When the player "Alex" opens the menu "nds"
    Then the item named "Loja" uses the model "icons/lojinha"

  Scenario: the shop controls use the pack artwork
    When the player "Alex" opens the menu "shop"
    Then the item named "Voltar" uses the model "icons/voltar"
    And the item named "Fechar" uses the model "icons/fechar"
    And the model "icons/voltar" exists in the resource pack
    And the model "icons/fechar" exists in the resource pack

  Scenario: the shop screen responds when requested directly
    When the player "Alex" opens the menu "shop"
    Then the response is 200
    And the open menu has the item "Voltar"

  Scenario: the shop no longer shows the wallet or the daily reward
    When the player "Alex" opens the menu "shop"
    Then the response is 200
    # NDSCoin lives on the root screen `ndscoin`; the shop is only the market.
    And the open menu does not have the item "Pegar NDSCoin"
    And the open menu does not have the item "Resgatar NDSCoin diária"
    # The money ranking moved out of the shop: it is a door on the scoreboard.
    And the open menu does not have the item "Ranking de NDSCoins"

  Scenario: the shop has no two items in the same slot
    When the player "Alex" opens the menu "shop"
    Then the open menu does not have two items in the same slot

  # ----------------------------------------------- sale through the sale chest

  # The sale starts at the chest: the player opens "Vender item", deposits the stacks and
  # confirms. The API groups identical stacks, splits batches above the listing cap
  # (192 units) and writes the shelf without a price in the SAME transaction. The price
  # comes later, through the price screen + chat/Bigorna prompt.

  Scenario: opening the sale chest shows the right chest, without asking for text in chat
    When the player "Alex" opens the selling chest
    Then the response is ok
    And the response does not ask for text in chat
    And the response does not open a menu
    And the response opens the selling chest
    And the open selling chest has the title "Vender itens"

  Scenario: cancelling the sale chest closes without storing anything
    When the player "Alex" opens the selling chest
    And the player "Alex" cancels the selling chest
    Then the response is ok
    And the response closes the menu
    And the shelf of "Alex" is empty

  Scenario: the sale chest groups identical stacks into a single row
    When the player "Alex" deposits in the selling chest:
      | slot | material  | name      | qty |
      | 0    | gunpowder | gunpowder | 10  |
      | 1    | gunpowder | gunpowder | 6   |
      | 2    | diamond   | diamond   | 3   |
    Then the response is ok
    And the open menu is the screen "shop_shelf"
    And the message mentions "Itens guardados"
    And the response does not ask for text in chat
    And the shelf of "Alex" has 2 rows
    And the shelf of "Alex" stores 16 units of "gunpowder"
    And the shelf of "Alex" stores 3 units of "diamond"

  Scenario: the sale chest separates items with different names
    When the player "Alex" deposits in the selling chest:
      | slot | material  | name       | qty |
      | 0    | diamond   | Diamante A | 5   |
      | 1    | diamond   | Diamante B | 7   |
      | 2    | gunpowder | gunpowder  | 3   |
    Then the response is ok
    And the shelf of "Alex" has 3 rows
    And the shelf of "Alex" stores 12 units of "diamond"
    And the shelf of "Alex" stores 3 units of "gunpowder"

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

  Scenario: an unnamed item on the shelf gets the material name
    When the player "Alex" confirms the selling chest with an item without name
    Then the response is ok
    And the open menu is the screen "shop_shelf"
    And the open menu has the item "DIAMOND"

  Scenario: a slot outside the chest is ignored without rejecting the rest
    When the player "Alex" deposits in the selling chest:
      | slot | material  | name      | qty |
      | 36   | gunpowder | gunpowder | 10  |
      | 0    | diamond   | diamond   | 3   |
    Then the response is ok
    And the shelf of "Alex" has exactly one row
    And the shelf of "Alex" stores 3 units of "diamond"
    And the shelf of "Alex" stores 0 units of "gunpowder"

  Scenario: confirming an empty sale chest stores nothing
    When the player "Alex" confirms the empty selling chest
    Then the response is not ok
    And the message mentions "baú"
    And the shelf of "Alex" is empty

  Scenario: an item without payload in the sale chest is rejected
    When the player "Alex" confirms the selling chest with an item without payload
    Then the response is not ok
    And the message mentions "inválido"
    And the shelf of "Alex" is empty

  Scenario: an item without material in the sale chest is rejected
    When the player "Alex" confirms the selling chest with an item without material
    Then the response is not ok
    And the message mentions "inválido"
    And the shelf of "Alex" is empty

  Scenario: an empty stack in the sale chest is rejected
    When the player "Alex" deposits the "0" units of "diamond" in the selling chest
    Then the response is not ok
    And the message mentions "vazia"
    And the shelf of "Alex" is empty

  Scenario: a stack above 64 units is rejected in the sale chest
    When the player "Alex" deposits the "65" units of "diamond" in the selling chest
    Then the response is not ok
    And the message mentions "64"
    And the shelf of "Alex" is empty

  Scenario: a full shelf rejects the whole deposit without eating the item
    Given the shelf of "Alex" is full
    When the player "Alex" deposits the "1" units of "diamond" in the selling chest
    Then the response is not ok
    And the message mentions "cheia"
    And the shelf of "Alex" has 36 rows

  # ----------------------------------------- price and shelf through a prompt

  Scenario: the empty shelf shows a notice, not a hole
    When the player "Alex" opens the menu "shop_shelf"
    Then the response is 200
    And the open menu is the screen "shop_shelf"
    And the open menu has the item "Prateleira vazia"
    And the item in slot 9 is "Prateleira vazia"
    And the open menu has the key "shelf.empty"
    And the open menu does not have the key "shelf.add"
    And the open menu does not have the item "Adicionar item da mão"

  Scenario: the price screen offers both modes, without a numeric keypad
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" clicks slot "0" of the shelf
    Then the open menu is the screen "shop_price"
    And the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"
    And the open menu has the item "Tirar da prateleira"
    And the open menu does not have the item "1"
    And the lore of slot 4 mentions "unidade"
    And the lore of slot 4 mentions "lote inteiro"

  Scenario: choosing unit mode opens the prompt and records the price per unit
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" clicks slot "0" of the shelf
    And the player "Alex" clicks the item "Por unidade"
    Then the response asks for text in chat
    And the response asks for the prompt that starts with "shelf_price:"
    And the prompt mentions "por unidade"
    When the player "Alex" answers "5" at the prompt that starts with "shelf_price:"
    Then the response is ok
    And the message mentions "Preço definido"
    And the message mentions "por unidade"
    And the message does not mention "lote inteiro"
    And the shelf of "Alex" has price "5" in slot "0"
    And the open menu is the shop of "Alex"

  Scenario: choosing bulk mode opens the prompt and records the price for the batch
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" clicks slot "0" of the shelf
    And the player "Alex" clicks the item "Lote inteiro (atacado)"
    Then the response asks for text in chat
    And the response asks for the prompt that starts with "shelf_price:"
    And the prompt mentions "lote inteiro"
    When the player "Alex" answers "100" at the prompt that starts with "shelf_price:"
    Then the response is ok
    And the message mentions "Preço definido"
    And the message mentions "pelo lote inteiro"
    And the message does not mention "cada"
    And the shelf of "Alex" has wholesale price "100" in slot "0"
    And the open menu is the shop of "Alex"

  Scenario: an invalid price in the prompt records no price and creates no listing
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" tries to set the price of slot "0" of the shelf to "abc"
    Then the response is not ok
    And the message mentions "Preço inválido"
    And the shelf of "Alex" has no price in slot "0"
    And the player "Alex" has 0 listings

  Scenario: after setting the price, clicking the row lists it and opens the shop
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" sets the shelf price in slot "0" to "5" in "unitário"
    And the player "Alex" announces slot "0" of the shelf
    Then the response is ok
    And the message mentions "Anúncio criado"
    And the response plays the sound "block.note_block.chime"
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 64 units
    And the shelf of "Alex" is empty
    And the open menu is the shop of "Alex"
    And the open menu has the item "diamond"

  Scenario: listing in bulk does not say each and opens the shop
    Given the player "Alex" deposits the "64" units of "gunpowder" in the selling chest
    When the player "Alex" sets the shelf price in slot "0" to "100" in "atacado"
    And the player "Alex" announces slot "0" of the shelf
    Then the response is ok
    And the message mentions "pelo lote inteiro"
    And the message does not mention "cada"
    And the listing of "Alex" is wholesale
    And the listing of "Alex" is worth 100 NDSC
    And the open menu is the shop of "Alex"

  Scenario: taking an item off the shelf returns it to the backpack
    Given the player "Alex" deposits the "64" units of "diamond" in the selling chest
    When the player "Alex" removes the item from slot "0" of the shelf
    Then the response is ok
    And the response delivers the item "DIAMOND" with 64 units
    And the response carries the shelf id
    And the shelf of "Alex" is empty
    And the open menu is the screen "shop_shelf"
    And the open menu has the item "Prateleira vazia"
    And the message mentions "Voltou para a mochila"

  # --------------------------------------------------------- list an item

  Scenario: listing the item in hand creates the listing
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" announces the held item for "5"
    Then the response is ok
    And the response plays the sound "block.note_block.chime"
    And the message mentions "anúncio"
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 64 units
    And the open menu is the shop of "Alex"
    And the open menu has the item "gunpowder"

  Scenario: listing charges nobody anything
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    And the player "Alex" has 100 NDSCoins
    When the player "Alex" announces the held item for "5"
    Then the response is ok
    And the wallet of "Alex" has 100 NDSCoins

  # The listed item leaves the seller's hand on the DEPOSIT onto the shelf, which is the
  # click that removes it from the backpack. The proof that the API asks the plugin for this is
  # in `storage.feature` ("putting the item on the shelf through the sale chest
  # does not tell to take the item from the hand"): the listing itself only moves the shelf row to the shop.

  Scenario: a rejected listing does not ask to remove the item from the hand
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" tries to announce the held item for "0"
    Then the response is not ok
    And the response does not tell to take the item out of the hand

  # The listing is created in the API and the item leaves the hand afterwards. If it is no longer there
  # (dropped on the ground, stored in a chest, died in the middle of the round trip), the listing
  # would remain standing with no item — and the player would have both the item AND the listing.
  # Cancelling is the compensation: the same key that asks for removal.

  Scenario: the listing whose item did not leave the hand is cancelled
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" announces the held item for "5"
    And the created listing is cancelled because 0 units left the backpack
    Then the response is ok
    And the player "Alex" has 0 listings
    And the total NDSCoins on the server is 0

  Scenario: cancelling only what did not leave keeps the listing with what did leave
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" announces the held item for "5"
    And the created listing is cancelled because 60 units left the backpack
    Then the response is ok
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 60 units

  Scenario: cancelling a listing that already sold is rejected
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    And the listing of "Bia" is cancelled because 0 units left the backpack
    Then the response is not ok
    And the player "Bia" has 1 listing
    And the listing of "Bia" has 6 units

  Scenario: cancelling a listing that does not exist is rejected
    When the listing "list_nao_existe" is cancelled because 0 units left the backpack
    Then the response is not ok

  # -------------------------------------- cancel does not trust the client

  # `cancel` exists to FIX a quantity, so it is the route that most needs
  # to distrust the number that arrives. Two things cannot pass: a `taken`
  # larger than the listing (would inflate custody from nothing) and a `taken`
  # on someone else's listing (would erase the item of whoever did not call).

  Scenario: cancelling with more units than the listing has inflates nothing
    Given the player "Alex" is holding 1 unit of "gunpowder" in hand
    When the player "Alex" announces the held item for "5"
    And the created listing is cancelled because 192 units left the backpack
    Then the response is not ok
    And the listing of "Alex" has 1 units

  Scenario: nobody cancels another person's listing
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" cancels the listing of "Bia" because 0 units left
    Then the response is not ok
    And the player "Bia" has 1 listing
    And the listing of "Bia" has 10 units

  Scenario: nobody restores another person's listing removal
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" restores the listing of "Bia"
    Then the response is not ok
    And the player "Bia" has 1 listing

  Scenario: a non-numeric price creates no listing
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" tries to announce the held item for "abc"
    Then the response is not ok
    And the player "Alex" has 0 listings

  Scenario: a zero price creates no listing
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" tries to announce the held item for "0"
    Then the response is not ok
    And the player "Alex" has 0 listings

  Scenario: a negative price creates no listing
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" tries to announce the held item for "-5"
    Then the response is not ok
    And the player "Alex" has 0 listings

  # A price that fits in an int64 but not in a total: 2 units at
  # 9.223.372.036.854.775.807 yield a NEGATIVE product, and "saldo >= total" becomes
  # true for any wallet.
  #
  # The price cap (`MaxUnitPrice`) already prevents such a row from BEING BORN through
  # the player route; this row is inserted directly into the database to prove the last
  # barrier, which exists for an old row or one written from outside. It must
  # be rejected BEFORE multiplying, with a message — not with a Postgres 500.

  Scenario: a price above the cap creates no listing
    Given the player "Alex" is holding 1 unit of "gunpowder" in hand
    When the player "Alex" tries to announce the held item for "1000000001"
    Then the response is not ok
    And the player "Alex" has 0 listings

  Scenario: a price at the cap creates a listing
    Given the player "Alex" is holding 1 unit of "gunpowder" in hand
    When the player "Alex" announces the held item for "1000000000"
    Then the response is ok
    And the player "Alex" has 1 listing

  Scenario: a total that would overflow int64 is rejected before multiplying
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 2 units of "gunpowder" at 9223372036854775807 NDSCoins each
    When the player "Alex" tries to buy "2" units of "gunpowder" from "Bia"
    Then the response is not ok
    And the message mentions "grande demais"
    And the wallet of "Alex" has 100 NDSCoins
    And the listing of "Bia" has 2 units

  Scenario: with no item in hand the sale chest stays empty and creates no listing
    When the player "Alex" tries to announce the held item for "5"
    Then the response is not ok
    And the message mentions "baú"
    And the player "Alex" has 0 listings

  # ---------------------------------------------------------- the list

  Scenario: the list shows the items of those who have listings
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 3 units of "diamond" at 100 NDSCoins each
    When the player "Alex" opens the menu "shop"
    Then the open menu has the item "gunpowder"
    And the open menu has the item "diamond"
    And the open menu has "2" groups

  Scenario: whoever has no listing does not appear in the market
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the menu "shop"
    Then the open menu has "1" group
    And the open menu does not have the item "diamond"

  Scenario: the empty list shows a notice, not a hole
    When the player "Alex" opens the menu "shop"
    Then the open menu has the item "Nenhum item à venda"

  # ------------------------------------------------------ someone's shop

  Scenario: opening someone's shop shows their items
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the shop of "Bia"
    Then the response is 200
    And the open menu is the shop of "Bia"
    And the open menu has the item "gunpowder"
    And the lore of the item "gunpowder" mentions "5 NDSC"
    And the lore of the item "gunpowder" mentions "10 unidades"

  Scenario: another person's shop does not offer the listing chest
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the shop of "Bia"
    Then the open menu has the item "gunpowder"
    And the open menu does not have the item "Vender item"

  # ------------------------------------------------------------- purchase

  Scenario: buying part of the listing charges and delivers
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is ok
    And the response plays the sound "entity.experience_orb.pickup"
    And the response delivers the item "gunpowder" with 4 units
    And the wallet of "Alex" has 80 NDSCoins
    # 20 NDSC sale, 1 tax (5%, rounded down).
    And the wallet of "Bia" has 19 NDSCoins
    And the listing of "Bia" has 6 units

  Scenario: the purchase notifies the whole server
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is ok
    And the response announces to the whole server that "Alex" bought 4 of "Bia" for 20 NDSCoins

  Scenario: buying the rest of the listing deletes the listing
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 10 units of "gunpowder" from "Bia"
    Then the response is ok
    And the player "Bia" has 0 listings
    # 50 NDSC sale, 2 tax.
    And the wallet of "Bia" has 48 NDSCoins

  Scenario: without balance the purchase does not happen
    Given the player "Alex" has 10 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is not ok
    And the message mentions "saldo"
    And the wallet of "Alex" has 10 NDSCoins
    And the wallet of "Bia" has 0 NDSCoins
    And the listing of "Bia" has 10 units
    And no sale was recorded

  Scenario: buying more than exists does not happen
    Given the player "Alex" has 1000 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 11 units of "gunpowder" from "Bia"
    Then the response is not ok
    And the wallet of "Alex" has 1000 NDSCoins
    And the listing of "Bia" has 10 units
    And no sale was recorded

  Scenario: a non-numeric quantity does not buy
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" tries to buy "abc" units of "gunpowder" from "Bia"
    Then the response is not ok
    And the wallet of "Alex" has 100 NDSCoins
    And no sale was recorded

  Scenario: zero quantity does not buy
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" tries to buy "0" units of "gunpowder" from "Bia"
    Then the response is not ok
    And the wallet of "Alex" has 100 NDSCoins

  Scenario: buying a unit listing asks the quantity in chat
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Alex" opens the shop of "Bia"
    And the player "Alex" clicks the item "gunpowder"
    Then the response is ok
    And the response does not open a menu
    And the response asks for the prompt that starts with "shop_buy:"
    And the prompt mentions "unidades"
    When the player "Alex" answers "2" at the prompt that starts with "shop_buy:"
    Then the response is ok
    And the wallet of "Alex" has 80 NDSCoins
    And the listing of "Bia" has 3 units

  Scenario: a negative quantity does not buy
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" tries to buy "-1" units of "gunpowder" from "Bia"
    Then the response is not ok
    And the message mentions "válida"
    And the wallet of "Alex" has 100 NDSCoins
    And no sale was recorded

  Scenario: a purchase burns only the tax
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    # 100 - 1 tax: the rest stays in the wallets.
    Then the total NDSCoins on the server is 99

  Scenario: buying a listing that no longer exists does not charge
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the listing of "Bia" was removed
    When the player "Alex" tries to buy 1 units of "gunpowder" from "Bia"
    Then the response is not ok
    And the wallet of "Alex" has 100 NDSCoins
    And no sale was recorded

  # ---------------------------------------------------- removing the listing

  Scenario: the owner clicks their own item and the listing returns to hand
    Given the player "Alex" announced 64 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens their own shop
    And the player "Alex" clicks the item "gunpowder"
    Then the response is ok
    And the response delivers the item "gunpowder" with 64 units
    And the player "Alex" has 0 listings

  Scenario: removing the listing touches no money
    Given the player "Alex" has 100 NDSCoins
    And the player "Alex" announced 64 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens their own shop
    And the player "Alex" clicks the item "gunpowder"
    Then the response is ok
    And the wallet of "Alex" has 100 NDSCoins

  # ------------------------------------ removing without losing the item

  # Removal happens in the API, but DELIVERY happens in the plugin — and only it knows
  # if the backpack has room. If delivery fails, the item cannot simply
  # disappear: it returns to custody and the player tries again after
  # emptying the backpack.

  Scenario: a failed delivery returns the listing to custody
    Given the player "Alex" announced 64 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens their own shop
    And the player "Alex" clicks the item "gunpowder"
    And the item delivery fails and the listing is restored
    Then the response is ok
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 64 units
    And the message mentions "mochila"

  Scenario: restoring a listing that is still for sale duplicates nothing
    Given the player "Alex" announced 64 units of "gunpowder" at 5 NDSCoins each
    When the listing of "Alex" is restored without having been removed
    Then the response is ok
    And the player "Alex" has 1 listing
    And the listing of "Alex" has 64 units

  Scenario: the restored listing can be bought again
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Bia" removes the listing and delivery fails
    And the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is ok
    And the wallet of "Alex" has 80 NDSCoins

  Scenario: restoring a listing that does not exist is rejected
    When the listing "list_nao_existe" is restored
    Then the response is not ok

  # ------------------------------------------------------------- Forbes

  Scenario: Forbes lists from highest balance to lowest
    Given the player "Alex" has 10 NDSCoins
    And the player "Bia" has 30 NDSCoins
    And the player "Caio" has 20 NDSCoins
    When the player "Alex" opens the menu "forbes"
    Then the open menu is "forbes"
    And the open menu has the item "Bia"
    And the item "Bia" comes before the item "Caio"
    And the item "Caio" comes before the item "Alex"
    And the lore of the item "Bia" mentions "30 NDSC"

  Scenario: an empty Forbes shows a notice, not a hole
    When the player "Alex" opens the menu "forbes"
    Then the open menu has the item "Ninguém ainda"

  # ---------------------------------------------------------- navigation

  Scenario: the shop has Voltar and Fechar
    When the player "Alex" opens the menu "shop"
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: Forbes returns to the scoreboard
    When the player "Alex" opens the menu "forbes"
    And the player "Alex" clicks the item "Voltar"
    Then the response is ok
    And the open menu is "ranks"

  Scenario: someone's shop returns to the shop list
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the shop of "Bia"
    And the player "Alex" clicks the item "Voltar"
    Then the response is ok
    And the open menu is "shop"

  # ------------------------------------------------------- concurrency

  # The case that breaks a naive marketplace: two buyers clicking at the same
  # time on the LAST item. Without a lock, both read "tem 1", both pay and one
  # of them receives an item that no longer exists. The transaction serializes: one wins,
  # the other reads again and is rejected.

  Scenario: two buyers at the same time on the last item, only one gets it
    Given the player "Alex" has 100 NDSCoins
    And the player "Caio" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 5 NDSCoins each
    When "Alex" and "Caio" buy 1 unit of "gunpowder" from "Bia" at the same time
    Then exactly 1 purchase was completed
    And the player "Bia" has 0 listings
    And the total NDSCoins on the server is 200
    And no wallet went negative

  # --------------------------------------------- the refund key

  # The plugin needs the sale id to request the refund when the delivery of the
  # item fails. Without it in the response, rollback is impossible: the plugin would
  # have to guess which sale to undo.

  Scenario: the purchase returns the sale id that can be refunded
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is ok
    And the response carries the id of the recorded sale

  Scenario: the returned id refunds the purchase it created
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    And the refund used is the id returned by the purchase
    Then the response is ok
    And the wallet of "Alex" has 100 NDSCoins
    And the listing of "Bia" has 10 units

  Scenario: a rejected purchase returns no sale id
    Given the player "Alex" has 10 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    Then the response is not ok
    And the response carries no sale id

  # ------------------------------------------ refund (delivery failed)

  # Item delivery happens in the plugin, after the commit. If it fails, the
  # sale must be undone WITHOUT losing money or item — and a repeated
  # refund cannot pay the buyer twice.

  Scenario: refunding a sale returns the money and the item to the seller
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    And the sale is refunded because delivery failed
    Then the response is ok
    And the wallet of "Alex" has 100 NDSCoins
    And the wallet of "Bia" has 0 NDSCoins
    And the listing of "Bia" has 10 units

  Scenario: refunding twice does not pay the buyer twice
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    And the sale is refunded because delivery failed
    And the sale is refunded again
    Then the wallet of "Alex" has 100 NDSCoins
    And the listing of "Bia" has 10 units

  Scenario: refunding a sale that does not exist does nothing
    When the sale "sale_nao_existe" is refunded
    Then the response is not ok
    And the total NDSCoins on the server is 0

  Scenario: a refund with the seller out of balance undoes nothing
    # The seller received and already spent it. Undoing "halfway" would create NDSCoin out
    # of nothing: the buyer would be refunded with money that does not exist. The sale
    # stays recorded as pending and the refund is rejected.
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" buys 4 units of "gunpowder" from "Bia"
    And the player "Bia" spends all NDSCoins
    And the sale is refunded because delivery failed
    Then the response is not ok
    And the message mentions "estornar"
    And the wallet of "Alex" has 80 NDSCoins
    And the listing of "Bia" has 6 units
