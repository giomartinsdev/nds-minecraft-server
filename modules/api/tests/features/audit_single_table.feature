# One single trail
#
# Before there were FOUR audit tables: `audit_journal` (the trigger, with
# before/after), `event_journal` (the event, with author and intent),
# `storage_audit_log` (only SYNC/SYNC_CONFLICT) and `ui_icons_audit` (icon
# change). Four answers to "what happened" is one more than someone
# can reconcile: on the day two disagree, nobody knows which is valid.
#
# ## The separating column
#
# `audit_journal` remains with a `source` column:
#
#   trigger  the table row changed (complete before/after, written by the database)
#   event    the player DID something (event payload, written by the bus observer)
#   app      a flow that is neither row nor event (SYNC, icon change)
#
# The three keep answering different questions — it is the SAME book, with
# pages of different types. `entity` says about what: the table (trigger), the
# event name (event) or the flow (app).
#
# ## What this file protects
#
# 1. Every new write lands in the single table, with the right origin.
# 2. The old tables do not come back.
# 3. The trail remains append-only, including for event rows.

Feature: Single audit trail

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------------------ trigger

  Scenario: the deposit writes with origin "trigger"
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the trail has 1 record with source "trigger" in "storage.virtual_slots"
    And the trigger record keeps the "before" and the "after"

  # -------------------------------------------------------------------- event

  Scenario: the deposit event lands in the SAME table, with origin "event"
    Given the player "Alex" has 64 units of "diamond" in the backpack
    When the player "Alex" deposits the "64" units of "diamond" in the chest
    Then the trail has 1 record with source "event" in "storage.item_stored"
    And the event record "storage.item_stored" keeps the payload
    And the event record "storage.item_stored" has the author "Alex"

  # ---------------------------------------------------------------------- app

  Scenario: the chest sync writes in the same table, with origin "app"
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" syncs the native chest version 1 with the items:
      | slot | material | name      | qty |
      | 0    | emerald  | Esmeralda | 32  |
    Then the sync status is 200
    And the trail has 1 record with source "app" in "SYNC"
    And the app record keeps the previous and the new version

  Scenario: the sync refused by an old version also records, with origin "app"
    Given the player "Alex" stored 64 units of "diamond" in the chest
    When the player "Alex" syncs the native chest version 1 with the items:
      | slot | material | name      | qty |
      | 0    | emerald  | Esmeralda | 32  |
    And the player "Alex" tries to sync the native chest old version 1 with the items:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then the sync status is 409
    And the trail has 1 record with source "app" in "SYNC_CONFLICT"

  Scenario: the icon change writes in the same table, with origin "app"
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is ok
    And the trail has 1 record with source "app" in "set"
    And the app record keeps the icon "back"

  # ------------------------------------------------------------------ immutable

  Scenario: the event row is also immutable
    Given the player "Alex" has 64 units of "diamond" in the backpack
    And the player "Alex" deposits the "64" units of "diamond" in the chest
    When the database tries to delete the trail event row
    Then the removal of the event row is refused

  # -------------------------------------------------------------------- schema

  Scenario: there is only one trail table
    Then only "ops.audit_journal" exists as a trail table

  Scenario: the old trail tables no longer exist
    Then the table "event_journal" does not exist
    And the table "storage_audit_log" does not exist
    And the table "ui_icons_audit" does not exist

  Scenario: the retired legacy tables no longer exist
    Then the table "notification_prefs" does not exist
    And the table "special_shop_items" does not exist
    And the table "special_shop_overrides" does not exist
    And the table "special_shop_balance" does not exist
    And the table "special_purchases" does not exist
    And the table "treasury" does not exist
    And the table "treasury_payouts" does not exist
    And the table "votes" does not exist
    And the table "candidates" does not exist
    And the table "elections" does not exist
    And the table "nds_hearts_players" does not exist
    And the table "nds_hearts_boss_claims" does not exist

  Scenario: the legacy columns are removed from an existing database
    Given an old database with legacy shop and chest columns
    When the server starts and applies the schema again
    Then the legacy columns do not exist
    And the retired sales constraints do not exist
    And the table "nds_hearts_players" does not exist
    And the table "nds_hearts_boss_claims" does not exist

  Scenario: the migrated audit and sales contracts match a fresh database
    Given an old database with legacy audit defaults and missing checks
    When the server starts and applies the schema again
    Then the audit defaults are aligned
    And the audit and sales checks exist
