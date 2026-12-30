# The market on one screen: every listing from everyone, grouped by item.
#
# ## Why this feature exists separately from `shop.feature`
#
# `shop.feature` pins down money and custody (buy, remove, refund). This one
# pins down DISCOVERY: the player opens the shop and sees what exists, without going shop
# to shop. The old model — one row per seller, and the item only after a
# click — forced visiting N shops to compare N prices for the same item.
#
# ## The rule that must not regress
#
# A group is the ITEM, not the material. An enchanted `STICK` and a regular `STICK` are
# the same materials and different items: grouping them would make the buyer think the
# cheap stick is the enchanted one. The group identity is (material, name, payload),
# and the payload is opaque to the API — compared byte by byte, never interpreted.

Feature: The market shows all items, grouped, on one screen

  Background:
    Given a test server with the seed applied

  # --------------------------------------------------------- the whole market

  Scenario: the market mixes items from all sellers
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 3 units of "diamond" at 100 NDSCoins each
    When the player "Alex" opens the menu "shop"
    Then the open menu has the item "gunpowder"
    And the open menu has the item "diamond"
    And the open menu has "2" groups

  Scenario: the same item from two sellers becomes a single row
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 4 units of "gunpowder" at 9 NDSCoins each
    When the player "Alex" opens the menu "shop"
    Then the open menu has "1" group
    And the lore of the item "gunpowder" mentions "2 ofertas"
    And the lore of the item "gunpowder" mentions "5 NDSC"

  # An enchanted `STICK` in creative and a regular `STICK` are the SAME material and
  # DIFFERENT items. Grouping by material would make the buyer compare a
  # Sharpness V with a stick.
  Scenario: an enchanted item is not grouped with the regular item
    Given the player "Bia" announced 10 units of "STICK" at 5 NDSCoins each
    And the player "Caio" announced an enchanted "STICK" for 50 NDSCoins
    When the player "Alex" opens the menu "shop"
    Then the open menu has "2" groups

  Scenario: the empty market shows a notice, not a hole
    When the player "Alex" opens the menu "shop"
    Then the open menu has the item "Nenhum item à venda"

  # ------------------------------------------------------------- the offers

  Scenario: clicking the item shows all offers for that item
    Given the player "Caio" announced 4 units of "gunpowder" at 9 NDSCoins each
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "gunpowder"
    Then the open menu has "2" listings
    And the open menu does not have two items in the same slot
    And the offer of "Bia" comes before the offer of "Caio"
    And the lore of the offer of "Bia" mentions "5 NDSC"
    And the lore of the offer of "Caio" mentions "9 NDSC"

  # Buying inside the group must buy from the SELLER of that row, not from the
  # cheapest in the group: it is the price the player clicked that counts.
  Scenario: buying inside the group buys from the seller of that offer
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 4 units of "gunpowder" at 9 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "gunpowder"
    And the player "Alex" buys the offer of "Caio" in 2 units
    Then the response is ok
    And the wallet of "Alex" has 82 NDSCoins
    And the wallet of "Bia" has 0 NDSCoins
    And the listing of "Caio" has 2 units

  Scenario: offers for an item return to the market
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "gunpowder"
    And the player "Alex" clicks the item "Voltar"
    Then the response is ok
    And the open menu is "shop"

  # Sorting inside offers reorders THE OFFERS: sending the player back to the
  # market in the middle of the comparison would lose the item they just opened.
  Scenario: sorting inside offers does not leave the item
    Given the player "Caio" announced 4 units of "gunpowder" at 9 NDSCoins each
    And the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "gunpowder"
    And the player "Alex" clicks the item "Mais baratos"
    Then the open menu has "2" listings
    And the offer of "Bia" comes before the offer of "Caio"

  # ---------------------------------------------------- the per-shop view

  # The grouped market is the default screen, but whoever looks for "what does so-and-so sell"
  # thinks in PEOPLE, not items. The button next to the wallet opens the old
  # view — one row per player — without removing the market from the path of whoever only
  # wants to compare prices.
  Scenario: the shop controls are on the same bar as Voltar and Fechar
    # Everything that is a shop button lives in the LAST row, together with Voltar/Fechar,
    # including the three sort filters: no controls in the header.
    When the player "Alex" opens the menu "shop"
    Then the item in slot 46 is "Minha loja"
    And the item in slot 46 has the head of "Alex"
    And the item in slot 47 is "Vender item"
    And the item in slot 49 is "Lojas dos jogadores"
    And the item in slot 45 is "Voltar"
    And the item in slot 53 is "Fechar"

  Scenario: the per-shop view lists players with a listing
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 3 units of "diamond" at 100 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Lojas dos jogadores"
    Then the open menu has "2" shops
    And the open menu has the item "Bia"
    And the open menu has the item "Caio"

  # Clicking a player inside this view opens THEIR shop: it is the old path,
  # preserved, and the reason the view exists.
  Scenario: clicking a player in the per-shop view opens their shop
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Lojas dos jogadores"
    And the player "Alex" clicks the item "Bia"
    Then the open menu is the shop of "Bia"
    And the open menu has the item "gunpowder"

  Scenario: the per-shop view returns to the market
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Lojas dos jogadores"
    And the player "Alex" clicks the item "Voltar"
    Then the open menu is "shop"

  Scenario: the empty per-shop view shows a notice
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Lojas dos jogadores"
    Then the open menu has the item "Nenhuma loja ainda"

  # --------------------------------------------------------------- sorting

  # The price of a bulk listing is the BATCH's (5 NDSC for the 64 units), not
  # the unit's. Dividing the batch by the quantity gave 5/64 = 0 as an integer, and the
  # row advertised "A partir de: 0 NDSC" in a market where nothing costs zero. The
  # honest number is what the buyer PAYS to start buying: per unit
  # the unit, in bulk the batch.
  Scenario: a bulk listing does not advertise "A partir de: 0"
    Given the player "Bia" announced 64 units of "glass" at 5 NDSCoins for the batch
    When the player "Alex" opens the menu "shop"
    Then the lore of the item "glass" mentions "A partir de: 5 NDSC"
    And the lore of the item "glass" does not mention "A partir de: 0 NDSC"

  # The active sort remains marked, now in the header (0..2), leaving the bottom
  # bar for the doors and page arrows.
  Scenario: the sort filters are in the header
    When the player "Alex" opens the menu "shop"
    Then the item in slot 0 is "Mais recentes"
    And the item in slot 1 is "Mais baratos"
    And the item in slot 2 is "Mais unidades"
    And the item in slot 6 is glass

  Scenario: newest first is the market's entry order
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 3 units of "diamond" at 100 NDSCoins each
    When the player "Alex" opens the menu "shop"
    Then the item "diamond" comes before the item "gunpowder"

  Scenario: sorting by price puts the cheapest first
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 3 units of "diamond" at 100 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Mais baratos"
    Then the item "gunpowder" comes before the item "diamond"

  Scenario: sorting by units puts the largest stock first
    Given the player "Bia" announced 10 units of "gunpowder" at 5 NDSCoins each
    And the player "Caio" announced 3 units of "diamond" at 100 NDSCoins each
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Mais unidades"
    Then the item "gunpowder" comes before the item "diamond"

  # The sort remains active on page 2: whoever browsed there does not want to go back
  # to the start of the list to find the next item.
  Scenario: the chosen sort survives pagination
    Given "40" players each have a listing of a different item
    When the player "Alex" opens the menu "shop"
    And the player "Alex" clicks the item "Mais baratos"
    And the player "Alex" clicks the item "Próxima página"
    Then the open menu has the title "&6&lLoja"
    And the open menu has "4" groups

  # ----------------------------------------------------------- pagination

  Scenario: groups paginate like polls
    Given "40" players each have a listing of a different item
    When the player "Alex" opens the menu "shop"
    Then the open menu has "36" groups
    # The arrows live in the bottom bar, as in every list: 51/52.
    And the item in slot 52 is "Próxima página"
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu has "4" groups
    And the item in slot 51 is "Página anterior"
    And the open menu does not have the item "Próxima página"
