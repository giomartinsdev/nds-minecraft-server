Feature: Wallet statement

  The statement is a pure read of the tables that hold the money: `shop.sales` (both
  sides of the purchase and the tax), `coins.welcome_bonuses` and `missions.daily_claims`. Zero
  copy, zero cron — the statement cannot disagree with the balance, because it has no
  opinion of its own. A refunded entry does not vanish: it appears marked, so the history does not
  lie.

  Background:
    Given a test server with the seed applied

  Scenario: an empty statement is a warning
    When the player "Alex" opens the menu "ledger"
    Then the open menu has the item "Carteira parada"
    And the lore of the item "Carteira parada" mentions "missão"

  Scenario: the profile leads to the statement, and the statement goes back to the profile
    When the player "Alex" opens the menu "profile" with the statistics
    And the player "Alex" clicks the item "Extrato"
    Then the open menu is "ledger"
    And the open menu has the item "Voltar"
    When the player "Alex" clicks the item "Voltar"
    Then the open menu is "profile"

  Scenario: purchase, bonus and tax appear, each on its own side
    Given the player "Alex" joined the server for the first time
    And the player "Alex" has 1000 NDSCoins
    And the player "Bia" announced 2 units of "DIAMOND" at 50 NDSCoins each
    And the player "Alex" buys 2 units of "DIAMOND" from "Bia"
    When the player "Alex" opens the menu "ledger"
    Then the open menu has the item "DIAMOND"
    And the lore of the item "DIAMOND" mentions "Compra"
    And the lore of the item "DIAMOND" mentions "De: Bia"
    And the open menu has the item "Bônus de boas-vindas"
    And the lore of the item "Bônus de boas-vindas" mentions "100 NDSC"
    # The SAME purchase, from the seller's side: 100 sale, 5 tax.
    When the player "Bia" opens the menu "ledger"
    Then the lore of the item "DIAMOND" mentions "Venda"
    And the lore of the item "DIAMOND" mentions "Para: Alex"
    And the lore of the item "DIAMOND" mentions "95 NDSC"
    And the open menu has the item "Imposto da venda"
    And the lore of the item "Imposto da venda" mentions "5 NDSC"

  Scenario: a refunded sale appears marked, it does not disappear
    Given the player "Alex" has 1000 NDSCoins
    And the player "Bia" announced 1 units of "DIAMOND" at 50 NDSCoins each
    And the player "Alex" buys 1 units of "DIAMOND" from "Bia"
    And the sale is refunded because delivery failed
    When the player "Alex" opens the menu "ledger"
    Then the lore of the item "DIAMOND" mentions "Estornado"
    When the player "Bia" opens the menu "ledger"
    Then the lore of the item "DIAMOND" mentions "Estornado"

  Scenario: the statement pages like Forbes
    Given the statement of "Alex" has "40" old sales
    When the player "Alex" opens the menu "ledger"
    Then the open menu has "28" statement rows
    And the open menu has the key "ledger.page.next"
    And the open menu does not have the key "ledger.page.prev"
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu is "ledger:2"
    And the open menu has "12" statement rows
    And the open menu has the key "ledger.page.prev"
    And the open menu does not have the key "ledger.page.next"

  Scenario: a paid weekly mission appears in the statement
    Given the weekly mission "Mate 300 zumbis" of "Alex" paid "70" NDSC
    When the player "Alex" opens the menu "ledger"
    Then the open menu has the item "Missão cumprida"
    And the lore of the item "Missão cumprida" mentions "70 NDSC"
    And the lore of the item "Missão cumprida" mentions "Mate 300 zumbis"

  Scenario: clicking a statement row does nothing beyond reading
    Given the player "Alex" joined the server for the first time
    When the player "Alex" opens the menu "ledger"
    And the player "Alex" clicks the item "Bônus de boas-vindas"
    Then the response is ok
    And the message mentions "só leitura"
