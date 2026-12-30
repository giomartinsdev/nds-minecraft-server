Feature: NDSCoin — login bonus, daily and weekly missions and tax

  NDSCoin is no longer a daily reward: the first access to the server pays a
  one-time bonus of 100, and the money comes from five rotating daily missions and
  four harder, better-paid weekly missions on the root screen `ndscoin`.
  Mission rewards are paid out automatically when the player completes them — the
  online feed carries the stats snapshot on every poll and pays once.
  Every purchase burns 5% of the value as tax, so the economy does not inflate.

  The bonus is one-time per player, the rotations are the same for all
  servers and replicas (per day and per week), and the payout is idempotent.

  Background:
    Given a test server with the seed applied

  # --------------------------------------------------------- first login

  Scenario: first login credits exactly 100 NDSCoins
    When the player "Alex" joins the server for the first time
    Then the response is ok
    And the bonus of "Alex" was granted
    And the wallet of "Alex" has 100 NDSCoins
    And the bonus of "Alex" has 100 NDSCoins in the database

  Scenario: the bonus is one-time per player
    Given the player "Alex" joined the server for the first time
    When the player "Alex" joins the server for the first time
    Then the response is ok
    And the bonus of "Alex" was not granted again
    And the wallet of "Alex" has 100 NDSCoins

  Scenario: an existing player receives the bonus once
    Given the player "Alex" has 250 NDSCoins
    When the player "Alex" joins the server for the first time
    Then the bonus of "Alex" was granted
    And the wallet of "Alex" has 350 NDSCoins

  Scenario: the dev bootstrap leaves everyone with exactly 100
    Given the player "Alex" has 1234 NDSCoins
    And the player "Bia" has 7 NDSCoins
    When the dev bootstrap runs with 100
    Then the wallet of "Alex" has 100 NDSCoins
    And the wallet of "Bia" has 100 NDSCoins
    And the player "Bia" spends all NDSCoins
    When the dev bootstrap runs with 100 again
    Then the wallet of "Bia" has 0 NDSCoins

  Scenario: players already seeded in dev do not receive the bonus twice
    Given the player "Alex" has 1234 NDSCoins
    When the dev bootstrap runs with 100
    And the player "Alex" joins the server for the first time
    Then the bonus of "Alex" was not granted again
    And the wallet of "Alex" has 100 NDSCoins

  # ------------------------------------------------------------- the root screen

  Scenario: the home has the Coins door in the center, without repeating Pix
    When the player "Alex" opens the menu "nds"
    Then the item in slot 22 is "Coins"
    And the open menu does not have the item "Guildas"
    And the open menu does not have the item "Pix"
    When the player "Alex" clicks the item "Coins"
    Then the open menu is "ndscoin"

  Scenario: the screen shows balance, Pix, five daily missions and four weekly ones
    Given the player "Alex" has 100 NDSCoins
    When the player "Alex" opens the menu "ndscoin"
    Then the open menu has the item "NDSCoin"
    And the lore of the item "NDSCoin" mentions "100 NDSC"
    And the lore of the item "NDSCoin" mentions "automaticamente"
    And the item in slot 22 is "Enviar Pix"
    And the open menu has the item "Enviar Pix"
    And the open menu has "5" daily missions
    And the open menu has "4" weekly missions
    And the open menu does not have two items in the same slot

  Scenario: Pix leaves the NDSCoin screen
    When the player "Alex" opens the menu "ndscoin"
    And the player "Alex" clicks the item "Enviar Pix"
    Then the open menu is "pix"

  Scenario: the shop no longer has the wallet or the daily reward
    When the player "Alex" opens the menu "shop"
    Then the open menu does not have the item "Pegar NDSCoin"
    And the open menu does not have the item "Resgate diário"

  # --------------------------------------------------------------- missions

  Scenario: the five missions are the same during the day and change the next day
    When the player "Alex" opens the menu "ndscoin"
    Then today's missions are five and without repetition
    And tomorrow's missions are different from today's

  Scenario: the nerf and fishing apply from the next day onward
    # The cutoff is by DATE: day 10 already started with the old table and does not change
    # under players while they are playing. From day 11 onward the rotation is the new one —
    # no PvP (the kill-player missions became fishing) and with rewards
    # from ~40% of the previous value; the rewards were doubled again later.
    Then the missions of the day "2026-12-10" pay at most 145 NDSCoins
    And the missions of the day "2026-12-11" have no PvP mission
    And the missions of the day "2026-12-11" pay at most 116 NDSCoins

  Scenario: completing a mission credits the reward once
    Given the player "Alex" opened NDSCoin without progress
    When the player "Alex" completes mission 1
    Then the response is ok
    And the wallet of "Alex" has the reward of mission 1
    When the player "Alex" completes mission 1 again
    Then the response is not ok
    And the wallet of "Alex" still has the reward of mission 1

  Scenario: an incomplete mission does not pay
    Given the player "Alex" opened NDSCoin without progress
    When the player "Alex" tries to claim mission 1 without progress
    Then the response is not ok
    And the message mentions "incompleta"
    And the wallet of "Alex" has 0 NDSCoins

  Scenario: the next day claimed missions are not marked again
    Given the player "Alex" opened NDSCoin without progress
    When the player "Alex" completes mission 1
    And it is already the next day
    And the player "Alex" opens the menu "ndscoin"
    Then the open menu does not have any claimed mission
    And the open menu has "5" daily missions

  # ---------------------------------------------------------- weekly

  Scenario: the weekly missions are four, varied and valid for the whole week
    When the player "Alex" opens the menu "ndscoin"
    Then today's weekly missions are four and without repetition
    And next week's weekly missions are different from today's

  Scenario: the weekly missions are harder and pay better
    When the player "Alex" opens the menu "ndscoin"
    Then weekly missions are harder and pay more than daily ones

  Scenario: a completed weekly mission pays on its own and does not pay again
    Given the inbox of "Alex" was read "10" minutes ago
    And the missions of "Alex" start counting now
    And the feed of "Alex" carries weekly mission 1 completed
    Then the notification feed of "Alex" has an event of type "mission"
    And the wallet of "Alex" received the reward of weekly mission 1
    When the balance of "Alex" is recorded
    And the feed of "Alex" carries weekly mission 1 completed
    Then weekly mission 1 of "Alex" was not paid twice
    And the balance of "Alex" stays the same

  Scenario: the next week claimed weekly missions are not marked again
    Given the inbox of "Alex" was read "10" minutes ago
    And the missions of "Alex" start counting now
    And the feed of "Alex" carries weekly mission 1 completed
    Then the notification feed of "Alex" has an event of type "mission"
    And the wallet of "Alex" received the reward of weekly mission 1
    When it is already the next week
    And the player "Alex" opens the menu "ndscoin"
    Then the open menu does not have any claimed weekly mission
    And the open menu has "4" weekly missions

  # ---------------------------------------------------------------- tax

  Scenario: the 5% tax comes out of the seller
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    When the player "Alex" buys 1 units of "gunpowder" from "Bia"
    Then the wallet of "Alex" has 0 NDSCoins
    And the wallet of "Bia" has 95 NDSCoins
    And the total NDSCoins on the server is 95

  Scenario: the tax appears in the seller's statement
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    And the player "Alex" buys 1 units of "gunpowder" from "Bia"
    When the player "Bia" opens the menu "ledger"
    Then the open menu has the item "Imposto da venda"
    And the lore of the item "Imposto da venda" mentions "5 NDSC"
    And the lore of the item "gunpowder" mentions "95 NDSC"

  Scenario: the refund returns the tax to the buyer
    Given the player "Alex" has 100 NDSCoins
    And the player "Bia" announced 1 units of "gunpowder" at 100 NDSCoins each
    And the player "Alex" buys 1 units of "gunpowder" from "Bia"
    And the sale is refunded because delivery failed
    Then the wallet of "Alex" has 100 NDSCoins
    And the wallet of "Bia" has 0 NDSCoins
    And the total NDSCoins on the server is 100

  # ---------------------------------------------------------------- statement

  Scenario: the bonus and the mission appear in the statement
    Given the player "Alex" joined the server for the first time
    And the player "Alex" opened NDSCoin without progress
    And the player "Alex" completes mission 1
    When the player "Alex" opens the menu "ledger"
    Then the open menu has the item "Bônus de boas-vindas"
    And the lore of the item "Bônus de boas-vindas" mentions "100 NDSC"
    And the open menu has the item "Missão cumprida"
