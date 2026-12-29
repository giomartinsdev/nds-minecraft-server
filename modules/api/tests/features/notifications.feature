Feature: Live notifications

  The inbox keeps the history; the notification is the NOTICE that arrives
  without opening `/nds`. The plugin asks the API every 3 seconds what happened
  for each online player since the last notice. The answer is DERIVED from the
  same inbox tables (sale, purchase, Pix, mission, daily, welcome,
  finished poll), plus the notices the admin sends from the central and the guild
  invitations.

  The player no longer configures what they receive: the "Notificações" screen
  opens already showing the recent notifications (sales, purchases, Pix, missions,
  dailies, welcomes, finished polls, orders, notices and guilds), most recent
  first, read-only. Notices reach the game through the Action Bar.

  `desde` travels in the plugin's request, not in a cursor table: the API is a
  pure read, and the "up to here I have already notified" mark lives in the memory
  of whoever notifies. Restarting the plugin does not lose the inbox; at most it repeats a notice.

  Background:
    Given a test server with the seed applied

  Scenario: the home leads to the notifications screen
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Notificações"
    When the player "Alex" clicks the item "Notificações"
    Then the open menu is "notifications"
    And the open menu has the item "Notificações"

  Scenario: the screen opens directly with the recent notifications
    Given the inbox of "Alex" was read "10" minutes ago
    And "Bia" made a Pix of 30 NDSC to "Alex"
    And the sale from "Alex" to "Bia" happened "0" days ago
    When the player "Alex" opens the menu "notifications"
    Then the open menu has the item "Pix recebido"
    And the lore of the item "Pix recebido" mentions "Bia te enviou 30 NDSC"
    And the open menu has the item "Diamond"
    And the open menu does not have the item "Ligar tudo"
    And the open menu does not have the item "Vendas"
    And the open menu does not have two items in the same slot

  Scenario: the empty screen says everything is up to date
    When the player "Alex" opens the menu "notifications"
    Then the open menu has the item "Tudo em dia"
    And the open menu has the item "Caixa de entrada"

  Scenario: the feed delivers the recent sale, purchase and Pix
    Given the inbox of "Alex" was read "10" minutes ago
    And the sale from "Alex" to "Bia" happened "0" days ago
    And "Bia" made a Pix of 30 NDSC to "Alex"
    Then the notification feed of "Alex" has an event of type "sale"
    And the notification feed of "Alex" has an event of type "pix_in"

  Scenario: the feed respects the "desde" the plugin sends
    # Today's notice has already been given: the sale from three days ago does not come back.
    Given the sale from "Alex" to "Bia" happened "3" days ago
    And the last notice of "Alex" was "1" minute ago
    Then the notification feed of "Alex" has "0" events

  Scenario: without an old notice the feed also doesn't dump the whole inbox
    Given the sale from "Alex" to "Bia" happened "3" days ago
    Then the notification feed of "Alex" has an event of type "sale"
    When the last notice of "Alex" was "1" minute ago
    Then the notification feed of "Alex" has "0" events

  Scenario: the first poll of the day already records the baseline
    # The player doesn't need to open NDSCoin for missions to start counting:
    # the first online snapshot of the day records the baseline (day and week).
    Given the inbox of "Alex" was read "10" minutes ago
    And the feed of "Alex" carries the zeroed portrait
    And the notification feed of "Alex" has "0" events
    And the feed of "Alex" carries mission 1 completed
    Then the notification feed of "Alex" has an event for mission "1"
    And the wallet of "Alex" received the reward of mission 1

  Scenario: a completed mission pays and notifies automatically
    # The mission becomes news the INSTANT it is complete: the plugin sends the
    # mission snapshot on every poll, NDSCoin pays by itself and the inbox derives the
    # notice from the claim row. Nobody needs to click claim.
    Given the inbox of "Alex" was read "10" minutes ago
    And the missions of "Alex" start counting now
    And the feed of "Alex" carries mission 1 completed
    Then the notification feed of "Alex" has an event of type "mission"
    And the notification feed of "Alex" has an event for mission "1"
    And the wallet of "Alex" received the reward of mission 1
    When the balance of "Alex" is recorded
    And the feed of "Alex" carries mission 1 completed
    Then mission 1 of "Alex" was not paid twice
    And the balance of "Alex" stays the same

  Scenario: without the mission snapshot the feed doesn't invent a completed mission
    Given the inbox of "Alex" was read "10" minutes ago
    And the missions of "Alex" start counting now
    Then the notification feed of "Alex" has "0" events

  Scenario: a fulfilled order notifies to claim directly from the inventory
    Given the inbox of "Alex" was read "10" minutes ago
    And the player "Alex" has 1000 NDSCoins
    And the player "Alex" has an open order for 10 "DIAMOND" at 25 NDSCoins each
    When the player "Bia" fulfills the order of "Alex" through the chest with 10 "DIAMOND"
    Then the response is ok
    And the notification feed of "Alex" has an event of type "order"
    And the notification feed of "Bia" does not have an event of type "order"
    When the player "Alex" opens the menu "notifications"
    Then the open menu has the item "Pedido atendido"
    And the lore of the item "Pedido atendido" mentions "resgate"

  Scenario: the admin notice also reaches the feed without preferences
    Given the inbox of "Alex" was read "10" minutes ago
    When the admin "PedroDkk" sends the notice "Servidor reinicia às 20h" to everyone
    Then the notification feed of "Alex" has the notice "Servidor reinicia às 20h"

  Scenario: the admin sends a notice to everyone
    Given the inbox of "Alex" was read "10" minutes ago
    When the admin "PedroDkk" sends the notice "Servidor reinicia às 20h" to everyone
    Then the response is ok
    And the notification feed of "Alex" has the notice "Servidor reinicia às 20h"
    And the notification feed of "Bia" has the notice "Servidor reinicia às 20h"

  Scenario: the admin notice also enters the inbox
    Given the inbox of "Alex" was read "10" minutes ago
    When the admin "PedroDkk" sends the notice "Evento de sábado" to everyone
    And the player "Alex" opens the menu "inbox"
    Then the open menu has the item "Aviso do servidor"
    And the lore of the item "Aviso do servidor" mentions "Evento de sábado"

  Scenario: a notice can be for a single player
    Given the player "Bia" has 0 NDSCoins
    When the admin "PedroDkk" sends the notice "Você ganhou um prêmio" to "Bia"
    Then the notification feed of "Bia" has the notice "Você ganhou um prêmio"
    And the notification feed of "Alex" does not have the notice "Você ganhou um prêmio"

  Scenario: the notice for a player is chosen by head
    # Picking a person is a HEAD click, like in Pix: the admin doesn't
    # need to know the name of whoever is online.
    Given the players "Bia" are online
    When the admin "PedroDkk" opens the menu "admin_notices"
    And the admin "PedroDkk" clicks the item "Avisar jogador"
    Then the open menu starts with "notice_pick"
    And the open menu has the item "Bia"
    And the item "Bia" has the head of "Bia"
    When the admin "PedroDkk" clicks the item "Bia"
    Then the response asks for text in chat
    When the admin "PedroDkk" answers the text "Você ganhou um prêmio"
    Then the response is ok
    And the notification feed of "Bia" has the notice "Você ganhou um prêmio"

  Scenario: the notice picker shows who is online, without the admin themselves
    Given the players "PedroDkk, Bia" are online
    When the admin "PedroDkk" opens the menu "admin_notices"
    And the admin "PedroDkk" clicks the item "Avisar jogador"
    Then the open menu has the item "Bia"
    And the open menu does not have the item "PedroDkk"

  Scenario: with nobody online the notice picker warns and keeps the typed name
    When the admin "PedroDkk" opens the menu "admin_notices"
    And the admin "PedroDkk" clicks the item "Avisar jogador"
    Then the open menu starts with "notice_pick"
    And the open menu has the item "Ninguém online"
    And the open menu has the item "Digitar nome"
    When the admin "PedroDkk" clicks the item "Digitar nome"
    Then the response asks for text in chat

  Scenario: notifying a player who doesn't exist fails with a sentence
    When the admin "PedroDkk" sends the notice "Oi" to "Fantasma"
    Then the response is not ok
    And the message mentions "não encontrei"

  Scenario: the notices screen belongs to the admin
    When the player "Alex" opens the menu "admin_notices"
    Then the response is 403
    When the admin "PedroDkk" opens the menu "ndsa"
    Then the open menu has the item "Avisos"
    When the admin "PedroDkk" clicks the item "Avisos"
    Then the open menu is "admin_notices"
    And the open menu has the item "Avisar todos"
    And the open menu has the item "Avisar jogador"

  Scenario: the guild invitation arrives as a notification
    Given the guild "Lobos" with the tag "LOB" owned by "Caio"
    And a guild invite from "Lobos" to "Alex"
    Then the notification feed of "Alex" has an event of type "guild"
    And the guild event lore mentions "Lobos"

  Scenario: the home has a single bell — the inbox lives inside
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Notificações"
    And the open menu does not have the item "Caixa de entrada"

  Scenario: the inbox is one row on the notifications screen
    When the player "Alex" opens the menu "notifications"
    Then the open menu has the item "Caixa de entrada"
    When the player "Alex" clicks the item "Caixa de entrada"
    Then the open menu is "inbox"
    When the player "Alex" clicks the item "Voltar"
    Then the open menu is "notifications"

  Scenario: disabling the whole module silences the feed
    Given the module "notifications" is off
    And the inbox of "Alex" was read "10" minutes ago
    And the sale from "Alex" to "Bia" happened "0" days ago
    Then the notification feed of "Alex" has "0" events
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Notificações"
