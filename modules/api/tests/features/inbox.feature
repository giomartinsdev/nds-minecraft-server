Feature: Inbox

  The news does not live in a messages table: each type is DERIVED from the
  table that already recorded it — sale (`shop.sales`), purchase (the other side of
  `shop.sales`), welcome (`coins.welcome_bonuses`), mission (`missions.daily_claims`), daily
  claim (`coins.daily_claims`), Pix (`coins.pix_transfers`) and finished poll (the clock).
  What exists is the watermark (`content.inbox_reads`): the instant of the last read. The
  home notifies with a shining bell while there is news — and "marcar como
  lidas" is a player gesture, never automatic on opening.

  The same snapshot comes out as JSON at `GET /v1/inbox`, ready for a future SSE: the
  screen and the feed read the same source, so there is no second truth to
  update when a new type appears.

  Someone who NEVER opened the inbox does not stay in the dark forever: without a
  watermark the window is the last 4 weeks. Before that the bell never lit — the only
  way to create the mark was to click "marcar como lidas" inside a screen that
  had no reason to be opened.

  Background:
    Given a test server with the seed applied

  Scenario: the empty inbox is a warning, not an error
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Tudo em dia"
    And the lore of the item "Tudo em dia" mentions "Nada novo"

  Scenario: with no news at all the home does not notify
    When the player "Alex" opens the menu "nds"
    Then the lore of the item "Notificações" does not mention "novidades"

  Scenario: someone who never opened the inbox sees sales from the last weeks
    Given the sale from "Alex" to "Bia" happened "3" days ago
    When the player "Alex" opens the menu "nds"
    Then the lore of the item "Notificações" mentions "novidades"
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "DIAMOND"
    And the lore of the item "DIAMOND" mentions "Bia comprou"

  Scenario: the initial window has a limit
    Given the sale from "Alex" to "Bia" happened "45" days ago
    When the player "Alex" opens the menu "nds"
    Then the lore of the item "Notificações" does not mention "novidades"
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Tudo em dia"

  Scenario: the sale becomes news, and "marcar como lidas" clears the notice
    # The first read creates the watermark: without it, the entire history
    # would be born "não lido".
    When the player "Alex" opens the menu "inbox"
    And the player "Alex" clicks the item "Marcar como lidas"
    Then the response is ok
    Given the player "Alex" announced 2 units of "DIAMOND" at 50 NDSCoins each
    And the player "Bia" has 1000 NDSCoins
    And the player "Bia" buys 2 units of "DIAMOND" from "Alex"
    When the player "Alex" opens the menu "nds"
    Then the lore of the item "Notificações" mentions "novidades"
    When the player "Alex" clicks the item "Notificações"
    And the player "Alex" clicks the item "Caixa de entrada"
    Then the open menu is "inbox"
    And the open menu has the item "DIAMOND"
    And the lore of the item "DIAMOND" mentions "Bia comprou 2x"
    When the player "Alex" clicks the item "Marcar como lidas"
    Then the response is ok
    And the open menu has the item "Tudo em dia"
    When the player "Alex" opens the menu "nds"
    Then the lore of the item "Notificações" does not mention "novidades"

  Scenario: the owner's poll that finished is also news
    Given the inbox of "Alex" was read "10" minutes ago
    And a poll "prazo" owned by "Alex" ended recently
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Enquete encerrada"
    And the lore of the item "Enquete encerrada" mentions "veja o resultado"
    When the player "Alex" clicks the item "Enquete encerrada"
    Then the response is ok
    And the message mentions "só leitura"

  Scenario: the inbox has no two items in the same slot
    When the player "Alex" opens the menu "inbox"
    Then the open menu does not have two items in the same slot

  # The inbox is not just "venda + enquete": it derives EVERY notification from the same
  # ledger tables. Each scenario below is one type, with the watermark in
  # the past so the event counts as news.
  Scenario: the player's purchase is also news
    Given the inbox of "Alex" was read "10" minutes ago
    And the player "Bia" announced 2 units of "EMERALD" at 50 NDSCoins each
    And the player "Alex" has 1000 NDSCoins
    And the player "Alex" buys 2 units of "EMERALD" from "Bia"
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "EMERALD"
    And the lore of the item "EMERALD" mentions "Você comprou 2x"
    And the inbox feed of "Alex" has an event of type "buy"

  Scenario: the welcome reward is news
    Given the inbox of "Alex" was read "10" minutes ago
    And the welcome bonus of "Alex" paid "100" NDSC
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Bônus de boas-vindas"
    And the lore of the item "Bônus de boas-vindas" mentions "+ 100 NDSC"

  Scenario: a completed mission is news
    Given the inbox of "Alex" was read "10" minutes ago
    And the mission "Mate 10 zumbis" of "Alex" paid "50" NDSC
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Missão cumprida"
    And the lore of the item "Missão cumprida" mentions "Mate 10 zumbis"

  Scenario: a completed weekly mission is also news
    Given the inbox of "Alex" was read "10" minutes ago
    And the weekly mission "Mate 300 zumbis" of "Alex" paid "70" NDSC
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Missão semanal cumprida"
    And the lore of the item "Missão semanal cumprida" mentions "Mate 300 zumbis"

  Scenario: the daily claim is news
    Given the inbox of "Alex" was read "10" minutes ago
    And the daily claim of "Alex" paid "20" NDSC
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Resgate diário"
    And the lore of the item "Resgate diário" mentions "+ 20 NDSC"

  Scenario: Pix has both sides in the inbox
    Given the inbox of "Alex" was read "10" minutes ago
    And the inbox of "Bia" was read "10" minutes ago
    And "Bia" made a Pix of 30 NDSC to "Alex"
    When the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Pix recebido"
    And the lore of the item "Pix recebido" mentions "Bia te enviou 30 NDSC"
    When the player "Bia" opens the menu "inbox"
    Then the open menu has the item "Pix enviado"
    And the lore of the item "Pix enviado" mentions "para Alex"

  Scenario: the JSON feed counts and lists all the news
    Given the inbox of "Alex" was read "10" minutes ago
    And the welcome bonus of "Alex" paid "100" NDSC
    And the mission "Mate 10 zumbis" of "Alex" paid "50" NDSC
    And the daily claim of "Alex" paid "20" NDSC
    And a poll "feed" owned by "Alex" ended recently
    Then the inbox feed of "Alex" has "4" news items
    And the inbox feed of "Alex" has an event of type "welcome"
    And the inbox feed of "Alex" has an event of type "mission"
    And the inbox feed of "Alex" has an event of type "daily"
    And the inbox feed of "Alex" has an event of type "poll"
