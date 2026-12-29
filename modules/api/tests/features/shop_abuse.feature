# Attacks against the shop — what a malicious player would try
#
# The `shop.feature` feature proves the shop WORKS. This one proves it cannot
# BE ABUSED. The difference matters because the two failures have opposite
# costs: a functional bug shows up (the player complains), a duplication hole
# is silent and grows over time.
#
# Each scenario here attacks a concrete hypothesis, not generic behavior:
#
#   1. duplicating an item using the COMPENSATION path (`restore`), which exists
#      precisely to fix a failed delivery;
#   2. hiding or deleting another player's listing (`cancel`);
#   3. overflowing a number somewhere other than the purchase total;
#   4. forging the purchase prompt to buy from yourself and move money in
#      a circle.
#
# Nothing here tests "the server is polite". It tests whether money and the item
# remain countable after the attack.

Feature: The shop resists abuse

  Background:
    Given a test server with the seed applied

  # ----------------------------------------------- the compensation path
  #
  # `restore` is the route the plugin calls AFTER the player left: the owner
  # clicked their own listing, took the item, the backpack was full and delivery
  # failed. The route returns the listing to custody.
  #
  # The hole: it accepts an empty `caller`. With an empty `caller` the SQL does not filter
  # seller, so ANY removed listing returns to the shop. And a removed
  # listing is precisely one whose item is already in the owner's hand — returning it
  # puts up for sale an item nobody has in custody. The owner sells twice.
  #
  # The deployed plugin already sends `caller` (confirmed in the jar), so requiring the
  # parameter does not break the rollback.

  Scenario: restoring without saying who is calling does not return the listing to custody
    Given the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Bia" removed their own listing with delivery failing
    When the listing of "Bia" is restored without caller
    Then the response is not ok
    And the player "Bia" has 0 listings

  Scenario: restoring without saying who is calling does not duplicate a listing that already returned to hand
    Given the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Bia" removed their own listing
    When the listing of "Bia" is restored without caller
    Then the response is not ok
    And the player "Bia" has 0 listings

  # ---------------------------------------------------- deleting others' listings
  #
  # `cancel` shrinks or deletes a listing. With an empty `caller` the repository does not
  # filter owner (`ownerUUID != "" && ...`), so a wrong id from the plugin — or a
  # call with the key in hand — deletes another person's listing. The item vanishes from the
  # shop without the owner asking.

  Scenario: cancelling without saying who is calling deletes nobody's listing
    Given the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the listing of "Bia" is cancelled without caller because 0 units left
    Then the response is not ok
    And the player "Bia" has 1 listing
    And the listing of "Bia" has 5 units

  Scenario: cancelling another player's listing does not shrink the listing
    Given the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Alex" cancels the listing of "Bia" because 0 units left
    Then the response is not ok
    And the player "Bia" has 1 listing
    And the listing of "Bia" has 5 units

  # ---------------------------------------------------------- hostile numbers
  #
  # `cleanNumber` takes the chat text. A price that is only a separator becomes an empty
  # string — and an empty string cannot become price 0, nor 1, nor blow up the parse.

  Scenario: a price that is only a separator creates no listing
    Given the player "Alex" is holding 5 units of "gunpowder" in hand
    When the player "Alex" tries to announce the held item for ",00"
    Then the response is not ok
    And the player "Alex" has 0 listings

  Scenario: a quantity that is only a separator does not buy
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Alex" tries to buy ".00" units of "gunpowder" from "Bia"
    Then the response is not ok
    And the wallet of "Alex" has 100 NDSCoins

  Scenario: buying the maximum quantity at the maximum price creates no money
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 192 units of "gunpowder" at 1000000000 NDSCoins each
    When the player "Alex" tries to buy "192" units of "gunpowder" from "Bia"
    Then the response is not ok
    And the wallet of "Alex" has 100 NDSCoins
    And the listing of "Bia" has 192 units

  # ------------------------------------------------------ the own listing
  #
  # The seller who clicks their own item REMOVES the listing — that is the right path.
  # The attack is another one: sending the purchase prompt answer with their own
  # listing id. Then the purchase goes through no click at all, and the owner check has
  # to be in the purchase handler.

  Scenario: answering the purchase of your own listing through the prompt is rejected
    Given the player "Bia" has 100 NDSCoins
    And the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Bia" answers the purchase of their listing with "5"
    Then the response is not ok
    And the wallet of "Bia" has 100 NDSCoins
    And the listing of "Bia" has 5 units

  # ----------------------------------------------------------- integrity
  #
  # After all the attacks, the invariant that closes the shop: the sum of all
  # wallets must be exactly what the scenario created. An attack that
  # duplicated money would show up right here even if it passed all the others.

  Scenario: no attack changes the server's total NDSCoins
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" has 100 NDSCoins
    And the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Alex" cancels the listing of "Bia" because 0 units left
    And the player "Bia" answers the purchase of their listing with "5"
    And the player "Alex" tries to buy "192" units of "gunpowder" from "Bia"
    And the listing of "Bia" is restored without caller
    Then the total NDSCoins on the server is 200
