Feature: The menu item shows what it REALLY is

  An enchanted book, a potion with an effect and a renamed item are not
  "material + quantity": what distinguishes them lives in NBT, inside the payload that
  the plugin serialized. When the menu draws only the material, the player looks at a
  shelf with two identical books — one Afiação V, another Inquebrável III — and
  has no way to choose.

  ## The rule

  The render of a slot that represents a PLAYER ITEM carries `item_data`: the
  same opaque bytes that the listing stores. The plugin decodes that payload and
  draws the real ItemStack, so the client tooltip (enchantment,
  potion effect, durability, name) appears on mouseover — just like the
  inventory.

  `material` remains in the render: it is what the API uses to decide the icon and what
  an old plugin draws when it does not understand the payload. No new field is
  required, and a control slot (button, glass) simply does not send
  `item_data`.

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------- shelf

  Scenario: the item on the shelf carries the payload of what the player deposited
    Given the player "Alex" has 1 units of "enchanted_book" in the backpack
    When the player "Alex" puts the item in hand on the shelf
    Then the response is ok
    And the shelf item carries the deposited item payload

  Scenario: the published listing repeats the shelf payload
    Given the player "Alex" has 1 units of "potion" in the backpack
    When the player "Alex" puts the item in hand on the shelf
    And the player "Alex" sets the price of slot "0" of the shelf to "10"
    And the player "Alex" announces the last item of the shelf
    Then the listing of "Alex" carries the deposited item payload

  # ------------------------------------------------------------ chest

  Scenario: the chest draws the stored item with the payload
    Given the player "Alex" has 1 units of "splash_potion" in the backpack
    When the player "Alex" deposits the "1" units of "splash_potion" in the chest
    Then the chest item of "Alex" carries the stored payload

  # -------------------------------------------------------- seller's shop

  Scenario: the shop shows the listing as the item is, not as the material
    Given the player "Alex" has 1 units of "enchanted_book" in the backpack
    When the player "Alex" announces the held item for "50"
    And the player "Bea" opens the shop of "Alex"
    Then the listing drawn for "Bea" carries the deposited item payload

  # --------------------------------------------------------- controls

  Scenario: a menu button carries no payload at all
    When the player "Alex" opens the menu "shop"
    Then the item "Voltar" carries no payload

  Scenario: the purchase still delivers the listing payload
    Given the player "Alex" has 1 units of "potion" in the backpack
    When the player "Alex" announces the held item for "50"
    And the player "Bea" has 100 NDSCoins
    And the player "Bea" buys 1 units of "potion" from "Alex"
    Then the response delivers the item "potion" with 1 units
