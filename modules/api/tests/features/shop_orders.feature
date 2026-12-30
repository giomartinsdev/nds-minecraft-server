# Orders: "Loja" → "Ordens" (buy orders)
Feature: Orders in the shop

  Background:
    Given a test server with the seed applied

  Scenario: the Orders door is in the shop
    When the player "Alex" opens the menu "nds_shop"
    Then the open menu has the item "Ordens"
    When the player "Alex" clicks the item "Ordens"
    Then the open menu is "shop_orders"

  Scenario: searching by name, choosing the item, quantity and price creates the order
    Given the Ordens catalog has "Diamond Sword" and "Diamond Block"
    And the player "Alex" has 1000 NDSCoins
    When the player "Alex" opens the menu "shop_orders"
    And the player "Alex" clicks the item "Novo pedido"
    Then the response asks for the prompt "shop_order_search"
    When the player "Alex" types "sword" at the prompt "shop_order_search"
    Then the open menu starts with "shop_order_pick:"
    And the open menu has the item "Diamond Sword"
    And the open menu does not have the item "Diamond Block"
    When the player "Alex" clicks the item "Diamond Sword"
    Then the response asks for the prompt "shop_order_qty:DIAMOND_SWORD"
    When the player "Alex" answers "10" at the prompt that starts with "shop_order_qty:"
    Then the open menu starts with "shop_order_price:DIAMOND_SWORD:10"
    And the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"
    When the player "Alex" clicks the item "Por unidade"
    Then the response asks for the prompt "shop_order_price:DIAMOND_SWORD:10:unit"
    When the player "Alex" answers "25" at the prompt that starts with "shop_order_price:"
    Then the response is ok
    And the response plays the sound "block.note_block.chime"
    And the player "Alex" has 750 NDSCoins
    And the order of "Alex" has mode "unit"
    And the order of "Alex" has 10 units remaining and 250 NDSCoins in escrow
    And the open menu has the item "Diamond Sword"

  Scenario: creating a whole-batch order charges the batch price once
    Given the Ordens catalog has "Diamond Sword" and "Diamond Block"
    And the player "Alex" has 1000 NDSCoins
    When the player "Alex" opens the menu "shop_orders"
    And the player "Alex" clicks the item "Novo pedido"
    Then the response asks for the prompt "shop_order_search"
    When the player "Alex" types "sword" at the prompt "shop_order_search"
    When the player "Alex" clicks the item "Diamond Sword"
    Then the response asks for the prompt "shop_order_qty:DIAMOND_SWORD"
    When the player "Alex" answers "10" at the prompt that starts with "shop_order_qty:"
    Then the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"
    When the player "Alex" clicks the item "Lote inteiro (atacado)"
    Then the response asks for the prompt "shop_order_price:DIAMOND_SWORD:10:wholesale"
    When the player "Alex" answers "100" at the prompt that starts with "shop_order_price:"
    Then the response is ok
    And the player "Alex" has 900 NDSCoins
    And the order of "Alex" has mode "wholesale"
    And the order of "Alex" has 10 units remaining and 100 NDSCoins in escrow
    And the open menu has the item "Diamond Sword"

  Scenario: creating an order without balance is rejected without moving money
    Given the Ordens catalog has "Diamond Sword" and "Diamond Block"
    When the player "Alex" opens the menu "shop_orders"
    And the player "Alex" clicks the item "Novo pedido"
    Then the response asks for the prompt "shop_order_search"
    When the player "Alex" types "sword" at the prompt "shop_order_search"
    When the player "Alex" clicks the item "Diamond Sword"
    When the player "Alex" answers "10" at the prompt that starts with "shop_order_qty:"
    When the player "Alex" clicks the item "Por unidade"
    When the player "Alex" answers "5" at the prompt that starts with "shop_order_price:"
    Then the response is not ok
    And the wallet of "Alex" has 0 NDSCoins
    And the player "Alex" has 0 open orders

  Scenario: fulfilling the order pays the supplier with tax and creates the claim directly in the backpack
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 10 "DIAMOND" in the order chest
    Then the response is ok
    And the response plays the sound "block.note_block.bell"
    And the response does not tell to take the item out of the hand
    And the response carries the id of the order fulfillment
    And the wallet of "Bia" has 238 NDSCoins
    And the wallet of "Alex" has 750 NDSCoins
    And the order of "Alex" has 0 units remaining and 0 NDSCoins in escrow
    And the order of "Alex" is completed
    And the virtual chest of "Alex" has 0 units of "DIAMOND"
    And "Alex" has 1 pending claim of 10 units of "DIAMOND"
    When the player "Alex" opens the menu "shop_orders"
    Then the open menu has the item "Resgatar Diamond"
    When the player "Alex" clicks the item "Resgatar Diamond"
    Then the response is ok
    And the response delivers 10 units of "DIAMOND" to the backpack
    And the response carries the id of the order claim
    And "Alex" has 0 pending claims of "DIAMOND"
    And the open menu does not have the item "Resgatar Diamond"

  Scenario: cancelling the delivery chest closes without touching the order
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" cancels the order chest
    Then the response is ok
    And the response closes the menu
    And the wallet of "Bia" has 0 NDSCoins
    And the order of "Alex" has 10 units remaining and 250 NDSCoins in escrow
    And the order of "Alex" is open
    And "Alex" has 0 pending claims of "DIAMOND"

  Scenario: the already-used claim is rejected again
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 1 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    And the player "Bia" confirms the delivery of 1 "DIAMOND" in the order chest
    When the player "Alex" opens the menu "shop_orders"
    And the player "Alex" clicks the item "Resgatar Diamond"
    Then the response is ok
    And the response carries the id of the order claim
    When the player "Alex" tries to claim the same order again
    Then the response is not ok
    And "Alex" has 0 pending claims of "DIAMOND"

  Scenario: fulfilling with fewer units than the order creates a claim only for what is available and leaves the rest open
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 4 "DIAMOND" in the order chest
    Then the response is ok
    And the response does not tell to take the item out of the hand
    And the wallet of "Bia" has 95 NDSCoins
    And the order of "Alex" has 6 units remaining and 150 NDSCoins in escrow
    And the order of "Alex" is open
    And the virtual chest of "Alex" has 0 units of "DIAMOND"
    And "Alex" has 1 pending claim of 4 units of "DIAMOND"

  Scenario: a bulk order is only fulfilled with the whole batch in the chest
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 100 NDSCoins for the whole batch
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 4 "DIAMOND" in the order chest
    Then the response is not ok
    And the wallet of "Bia" has 0 NDSCoins
    And the order of "Alex" has 10 units remaining and 100 NDSCoins in escrow
    And the order of "Alex" is open
    And "Alex" has 0 pending claims of "DIAMOND"

  Scenario: fulfilling one's own order is rejected
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Alex" opens the menu "shop_orders"
    And the item of the order of "Alex" on the screen is to cancel
    When the player "Alex" tries to fulfill their own order
    Then the response is not ok
    And the wallet of "Alex" has 750 NDSCoins
    And the order of "Alex" has 10 units remaining and 250 NDSCoins in escrow

  Scenario: a claim with a full backpack returns the order to the list without losing the item
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    And the player "Bia" confirms the delivery of 10 "DIAMOND" in the order chest
    When the player "Alex" opens the menu "shop_orders"
    And the player "Alex" clicks the item "Resgatar Diamond"
    Then the response is ok
    And the response carries the id of the order claim
    When the backpack of "Alex" is full and the plugin returns the claim
    Then the response is ok
    And "Alex" has 1 pending claim of 10 units of "DIAMOND"
    When the player "Alex" opens the menu "shop_orders"
    Then the open menu has the item "Resgatar Diamond"
    When the player "Alex" clicks the item "Resgatar Diamond"
    Then the response is ok
    And the response delivers 10 units of "DIAMOND" to the backpack
    And "Alex" has 0 pending claims of "DIAMOND"

  Scenario: cancelling the order returns the value from custody
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Alex" opens the menu "shop_orders"
    And the item of the order of "Alex" on the screen is to cancel
    When the player "Alex" clicks the item "Diamond"
    Then the response is ok
    And the wallet of "Alex" has 1000 NDSCoins
    And the order of "Alex" is cancelled

  Scenario: the partial delivery reported by the plugin adjusts payment and custody
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 10 "DIAMOND" in the order chest
    Then the response is ok
    And the response carries the id of the order fulfillment
    When the order fulfillment is trimmed because 4 units left
    Then the response is ok
    And the wallet of "Bia" has 95 NDSCoins
    And the order of "Alex" has 6 units remaining and 150 NDSCoins in escrow
    And the order of "Alex" is open
    And the virtual chest of "Alex" has 0 units of "DIAMOND"
    And "Alex" has 1 pending claim of 4 units of "DIAMOND"
    When the order fulfillment is trimmed again because 4 units left
    Then the response is ok
    And the wallet of "Bia" has 95 NDSCoins
    And "Alex" has 1 pending claim of 4 units of "DIAMOND"

  Scenario: failed removal undoes the entire delivery and reopens the order
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 10 "DIAMOND" in the order chest
    Then the response is ok
    And the response carries the id of the order fulfillment
    When the order fulfillment is trimmed because 0 units left
    Then the response is ok
    And the wallet of "Bia" has 0 NDSCoins
    And the order of "Alex" has 10 units remaining and 250 NDSCoins in escrow
    And the order of "Alex" is open
    And the virtual chest of "Alex" has 0 units of "DIAMOND"
    And "Alex" has 0 pending claims of "DIAMOND"

  Scenario: trim does not accept another supplier
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 10 "DIAMOND" in the order chest
    Then the response is ok
    And the response carries the id of the order fulfillment
    When the order fulfillment is trimmed by "Caio" because 0 units left
    Then the response is not ok
    And the wallet of "Bia" has 238 NDSCoins
    And the order of "Alex" has 0 units remaining and 0 NDSCoins in escrow
    And the virtual chest of "Alex" has 0 units of "DIAMOND"
    And "Alex" has 1 pending claim of 10 units of "DIAMOND"

  Scenario: after the claim the supplier can no longer shrink the delivery
    Given the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" opens the menu "shop_orders"
    And the player "Bia" clicks the item "Diamond"
    Then the response is ok
    And the response opens the temporary order chest
    When the player "Bia" confirms the delivery of 10 "DIAMOND" in the order chest
    Then the response is ok
    And the response carries the id of the order fulfillment
    When the player "Alex" opens the menu "shop_orders"
    And the player "Alex" clicks the item "Resgatar Diamond"
    Then the response is ok
    When the order fulfillment is trimmed because 4 units left
    Then the response is not ok
    And the wallet of "Bia" has 238 NDSCoins
    And the order of "Alex" has 0 units remaining and 0 NDSCoins in escrow
    And the order of "Alex" is completed
