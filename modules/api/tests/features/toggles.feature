Feature: Modules enabled and disabled from the panel

  No deploy to disable a module. The admin opens the central, enters
  "Módulos" and the switch takes effect on the next screen of any player: the
  module's screens show a warning in place of the rows and clicks answer with a
  sentence. Nothing is deleted — turning it back on returns everything, with the data in place.

  Background:
    Given a test server with the seed applied

  Scenario: a regular player does not open the modules panel
    When the player "Alex" opens the menu "admin_modules"
    Then the response is 403

  Scenario: the central leads to the modules panel
    When the player "PedroDkk" opens the menu "admin"
    Then the open menu has the item "Módulos"
    When the player "PedroDkk" clicks the item "Módulos"
    Then the open menu is "admin_modules"
    And the open menu has the key "toggles.item.poll"
    And the open menu has the key "toggles.item.shop"
    And the open menu has the key "toggles.item.fixed.icon"
    And the lore of the item "Enquetes" mentions "ligado"

  Scenario: disabling polls closes the screens without deploy
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Enquetes"
    Then the response is ok
    And the message mentions "desligado"
    And the lore of the item "Enquetes" mentions "desligado"
    # The module screen now shows the warning, without the list rows.
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Módulo desligado"
    And the open menu does not have the key "poll.item.mayor"
    # The click that depended on the module is refused with a sentence.
    When the player "PedroDkk" opens the menu "admin_polls"
    And the player "PedroDkk" clicks the item "Nova enquete"
    Then the response is not ok
    And the message mentions "desligado"

  Scenario: turning it back on returns the module, with the data in place
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Enquetes"
    Then the response is ok
    And the message mentions "desligado"
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Enquetes"
    Then the response is ok
    And the message mentions "ligado"
    When the player "Alex" opens the menu "polls"
    Then the open menu has the item "Melhor mob do servidor"
    And the open menu has the key "poll.item.mayor"

  Scenario: disabling the shop closes the market without losing listings
    Given the player "Bia" announced 2 units of "DIAMOND" at 50 NDSCoins each
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Loja"
    Then the response is ok
    When the player "Alex" opens the menu "shop"
    Then the open menu has the item "Módulo desligado"
    And the open menu has "0" groups
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Loja"
    Then the response is ok
    When the player "Alex" opens the menu "shop"
    Then the open menu has "1" group

  # The disabled professions module doesn't hide the home button: the entry
  # stays there and the screen answers "Módulo desligado". It is better than hiding the
  # row — whoever clicked before the shutdown sees the reason, not an empty menu.
  # The city hall store left the server with the subsidy, so there is no longer a
  # second entry to hide along with it.
  Scenario: disabled professions answer on the screen
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Profissões"
    Then the response is ok
    And the message mentions "desligado"
    When the player "Alex" opens the menu "professions"
    Then the open menu has the item "Módulo desligado"
    And the open menu does not have the key "profession.card"

  Scenario: enabling professions returns the screen
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Profissões"
    Then the response is ok
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Profissões"
    Then the response is ok
    And the message mentions "ligado"
    When the player "Alex" opens the menu "professions" without a profession
    Then the open menu has the key "profession.card"

  Scenario: infrastructure has no switch
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Ícones"
    Then the response is ok
    And the message mentions "sistema"

  # The "Corações" module was born OFF: the module appeared on every player's /nds and the
  # mechanic (single ownership, conquest) was never released. The switch exists
  # like the others' — the admin turns it on when the feature is announced.
  Scenario: the modules panel lists hearts, off by factory default
    When the player "PedroDkk" opens the menu "admin_modules"
    Then the open menu has the key "toggles.item.hearts"
    And the lore of the item "Corações" mentions "desligado"

  Scenario: disabled hearts disappear from every player's /nds
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Corações"
    And the open menu does not have the key "main.hearts"
    # The slot keeps the footer glass: a hole in the menu looks like a defect.
    And the item in slot 7 is glass

  Scenario: disabled hearts disappear from the admin panel
    When the player "PedroDkk" opens the menu "ndsa"
    Then the response is 200
    And the open menu does not have the item "Corações"
    And the open menu does not have the key "admin.hearts"

  Scenario: an orphan hearts click is refused with a sentence
    # A menu opened BEFORE the shutdown still sends the key; the kernel cannot
    # let the click turn into "Slot vazio" and vanish without explanation. The sentence is
    # the same for ANY disabled module: the one who disabled it was the admin, and that's
    # where it is turned back on.
    When the player "Alex" tries to click the key "main.hearts" of the menu "nds"
    Then the response is not ok
    And the message mentions "desligado"

  Scenario: enabling hearts returns the /nds button
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Corações"
    Then the response is ok
    And the message mentions "ligado"
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Corações"
    And the open menu has the key "main.hearts"
    # And disabling again returns to the factory state.
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Corações"
    Then the response is ok
    And the message mentions "desligado"
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the key "main.hearts"


  # The STOP of the entire NDS: a button above the modules. Players see a
  # maintenance screen on ANY entry; the admin keeps getting in because the
  # panel is the way back — locking the admin out too would be an outage that only
  # an SQL console would undo.
  Scenario: the admin stops NDS and the player sees maintenance
    When the player "PedroDkk" opens the menu "admin_modules"
    Then the open menu has the key "toggles.master"
    And the lore of the item "NDS no ar" mentions "parar"
    When the player "PedroDkk" clicks the item "NDS no ar"
    Then the response is ok
    And the message mentions "parado"
    # No player screen is served: both entries show maintenance.
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Voltamos em instantes"
    And the open menu does not have the item "Guildas"
    When the player "Alex" opens the menu "guilds"
    Then the open menu has the item "Voltamos em instantes"
    # A menu click opened BEFORE the stop does not act.
    When the player "Alex" tries to click the key "main.profile" of the menu "nds"
    Then the response is not ok
    And the message mentions "manutenção"
    # The admin enters and sees the switch saying NDS is stopped.
    When the player "PedroDkk" opens the menu "admin_modules"
    Then the response is 200
    And the open menu has the item "NDS PARADO"

  Scenario: the admin turns NDS back on and the screens return on the next opening
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "NDS no ar"
    Then the response is ok
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "NDS PARADO"
    Then the response is ok
    And the message mentions "de volta ao ar"
    When the player "Alex" opens the menu "nds"
    Then the open menu has the item "Perfil"
    And the open menu does not have the item "Voltamos em instantes"
