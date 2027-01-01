# The audit journal
#
# Every path that stores an item or moves a coin writes to a Postgres
# table. Instead of instrumenting each function (and forgetting one), the database writes
# the journal: one row per row change, with the full BEFORE and AFTER.
#
# ## Why in the database and not in the code
#
# The `Trim` fixes a deposit with `UPDATE qty`, overwriting the quantity. A
# log written by the application would need to remember to record the old value in
# each of the four paths (deposit, withdraw, restore, correct). The
# trigger sees the whole row before and after, so the old value exists even
# when the code discards it — and a new path that forgets to log keeps
# being audited.
#
# ## What the journal is NOT
#
# It is not a state table: nothing here is read to draw the chest. It is the
# ledger. If it disagrees with `storage.virtual_slots`, the journal is the truth and the state is the
# suspect.
#
# ## Actor
#
# The journal records the owner of the ROW when it has one (`player_uuid`, `seller_uuid`,
# `buyer_uuid`). It does not record "who clicked" when the row lacks that data
# (`ops.module_flags` stores the switch, not the admin). The path for that is the
# event trail, which carries the player in the payload — not an invented field.

Feature: Audit journal for items and money

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------------- custody

  Scenario: depositing stores the whole row in the journal
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the journal records 1 creation in "storage.virtual_slots" by "Alex"
    And the journal shows 64 units of "diamond" at the creation of slot 0 of "Alex"
    And the journal keeps the payload and the material of the creation of slot 0 of "Alex"

  Scenario: withdrawing appears in the journal as an exit, not as a disappearance
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    Then the journal records 1 change in "storage.virtual_slots" by "Alex"
    And the journal shows the removal of slot 0 of "Alex"

  Scenario: restoring a delivery that failed is also recorded
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    And the item delivery fails and the slot is restored
    Then the journal records 2 changes in "storage.virtual_slots" by "Alex"
    And the journal shows the return of slot 0 of "Alex"

  # The gap the journal closes: the partial correction overwrites `qty`, and without
  # the BEFORE in the journal the original stack of 64 would not exist anywhere.
  Scenario: the partial correction stores the previous quantity
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    And the deposit removal fails and 40 units left
    Then the journal shows the quantity of slot 0 of "Alex" changing from 64 to 40

  Scenario: depositing zero undoes the deposit and the journal shows the exit
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    And the deposit removal fails and 0 units left
    Then the journal shows the removal of slot 0 of "Alex"

  Scenario: one player's journal does not receive another's row
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the journal has no creation in "storage.virtual_slots" by "Bia"

  Scenario: the shelf is audited by the same journal
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" on the shelf
    Then the journal records 1 creation in "shop.shelf_items" by "Alex"

  # --------------------------------------------------------------- money

  Scenario: the purchase moves two wallets and the journal shows both
    Given the player "Alex" has 1000 NDSCoins
    And the player "Bia" announced 1 units of "DIAMOND" at 50 NDSCoins each
    When the player "Alex" buys 1 units of "DIAMOND" from "Bia"
    Then the journal records a change in "coins.wallets" by "Alex"
    And the journal records a change in "coins.wallets" by "Bia"
    # The city hall shop is gone: there is no more municipal treasury moving money
    # on a sale between players. The price goes entirely from buyer to seller.
    And the journal records no change in "public.treasury"

  Scenario: the welcome bonus credits and records who received it
    When the player "Alex" joins the server for the first time
    Then the journal records a change in "coins.wallets" by "Alex"
    And the journal records 1 creation in "coins.welcome_bonuses" by "Alex"

  Scenario: the admin module switch is recorded
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Baú virtual"
    Then the journal records a change in "ops.module_flags"

  # --------------------------------------------------------------- events

  # The journal says the ROW changed; the event says what the player DID. Both
  # exist because they answer different questions: "how was the chest at 3am" is
  # journal, "who deposited and when" is event.

  Scenario: the deposit publishes the item stored event
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the event journal records "storage.item_stored" of "Alex"

  Scenario: the withdrawal publishes the item withdrawn event
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" withdraws slot "0" from the chest
    Then the event journal records "storage.item_withdrawn" of "Alex"

  Scenario: a poll vote is persisted as an event
    Given the poll "mayor" has the option "Mayor"
    When the player "Alex" votes for "Mayor"
    Then the event journal records "poll.vote_cast" of "Alex"

  Scenario: the purchase is persisted as an event
    Given the player "Alex" has 1000 NDSCoins
    And the player "Bia" announced 1 units of "DIAMOND" at 50 NDSCoins each
    When the player "Alex" buys 1 units of "DIAMOND" from "Bia"
    Then the event journal records "shop.sale_completed" of "Alex"

  # ------------------------------------------------------------ immutable

  Scenario: the journal cannot be edited or deleted
    Given the player "Alex" has 64 units of "diamond" in the backpack
    And the player "Alex" deposits the "64" units of "diamond" in the chest
    When the database tries to change the journal
    Then the journal change is refused
    When the database tries to delete the journal
    Then the journal removal is refused

  Scenario: the event journal is also immutable
    Given the player "Alex" has 64 units of "diamond" in the backpack
    And the player "Alex" deposits the "64" units of "diamond" in the chest
    When the database tries to delete the event journal
    Then the journal removal is refused
