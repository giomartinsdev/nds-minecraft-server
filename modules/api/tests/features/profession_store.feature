Feature: NDSProfessions persistence through the API

  NDSProfessions keeps deciding XP, levels and abilities. These routes are a
  dumb mirror of the player rows, server settings and placed ability blocks so
  the game server outside the cluster persists them through the public API.

  Scenario: a player row comes back from the players list
    When the plugin records profession player "Alex" as "minerador" at level 8 with 356 xp
    And the API returns the profession players
    Then the response is 200
    And the profession list contains player "Alex" as "minerador" at level 8 with 356 xp

  Scenario: saving the same player twice updates instead of duplicating
    When the plugin records profession player "Alex" as "minerador" at level 8 with 356 xp
    And the plugin records profession player "Alex" as "minerador" at level 9 with 12 xp
    And the API returns the profession players
    Then the response is 200
    And the profession list has 1 player
    And the profession list contains player "Alex" as "minerador" at level 9 with 12 xp

  Scenario: invalid uuid is refused
    When the plugin tries to record profession player with uuid "nao-e-uuid" as "minerador" at level 1 with 0 xp
    Then the response is 400

  Scenario: without the key the persistence route responds 401
    When the API receives a profession players request without the key
    Then the response is 401

  Scenario: settings are upserted and listed
    When the plugin records profession setting "xp.minerador.pedra" with value "9"
    And the plugin records profession setting "xp_cap_level" with value "30"
    And the plugin records profession setting "xp.minerador.pedra" with value "11"
    And the API returns the profession settings
    Then the response is 200
    And the profession setting "xp.minerador.pedra" has value "11"
    And the profession setting "xp_cap_level" has value "30"

  Scenario: resetting an xp prefix removes only xp rows
    Given the plugin records profession setting "xp.minerador.pedra" with value "9"
    And the plugin records profession setting "xp_cap_level" with value "30"
    When the plugin deletes profession settings with prefix "xp."
    Then the response is 200
    And the API deleted 1 profession setting
    And the API returns the profession settings
    And the profession setting "xp.minerador.pedra" is absent
    And the profession setting "xp_cap_level" has value "30"

  Scenario: block state upserts by coordinates and deletes
    When the plugin records profession block in world "55555555-5555-5555-5555-555555555555" at 10, 64, -20 kind "tide_trap" for player "Alex" with data "enabled=0"
    And the plugin records profession block in world "55555555-5555-5555-5555-555555555555" at 10, 64, -20 kind "tide_trap" for player "Alex" with data "enabled=1"
    And the API returns the profession blocks
    Then the response is 200
    And the profession block list has 1 block
    And the profession block in world "55555555-5555-5555-5555-555555555555" at 10, 64, -20 has data "enabled=1"
    When the plugin deletes profession block in world "55555555-5555-5555-5555-555555555555" at 10, 64, -20
    And the API returns the profession blocks
    Then the response is 200
    And the profession block list has 0 blocks

  Scenario: the legacy import copies once and never overwrites later API state
    When the plugin imports a legacy snapshot with player "Alex" as "minerador" at level 8 with 356 xp, setting "xp.minerador.pedra" with value "9", and one block
    Then the response is 200
    And the import response is imported
    And the API returns the profession players
    And the profession list contains player "Alex" as "minerador" at level 8 with 356 xp
    When the plugin updates player "Alex" as "minerador" at level 10 with 0 xp
    And the plugin imports a legacy snapshot with player "Alex" as "minerador" at level 8 with 356 xp, setting "xp.minerador.pedra" with value "9", and one block
    Then the response is 200
    And the import response is skipped
    And the API returns the profession players
    And the profession list contains player "Alex" as "minerador" at level 10 with 0 xp
    And the API returns the profession settings
    And the profession setting "xp.minerador.pedra" has value "9"
    And the API returns the profession blocks
    And the profession block list has 1 block
