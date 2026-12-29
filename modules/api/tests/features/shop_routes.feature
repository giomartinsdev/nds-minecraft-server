# Attacks against the shop through the HTTP ROUTES, not through the bus
#
# ## Why this feature exists separately from `shop.feature`
#
# `shop.feature` calls the BUS directly for `refund`, `restore` and `cancel`. That
# proves the business rule, but skips the HANDLER — and it is in the handler that
# `caller` validation, the `taken` requirement and JSON conversion live. A handler
# that accepted `taken: -1`, or treated an empty `caller` as "anyone",
# would pass green in the current suite.
#
# Here each attack is a real `POST` against the real router, with the real
# API key. It is the surface a compromised client would see — and the only one that
# will ever receive a request from someone other than the plugin.
#
# ## What is NOT here, and why
#
# There is no "player forges the UUID" scenario: the plugin is what puts the UUID in the body,
# from the player's connection, and the route trusts the API key for that. Someone
# forging a UUID has the key in hand, and then the shop is the least of the problems. What
# can be guaranteed without the key in hand is what follows below.

Feature: The compensation routes are not a back door

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------- authentication first
  #
  # Every `/v1` route requires the key. If one of them were anonymous, any scanner
  # that found the host could refund sales. `healthz` is the only declared
  # exception and touches nothing.

  Scenario: refund without the API key does not pass
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Alex" buys 1 units of "gunpowder" from "Bia"
    When I call the route "POST /v1/sales/SALE_ID/refund" without the key
    Then the HTTP response is 401
    And the wallet of "Alex" has 90 NDSCoins

  Scenario: restoration without the API key does not pass
    Given the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    When I call the route "POST /v1/listings/LISTING_ID/restore" without the key
    Then the HTTP response is 401

  # ------------------------------------------------------ identity on restore
  #
  # `restore` takes a listing out of `removed_at`, returning the item to custody. A
  # removed listing is one whose item IS already in the owner's hand, so returning it
  # puts up for sale an item nobody has in custody — the owner sells twice.
  # The route requires `caller` and checks it against the owner; missing is 400, and the
  # repository also fails closed, so no other caller forgets.

  Scenario: restoring without saying who is calling is rejected by the handler
    Given the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Bia" removed their own listing
    When I call the route to restore the listing of "Bia" without caller
    Then the HTTP response is 400
    And the player "Bia" has 0 listings

  Scenario: restoring someone else's listing, while saying who is calling, is rejected
    Given the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Bia" removed their own listing
    When the player "Alex" calls the route to restore the listing of "Bia"
    Then the response is not ok
    # "não existe mais" would be a lie: the listing exists, it just is not theirs. The
    # phrase matters because the plugin shows it to the player and an operator reads it in the log
    # when investigating custody.
    And the message mentions "não é seu"
    And the player "Bia" has 0 listings

  Scenario: restoring your own listing with a failed delivery returns the item to the shop
    Given the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Bia" removed their own listing
    When the route to restore the listing of "Bia" is called by the owner
    Then the response is ok
    And the player "Bia" has 1 listing
    And the listing of "Bia" has 1 units

  # --------------------------------------- the chest and the shelf (same door)
  #
  # `restore` and `trim` of the chest and the shelf exist for the same reason as the
  # listing `restore`: the item left custody in the API and delivery can fail
  # in the plugin. The routes are new, so they need the SAME proof: the key is
  # required, `caller` is mandatory and nobody compensates another person's
  # custody. Without that, a new route would be the back door that this feature
  # exists to close.

  Scenario: restoring the chest without the API key does not pass
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When I call the route "POST /v1/storage/STORAGE_ID/restore" without the key
    Then the HTTP response is 401

  Scenario: restoring the shelf without the API key does not pass
    Given the player "Alex" deposits the "4" units of "diamond" on the shelf
    When I call the route "POST /v1/shelf/SHELF_ID/restore" without the key
    Then the HTTP response is 401

  Scenario: restoring the chest without saying who is calling is rejected by the handler
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When I call the route to restore the chest of "Alex" without caller
    Then the HTTP response is 400

  Scenario: restoring the shelf without saying who is calling is rejected by the handler
    Given the player "Alex" deposits the "4" units of "diamond" on the shelf
    When I call the route to restore the shelf of "Alex" without caller
    Then the HTTP response is 400

  Scenario: correcting the chest deposit without saying who is calling is rejected
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When I call the route to trim the chest of "Alex" without caller
    Then the HTTP response is 400

  Scenario: correcting the shelf deposit without saying who is calling is rejected
    Given the player "Alex" deposits the "4" units of "diamond" on the shelf
    When I call the route to trim the shelf of "Alex" without caller
    Then the HTTP response is 400

  Scenario: correcting the chest with negative taken is rejected by the handler
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When the player "Alex" calls the route to trim the chest saying that -1 units left
    Then the HTTP response is 400
    And the chest of "Alex" has 4 units of "diamond"

  # Custody belongs to ONE player. If the route accepted another person's `caller`, a
  # client with the key would move the item from someone's chest to their own.
  Scenario: restoring another person's chest through the route is rejected
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When the player "Bia" calls the route to restore the chest of "Alex"
    Then the response is not ok
    And the message mentions "não é seu"

  Scenario: correcting another person's chest deposit through the route is rejected
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When the player "Bia" calls the route to trim the chest of "Alex" saying that 0 units left
    Then the response is not ok
    And the message mentions "não é seu"
    And the chest of "Alex" has 4 units of "diamond"

  # And the owner can, which is the path the plugin actually uses.
  Scenario: the owner restores their own chest withdrawal through the route
    Given the player "Alex" stored 4 units of "diamond" in the chest
    And the player "Alex" withdraws slot "0" from the chest
    When the route to restore the chest of "Alex" is called by the owner
    Then the response is ok
    And the chest of "Alex" has 4 units of "diamond"

  Scenario: the owner corrects their own chest deposit through the route
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When the route to trim the chest of "Alex" is called by the owner saying that 2 units left
    Then the response is ok
    And the chest of "Alex" has 2 units of "diamond"

  Scenario: the owner corrects their own shelf deposit through the route
    Given the player "Alex" deposits the "4" units of "diamond" on the shelf
    When the route to trim the shelf of "Alex" is called by the owner saying that 3 units left
    Then the response is ok
    And the shelf of "Alex" has 3 units of "diamond"

  Scenario: correcting the deposit twice through the route inflates nothing
    Given the player "Alex" stored 4 units of "diamond" in the chest
    When the route to trim the chest of "Alex" is called by the owner saying that 2 units left
    And the route to trim the chest of "Alex" is called by the owner saying that 2 units left again
    Then the chest of "Alex" has 2 units of "diamond"

  # ----------------------------------------------------------- invalid numbers
  #
  # A cancellation's `taken` is a number coming from outside. Negative cannot
  # mean "return everything" (would become items out of nowhere), and absent cannot become
  # zero by accident (would erase the whole listing).

  Scenario: cancelling with negative taken is rejected by the handler
    Given the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When I call cancel for the listing of "Bia" with taken -1
    Then the HTTP response is 400
    And the listing of "Bia" has 5 units

  Scenario: cancelling without taken is rejected by the handler
    Given the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When I call cancel for the listing of "Bia" without taken
    Then the HTTP response is 400
    And the listing of "Bia" has 5 units

  Scenario: cancelling someone else's listing through the route is rejected
    Given the player "Bia" announced 5 units of "gunpowder" at 10 NDSCoins each
    When the player "Alex" calls cancel for the listing of "Bia" saying that 5 units left
    Then the response is not ok
    And the listing of "Bia" has 5 units

  # ------------------------------------------------- the ENCODED ids in the URL
  #
  # The Java plugin builds the URL with `URLEncoder.encode(screenId)`, which turns the
  # `:` into `%3A`. Slug screens depend on this: someone's shop
  # (`shop:<uuid>`), the price screen (`shop_price:<id>`), a poll and a voice
  # group. Unit purchase is not a screen: the click returns the prompt
  # `shop_buy:<id>` and the quantity comes back through chat.
  #
  # Measured against the dev API: `/v1/screens/shop%3A<uuid>` responded 404
  # "não encontrado" while `/v1/screens/shop:<uuid>` responded 200. That is,
  # NONE of those screens opened in the game — the router does not unescape the parameter — and
  # the old test did not catch it because it builds the URL with a raw `:`.
  #
  # The scenario uses the plugin's path, not the convenient one: it is the URL the player
  # receives.

  Scenario: someone's shop opens with the id encoded as the plugin sends it
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the shop of "Bia" through the encoded URL
    Then the HTTP response is 200
    And the open menu has the item "gunpowder"

  Scenario: the price screen opens with the id encoded
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    And the player "Alex" puts the item in hand on the shelf
    When the player "Alex" opens the price screen through the encoded URL
    Then the HTTP response is 200
    And the open menu is the price screen
    And the open menu has the item "Por unidade"
    And the open menu has the item "Lote inteiro (atacado)"

  # ---------------------------------------------------------------- idempotence
  #
  # The refund is called when delivery fails. If the call is repeated (the
  # plugin retries, or the player reconnects and the client resends), the second
  # POST cannot pay again. The route is the same; the effect must be none.

  Scenario: refunding the same sale twice through the route pays only once
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 10 NDSCoins each
    And the player "Alex" buys 1 units of "gunpowder" from "Bia"
    When I call the route to refund the last sale
    And I call the route to refund the last sale again
    Then the wallet of "Alex" has 100 NDSCoins
    And the wallet of "Bia" has 0 NDSCoins
