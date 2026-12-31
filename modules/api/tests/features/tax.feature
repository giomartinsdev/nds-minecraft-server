# The tax rate is the piece of every sale that leaves circulation. It was born
# fixed at 5% (a constant in the code) and now it is an admin setting: the central
# (`ndsa`) shows the current rate and asks for the new one in chat, like the professions
# cap.
#
# ## Why the rate does not rewrite the past
#
# Tax is recorded PER SALE (`sales.tax`). Changing the rate changes the next
# sale, never the statement of a sale that already happened — whoever paid 10% paid
# 10%, and the refund returns the exact amount that left.
#
# ## Why the default lives in the code and not in the seed
#
# The row belongs to the ADMIN, like the modules switch: database without a row = 5%, and the
# seed never overwrites it. Thus a deploy does not undo the adjustment.

Feature: Admin-configurable tax rate

  Background:
    Given a test server with the seed applied

  Scenario: without adjustment, the rate is the usual 5%
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    When the player "Alex" buys 1 units of "gunpowder" from "Bia"
    Then the wallet of "Alex" has 0 NDSCoins
    And the wallet of "Bia" has 95 NDSCoins
    And the total NDSCoins on the server is 95

  Scenario: the central shows the current rate
    When the admin "PedroDkk" opens the menu "ndsa"
    Then the response is 200
    And the open menu has the item "Taxa de imposto"
    And the lore of the item "Taxa de imposto" mentions "5%"

  Scenario: the admin changes the rate and the next sale already uses the new one
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    When the admin "PedroDkk" opens the menu "ndsa"
    And the admin "PedroDkk" clicks the item "Taxa de imposto"
    Then the response asks for text in chat
    And the prompt expects the text "5"
    When the admin "PedroDkk" answers the text "10"
    Then the response is ok
    And the message mentions "10%"
    # The central redraws with the new value, without going anywhere.
    And the open menu is "ndsa"
    And the lore of the item "Taxa de imposto" mentions "10%"
    # "Who changed the tax?" is a question the audit trail answers.
    And the journal records a change in "ops.server_settings"
    When the player "Alex" buys 1 units of "gunpowder" from "Bia"
    Then the wallet of "Alex" has 0 NDSCoins
    And the wallet of "Bia" has 90 NDSCoins
    And the total NDSCoins on the server is 90
    When the player "Bia" opens the menu "ledger"
    Then the lore of the item "Imposto da venda" mentions "10 NDSC"

  Scenario: zero rate exempts the sale, and the admin can revert
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    When the admin "PedroDkk" opens the menu "ndsa"
    And the admin "PedroDkk" clicks the item "Taxa de imposto"
    And the admin "PedroDkk" answers the text "0"
    Then the response is ok
    And the message mentions "isenta"
    When the player "Alex" buys 1 units of "gunpowder" from "Bia"
    Then the wallet of "Bia" has 100 NDSCoins
    And the total NDSCoins on the server is 100
    # Going back to 5% charges again: the adjustment is not one-time.
    When the admin "PedroDkk" opens the menu "ndsa"
    And the admin "PedroDkk" clicks the item "Taxa de imposto"
    And the admin "PedroDkk" answers the text "5"
    Then the response is ok
    And the lore of the item "Taxa de imposto" mentions "5%"

  Scenario: an old sale keeps the tax it paid
    Given the player "Alex" has 200 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    When the admin "PedroDkk" opens the menu "ndsa"
    And the admin "PedroDkk" clicks the item "Taxa de imposto"
    And the admin "PedroDkk" answers the text "10"
    And the player "Alex" buys 1 units of "gunpowder" from "Bia"
    # The rate drops to zero AFTER the sale: the statement cannot rewrite
    # the tax that already left circulation.
    When the admin "PedroDkk" opens the menu "ndsa"
    And the admin "PedroDkk" clicks the item "Taxa de imposto"
    And the admin "PedroDkk" answers the text "0"
    And the player "Bia" opens the menu "ledger"
    Then the lore of the item "Imposto da venda" mentions "10 NDSC"
    And the lore of the item "gunpowder" mentions "90 NDSC"

  Scenario Outline: an invalid value is rejected without changing the rate
    When the admin "PedroDkk" opens the menu "ndsa"
    And the admin "PedroDkk" clicks the item "Taxa de imposto"
    And the admin "PedroDkk" answers the text "<valor>"
    Then the response is not ok
    And the message mentions "entre 0 e 100"
    # The setting remains the previous one: nothing was recorded.
    And the configured tax rate is "5"
    And the lore of the item "Taxa de imposto" mentions "5%"

    Examples:
      | valor |
      | -1    |
      | 101   |
      | abc   |
      | 10,5  |
      | 5%    |

  Scenario: a regular player does not see or change the rate
    When the player "Alex" opens the menu "ndsa"
    Then the response is 403
    When the player "Alex" tries to click the key "shop.admin.tax" of the menu "ndsa"
    Then the response is not ok
    And the message mentions "permissão"
