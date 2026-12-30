Feature: NDSHearts persistence through the API

  NDSHearts remains the owner of the rule: it decides ownership, progress and
  cooldown. The API is a DUMB mirror of those three things, for the game server
  that runs outside the cluster and cannot reach Postgres. Whoever reads the collection snapshot
  remains the menu, with the payload the plugin sends — these routes never
  become a second source of truth.

  Scenario: the recorded ownership comes back in the owners list
    When the plugin records that the heart "zombie" belongs to the player "Alex"
    And the API returns the heart owners
    Then the response is 200
    And the list contains the heart "zombie" of the player "Alex"

  Scenario: recording the same ownership twice does not duplicate
    When the plugin records that the heart "zombie" belongs to the player "Alex"
    And the plugin records again that the heart "zombie" belongs to the player "Alex"
    And the API returns the heart owners
    Then the list has 1 heart

  Scenario: removing a heart from a non-owner deletes nothing
    Given the heart "zombie" belongs to the player "Alex"
    When the plugin tries to remove the heart "zombie" from the player "Bia"
    Then the API deleted nothing
    And the list contains the heart "zombie" of the player "Alex"

  Scenario: deleting all hearts of a player removes only theirs
    Given the heart "zombie" belongs to the player "Alex"
    And the heart "blaze" belongs to the player "Bia"
    When the plugin deletes all hearts of the player "Alex"
    Then the API deleted 1 heart
    And the list contains the heart "blaze" of the player "Bia"
    And the list does not contain the heart "zombie"

  Scenario: deleting all hearts of a player resets their trade counters
    Given the heart "zombie" belongs to the player "Alex" with 5 transfers
    And the heart "blaze" belongs to the player "Bia" with 5 transfers
    When the plugin deletes all hearts of the player "Alex"
    Then the pool trade counter of the heart "zombie" is 0
    And the pool trade counter of the heart "blaze" is 5

  Scenario: returning a heart to the pool resets its trade counter
    Given the heart "zombie" belongs to the player "Alex" with 5 transfers
    When the plugin tries to remove the heart "zombie" from the player "Alex"
    Then the pool trade counter of the heart "zombie" is 0

  Scenario: the next owner of a released heart starts with zero transfers
    Given the heart "zombie" belongs to the player "Alex" with 5 transfers
    When the plugin tries to remove the heart "zombie" from the player "Alex"
    And the plugin records that the heart "zombie" belongs to the player "Bia"
    And the API returns the heart owners
    Then the list shows the heart "zombie" of the player "Bia" with 0 transfers

  Scenario: progress is an upsert per player and kind
    When the plugin records the progress 7 of the player "Alex" in the heart "zombie"
    And the plugin records the progress 9 of the player "Alex" in the heart "zombie"
    And the API returns the progress of the player "Alex"
    Then the response is 200
    And the progress of the heart "zombie" is 9

  Scenario: negative progress is refused
    When the plugin tries to record the progress -1 of the player "Alex" in the heart "zombie"
    Then the response is 400

  Scenario: cooldown comes back and is updated
    When the plugin records the cooldown 1000 of the player "Alex" for the ability "burst"
    And the plugin records the cooldown 2000 of the player "Alex" for the ability "burst"
    And the API returns the cooldown of the player "Alex" for the ability "burst"
    Then the response is 200
    And the cooldown is 2000

  Scenario: join loads all the player's cooldowns
    When the plugin records the cooldown 1000 of the player "Alex" for the ability "burst"
    And the plugin records the cooldown 2000 of the player "Alex" for the ability "echo"
    And the API returns all cooldowns of the player "Alex"
    Then the response is 200
    And the cooldown of the ability "burst" is 1000
    And the cooldown of the ability "echo" is 2000

  Scenario: invalid uuid is refused
    When the plugin records that the heart "zombie" belongs to the uuid "nao-e-uuid"
    Then the response is 400

  Scenario: without the key the route responds 401
    When the API receives an owners request without the key
    Then the response is 401
