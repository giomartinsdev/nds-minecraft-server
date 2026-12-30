# The heart does NOT become an item to be sold.
#
# ## The difference this feature protects
#
# The old path turned ownership into a voucher (`NETHER_STAR`) that the player
# took to the shop: the heart left the collection, became a loose item and could be
# duplicated, lost in a chest or sold twice. Now the listing is OWNERSHIP: the
# owner keeps it until someone buys it, and the purchase emits the line
# `hearts vender <kind> <uuid do vendedor>`, which the jar applies. Nothing is delivered to the
# inventory — that is why `result.Item` must remain empty.
#
# ## What the API guarantees on its own
#
# - the listing carries `heart_kind`, so the market knows that it is a heart;
# - the purchase revalidates owner and trade counter INSIDE the transaction, before
#   charging;
# - a dead listing (a heart that left the seller or spent its trades) is removed from the
#   shop instead of offering something nobody can sell;
# - the refund returns the money and the listing, because the transfer is the only
#   end that can fail after charging.

Feature: The heart is listed and sold as ownership, without becoming an item

  Background:
    Given a test server with the seed applied
    And the player "Alex" has 100 NDSCoins
    And the player "Bia" has 100 NDSCoins
    And the plugin records that the heart "zombie" belongs to the player "Alex"

  Scenario: confirming the price creates an ownership listing
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks sell the heart "zombie" in the shop
    Then the response is ok
    And the response asks for the prompt "hearts_price:zombie"
    When the player "Alex" types the price "25" at the heart prompt
    Then the response is ok
    And the open menu is "hearts_transfer:zombie"
    And the heart listing "zombie" is in the shop for 25 NDSCoins
    And the player "Alex" has 1 listing
    And the player "Alex" has 100 NDSCoins

  Scenario: the listing appears in the owner's shop and in the market
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks sell the heart "zombie" in the shop
    Then the response is ok
    And the response asks for the prompt "hearts_price:zombie"
    When the player "Alex" types the price "25" at the heart prompt
    Then the response is ok
    And the player "Alex" opens their own shop
    Then the open menu has the item "Coração de Zumbi"
    And the lore of the item "Coração de Zumbi" mentions "posse"
    And the item named "Coração de Zumbi" uses the material "ROTTEN_FLESH"
    And the item named "Coração de Zumbi" uses the model "icons/coracao_zumbi"
    When the player "Bia" opens the menu "shop"
    Then the open menu has the item "Coração de Zumbi"

  Scenario: buying the heart charges and orders the ownership transfer
    Given the player "Alex" listed the heart "zombie" for 25 NDSCoins
    When the player "Bia" opens the menu "shop"
    And the player "Bia" clicks the item "Coração de Zumbi"
    Then the response is ok
    And the response commands to sell the heart "zombie" of "Alex"
    And the response carries the id of the recorded sale
    And the response does not deliver an item
    And the wallet of "Bia" has 75 NDSCoins
    And the player "Alex" has 0 listings

  Scenario: the refund returns the money and the listing
    Given the player "Alex" listed the heart "zombie" for 25 NDSCoins
    And the player "Bia" bought the heart "zombie" in the shop
    When the sale is refunded because delivery failed
    Then the wallet of "Bia" has 100 NDSCoins
    And the player "Alex" has 1 listing
    And the heart listing "zombie" is in the shop for 25 NDSCoins

  Scenario: a heart that spent its trades cannot be listed
    Given the plugin records that the heart "zombie" belongs to the player "Alex" with 5 transfers
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks sell the heart "zombie" in the shop
    And the player "Alex" types the price "25" at the heart prompt
    Then the response is not ok
    And the message mentions "abrir mão"
    And the player "Alex" has 0 listings

  Scenario: a released heart resets its trades for the next owner
    Given the plugin records that the heart "zombie" belongs to the player "Alex" with 5 transfers
    And the plugin tries to remove the heart "zombie" from the player "Alex"
    And the plugin records that the heart "zombie" belongs to the player "Alex"
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks sell the heart "zombie" in the shop
    And the player "Alex" types the price "25" at the heart prompt
    Then the response is ok
    And the open menu is "hearts_transfer:zombie"
    And the heart listing "zombie" is in the shop for 25 NDSCoins

  Scenario: a heart that left the seller removes the listing from the shop
    Given the player "Alex" listed the heart "zombie" for 25 NDSCoins
    And the plugin records that the heart "zombie" belongs to the player "Caio"
    When the player "Bia" opens the menu "shop"
    And the player "Bia" clicks the item "Coração de Zumbi"
    Then the response is not ok
    And the message mentions "não está mais com o vendedor"
    And the wallet of "Bia" has 100 NDSCoins
    And the player "Alex" has 0 listings
