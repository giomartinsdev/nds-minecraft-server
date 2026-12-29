Feature: Signed wallet movement (charge and refund)

  The `POST /v1/wallets/adjust` route is the only path through which the plugin moves
  currency without being a purchase. `/craude` charges before calling the model and refunds
  when the gateway fails — and the two operations must be atomic and safe
  at the same time.

  ## Why a signed amount, and not two routes

  Charging and refunding are the same movement in opposite directions. Two routes would be
  two chances to send the wrong sign, and a refund that credits twice is
  worse than one that fails loudly. The route refuses a charge the balance does not cover and
  returns the CURRENT balance so the plugin can say how much is missing.

  ## Why the limit exists

  The route is reachable with the plugin's shared key. A bug that sends a
  huge number must be refused here, not drain (or gamble) a wallet.

  Scenario: charging debits the balance when there is currency
    Given a test server with the seed applied
    And the wallet of "Alex" has 20 coins
    When the plugin charges 5 coins from "Alex" for reason "craude"
    Then the response is 200
    And the adjustment was accepted
    And the balance in the adjustment response is 15
    And the wallet of "Alex" in the database has 15 coins

  Scenario: charging refuses when the balance doesn't cover
    Given a test server with the seed applied
    And the wallet of "Alex" has 3 coins
    When the plugin charges 5 coins from "Alex" for reason "craude"
    Then the response is 200
    And the adjustment was refused for insufficient balance
    And the balance in the adjustment response is 3
    And the wallet of "Alex" in the database has 3 coins

  Scenario: refunding returns the currency
    Given a test server with the seed applied
    And the wallet of "Alex" has 10 coins
    When the plugin refunds 5 coins to "Alex" for reason "craude-falhou"
    Then the response is 200
    And the adjustment was accepted
    And the balance in the adjustment response is 15
    And the wallet of "Alex" in the database has 15 coins

  Scenario: an absurd amount is refused
    Given a test server with the seed applied
    And the wallet of "Alex" has 20 coins
    When the plugin charges 100000 coins from "Alex" for reason "craude"
    Then the response is 400
    And the wallet of "Alex" in the database has 20 coins

  Scenario: the route requires the API key
    Given a test server with the seed applied
    And the wallet of "Alex" has 20 coins
    When the plugin charges 5 coins from "Alex" without the key
    Then the response is 401
    And the wallet of "Alex" in the database has 20 coins
