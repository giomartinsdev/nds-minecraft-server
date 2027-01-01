Feature: Statistics for all players, sent in batch by the CronJob

  The scoreboard reads the `content.player_stats` cache, and today this cache only learns about a
  player when THEY open their own profile. Whoever never opens the profile stays out of
  the ranking forever — the scoreboard shows three names of a server with fifty.

  The `stats-sweep` (a CronJob) solves this without touching the game server: it reads
  the files Paper ALREADY writes to `world/players/stats/*.json`, on the same PVC,
  mounted read-only. There is no RCON, no plugin, no server thread
  involved — if the CronJob dies, the game doesn't feel it.

  ## Why in batch, and not one request per player

  Fifty players are fifty round trips every 15 minutes, and fifty
  transactions to write what is a single snapshot. A batch is one transaction: either the
  whole snapshot enters, or nothing enters and the next run tries again.

  ## Why only what changed

  Most files don't change between two runs (whoever didn't play stays
  the same). The job sends the whole snapshot — deciding "changed" in the job would require downloading
  the current state from the API first, which doubles the conversation to save a
  write that Postgres already handles with `WHERE ... IS DISTINCT FROM`.

  Scenario: the batch writes everyone's snapshot
    Given a test server with the seed applied
    When the CronJob sends the snapshot of "Alex" with 3600 seconds played
    And the CronJob sends the snapshot of "Bia" with 7200 seconds played
    Then the response is 200
    And the stored snapshot of "Alex" has 3600 seconds played
    And the stored snapshot of "Bia" has 7200 seconds played

  Scenario: the ranking now includes whoever never opened the profile
    Given a test server with the seed applied
    When the CronJob sends the snapshot of "Alex" with 100 seconds played
    And the CronJob sends the snapshot of "Bia" with 900 seconds played
    Then the playtime ranking starts with "Bia"

  Scenario: a new snapshot replaces the old one, doesn't add
    Given a test server with the seed applied
    When the CronJob sends the snapshot of "Alex" with 500 seconds played
    And the CronJob sends the snapshot of "Alex" with 900 seconds played
    Then the stored snapshot of "Alex" has 900 seconds played

  Scenario: a number that doesn't change doesn't become a new write
    Given a test server with the seed applied
    When the CronJob sends the snapshot of "Alex" with 500 seconds played
    Then the snapshot was updated
    When the CronJob sends the SAME snapshot of "Alex"
    Then the snapshot was not updated

  Scenario: an empty batch answers 200, not an error
    Given a test server with the seed applied
    When the CronJob sends a batch without a player
    Then the response is 200
    And the response has 0 players

  Scenario: a batch without the API key is refused
    Given a test server with the seed applied
    When the CronJob sends a batch without the key
    Then the response is 401

  Scenario: an invalid UUID takes down the whole batch
    Given a test server with the seed applied
    When the CronJob sends a batch with the UUID "nao-e-um-uuid"
    Then the response is 400
    And the message mentions "uuid"

  Scenario: a player without a name is refused
    Given a test server with the seed applied
    When the CronJob sends a batch with a player without a name
    Then the response is 400
    And the message mentions "nome"
