Feature: Wallet balances for the sidebar scoreboard

  The server sidebar scoreboard shows, every second, the coin of whoever is
  online. A scoreboard draws once per second (or more), for each player
  online — and the number must be the same for everyone looking at that instant.

  ## Why an aggregate, and not a route per player

  The question the scoreboard asks is always the same: "how much does each one have?". A route
  that receives a list of UUIDs returns exactly what the scoreboard needs to draw
  and nothing more. The alternative — N calls to a route per player — multiplies
  the RTT by the number of online players and makes the scoreboard show different instants for each
  line.

  ## Why the result is cached

  The number changes when SOMEONE earns or spends a coin, not when the clock ticks.
  Querying Postgres every second to answer the same thing is pure waste.
  The Redis cache keeps the aggregate for a few seconds and is invalidated the
  instant a wallet changes — the scoreboard never shows a stale balance after
  a purchase.

  ## Why the cache is optional

  With no Redis configured the route keeps answering, reading straight from Postgres. A
  scoreboard that falls because the cache fell would be worse than the scoreboard without cache: the cache
  is an optimization, never an availability dependency.

  Scenario: the scoreboard reads the balance of all requested players
    Given a test server with the seed applied
    And the wallet of "Alex" has 1234 coins
    And the wallet of "Bia" has 56 coins
    When the plugin asks for the balance of the wallets of "Alex" and "Bia"
    Then the response is 200
    And the balance of "Alex" in the response is 1234
    And the balance of "Bia" in the response is 56

  Scenario: a player without a wallet appears with zero
    Given a test server with the seed applied
    And the wallet of "Alex" has 10 coins
    When the plugin asks for the balance of the wallets of "Alex" and "Caio"
    Then the response is 200
    And the balance of "Caio" in the response is 0
    And the response has 2 wallets

  Scenario: an empty list answers empty, not an error
    Given a test server with the seed applied
    When the plugin asks for the balance of nobody's wallets
    Then the response is 200
    And the response has 0 wallets

  Scenario: without the API key the route is refused
    Given a test server with the seed applied
    When the plugin asks for the wallets' balance without the key
    Then the response is 401

  Scenario: an invalid UUID is refused
    Given a test server with the seed applied
    When the plugin asks for the wallet balance of the UUID "nao-e-um-uuid"
    Then the response is 400
    And the message mentions "uuid"

  Scenario: a repeated uuid does not appear twice
    Given a test server with the seed applied
    And the wallet of "Alex" has 77 coins
    When the plugin asks for the balance of the wallets of "Alex" and "Alex"
    Then the response is 200
    And the response has 1 wallet

  Scenario: the result stays cached between reads
    Given a test server with the seed applied
    And the wallet of "Alex" has 500 coins
    When the plugin asks for the balance of the wallets of "Alex"
    Then the response is 200
    And the balance of "Alex" in the response is 500
    When the plugin asks for the balance of the wallets of "Alex" again
    Then the response is 200
    And the balance of "Alex" in the response is 500
    And the second read did not go to the database

  Scenario: a purchase invalidates the cache right away
    Given a test server with the seed applied
    And the wallet of "Alex" has 500 coins
    When the plugin asks for the balance of the wallets of "Alex"
    Then the balance of "Alex" in the response is 500
    When the wallet of "Alex" now has 400 coins
    And the plugin asks for the balance of the wallets of "Alex" again
    Then the balance of "Alex" in the response is 400

  Scenario: without Redis the route keeps answering
    Given a test server with the seed applied
    And the wallet of "Alex" has 321 coins
    When the plugin asks for the balance of the wallets of "Alex" without cache
    Then the response is 200
    And the balance of "Alex" in the response is 321
