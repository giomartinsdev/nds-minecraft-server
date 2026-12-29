Feature: The system icons are configurable at runtime
  An admin holds an item in hand, opens the editor (/ndsa › Ícones) and
  clicks the icon they want to change. The held item becomes that icon FOR EVERYONE,
  on every screen, on the next render — no restart, no deploy.
  An empty hand resets to the default. What changes is only the FACE of the item (material and
  banner patterns): name, lore, position and click stay from the seed.

  Background:
    Given a test server with the seed applied

  # ------------------------------------------------------------- access

  Scenario: a regular player does not open the editor
    When the player "Alex" opens the menu "admin_icons"
    Then the response is 403

  Scenario: a regular player does not change an icon
    When the player "Alex" tries to click the key "icon.back" of the menu "admin_icons"
    Then the response is not ok
    And the message mentions "permissão"

  Scenario: clicking on an id outside the catalog refuses
    When the player "PedroDkk" tries to click the key "icon.nao_existe" of the menu "admin_icons"
    Then the response is not ok
    And the message mentions "catálogo"

  # ------------------------------------------------------------ catalog

  Scenario: the editor lists the catalog with the usual defaults
    When the player "PedroDkk" opens the menu "admin_icons"
    Then the response is 200
    And the open menu has an item named "Voltar"
    And the open menu has an item named "Dígito 7"
    And the open menu has an item named "Adicionar opção"
    And the open menu has an item named "Loja"
    And the icon "back" uses the material "BLACK_BANNER"
    And the icon "back" has the patterns "rhombus:white,half_vertical_right:black,border:black"
    And the icon "pager.prev" uses the material "BLACK_BANNER"
    And the icon "pager.prev" has the patterns "rhombus:white,half_vertical_right:black,border:black"
    And the icon "pager.next" uses the material "BLACK_BANNER"
    And the icon "pager.next" has the patterns "rhombus:white,half_vertical_left:black,border:black"
    And the icon "digit.7" has the patterns "stripe_downleft:white,stripe_top:white,border:black"
    And the icon "main.profile" uses the material "PLAYER_HEAD"
    And the icon "poll.add" uses the material "WRITABLE_BOOK"
    And no catalog icon glows

  Scenario: the editor opens through the admin's new face
    When the player "PedroDkk" opens the menu "ndsa"
    Then the open menu has the item "Ícones"
    When the player "PedroDkk" clicks the item "Ícones"
    Then the open menu is "admin_icons"

  Scenario: the editor opens through the admin panel
    When the player "PedroDkk" opens the menu "admin"
    Then the open menu has the item "Ícones"
    When the player "PedroDkk" clicks the item "Ícones"
    Then the open menu is "admin_icons"

  # --------------------------------------------------------- apply/reset

  Scenario: the admin swaps "Voltar" for an item from hand
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is ok
    And the response plays the sound "entity.player.levelup"
    And the icon "back" of the editor uses the material "GOLD_INGOT" and glows
    # It works for EVERY player, on EVERY screen, without restart:
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses the material "GOLD_INGOT"
    And the item in slot 45 has empty patterns

  Scenario: the admin applies a banner with patterns
    When the admin "PedroDkk" holds a banner "LIME_BANNER" with the patterns "cross:black,border:lime"
    And the admin "PedroDkk" clicks the icon "close"
    Then the response is ok
    When the player "Alex" opens the menu "profile"
    Then the item in slot 53 is "Fechar"
    And the item in slot 53 uses the material "LIME_BANNER"
    And the item in slot 53 has the patterns "cross:black,border:lime"

  Scenario: the digit icon can be changed in the editor
    When the admin "PedroDkk" holds a "DIAMOND"
    And the admin "PedroDkk" clicks the icon "digit.7"
    Then the response is ok
    And the response plays the sound "entity.player.levelup"
    And the icon "digit.7" of the editor uses the material "DIAMOND" and glows
    And the lore of the icon "digit.7" of the editor mentions "PedroDkk"

  Scenario: the home button icon changes by key
    When the admin "PedroDkk" holds a "DIAMOND_SWORD"
    And the admin "PedroDkk" clicks the icon "main.profile"
    Then the response is ok
    When the player "Alex" opens the menu "nds"
    Then the item in slot 1 is "Perfil"
    And the item in slot 1 uses the material "DIAMOND_SWORD"

  Scenario: the poll control icon applies to the owner
    When the admin "PedroDkk" holds a "DIAMOND"
    And the admin "PedroDkk" clicks the icon "poll.add"
    Then the response is ok
    # Alex is the OWNER of the "mayor" poll: he is the one who sees the control row.
    When the player "Alex" opens the menu "poll:mayor"
    Then the item in slot 46 is "Adicionar opção"
    And the item in slot 46 uses the material "DIAMOND"
    And the item in slot 47 uses the material "LIME_DYE"

  Scenario: the NDSCoin icon changes by the seed key
    When the admin "PedroDkk" holds a "NETHER_STAR"
    And the admin "PedroDkk" clicks the icon "main.ndscoin"
    Then the response is ok
    When the player "Alex" opens the menu "nds"
    Then the item in slot 22 is "Coins"
    And the item in slot 22 uses the material "NETHER_STAR"
    # The admin override is their choice: the pack model cannot keep
    # drawing over the new material.
    And the item named "Coins" does not use a model

  Scenario: the profile icon changes by the seed key
    When the admin "PedroDkk" holds a "OBSIDIAN"
    And the admin "PedroDkk" clicks the icon "profile.deaths"
    Then the response is ok
    When the player "Alex" opens the menu "profile"
    Then the item in slot 19 is "Mortes"
    And the item in slot 19 uses the material "OBSIDIAN"

  Scenario: the /v1/icons route delivers the overrides to the plugin
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is ok
    When the API responds "GET" at "/v1/icons"
    Then the response is 200
    And the route delivers the override "back" with material "GOLD_INGOT"

  Scenario: the /v1/icons route comes back empty without override
    When the API responds "GET" at "/v1/icons"
    Then the response is 200
    And the route does not deliver the override "back"

  # ------------------------------------------------------------ pagination

  Scenario: the catalog paginates into two pages
    # The page is the whole band of the screen: 28 ids (seven columns, four rows).
    # Page 1 ends on the two "estender enquete" and 2 starts on the shop
    # wallet and carries voice, admin and profile. The proofs go by KEY, not by name — the
    # catalog icon "Página anterior" (pager.prev) and the navigation arrow have the
    # same name.
    When the player "PedroDkk" opens the menu "admin_icons"
    Then the open menu has the key "admin_icons.page.next"
    And the open menu does not have the key "admin_icons.page.prev"
    And the open menu has the key "icon.main.ranks"
    And the open menu has the key "icon.main.notifications"
    And the open menu has the key "icon.poll.extend.168h"
    And the open menu does not have the key "icon.main.ndscoin"
    And the open menu does not have the key "icon.voice.leave"
    And the open menu does not have the key "icon.profile.playtime"
    When the player "PedroDkk" clicks the item "Próxima página"
    Then the open menu is "admin_icons:2"
    And the open menu has the item "Tempo jogado"
    And the open menu has the item "Extrato"
    And the open menu has the item "NDSCoin"
    And the open menu does not have the item "Dígito 0"
    And the open menu has the key "admin_icons.page.prev"
    And the open menu does not have the key "admin_icons.page.next"
    And the open menu has the key "icon.admin.icons"
    And the open menu has the key "icon.voice.leave"
    And the open menu has the key "icon.main.voice"
    When the player "PedroDkk" clicks the item "Página anterior"
    Then the open menu has the key "icon.digit.0"
    And the open menu has the key "admin_icons.page.next"

  # ------------------------------------------------------- the trail (audit)

  Scenario: the lore of a changed icon shows who applied it
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is ok
    # The click redraw already comes from the trail: "por PedroDkk em <data>".
    And the lore of the icon "back" of the editor mentions "PedroDkk"
    And the lore of the icon "back" of the editor mentions "personalizado"
    # And the trail survives a new opening, not only the redraw.
    When the player "PedroDkk" opens the menu "admin_icons"
    And the lore of the icon "back" of the editor mentions "PedroDkk"

  Scenario: the trail does not mark an icon that never left the default
    When the player "PedroDkk" opens the menu "admin_icons"
    And the lore of the icon "close" of the editor mentions "padrão do servidor"
    And the lore of the icon "close" of the editor does not mention "personalizado"

  # ---------------------------------------------------------- restore all

  Scenario: Restore all returns ALL icons to default
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    And the admin "PedroDkk" holds a "EMERALD"
    And the admin "PedroDkk" clicks the icon "close"
    Then the response is ok
    When the player "PedroDkk" clicks the item "Restaurar tudo"
    Then the response is ok
    And the response plays the sound "entity.item.break"
    And the message mentions "padrão"
    And the icon "back" of the editor uses the material "BLACK_BANNER" and does not glow
    And the icon "close" of the editor uses the material "BLACK_BANNER" and does not glow
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 uses the material "BLACK_BANNER"
    And the item in slot 53 uses the material "BLACK_BANNER"

  Scenario: a regular player does not restore all
    When the player "Alex" tries to click the key "admin_icons.reset_all" of the menu "admin_icons"
    Then the response is not ok
    And the message mentions "permissão"

  # ------------------------------------------------- navigation is untouchable

  # What an override changes is the FACE of the button. The button ITSELF (name, lore,
  # position, click) comes from the seed and cannot leave the screen: not by empty
  # material, not by AIR — which would render an empty slot, with the click alive underneath.

  Scenario: a material that erases an item is refused at the door
    When the admin "PedroDkk" holds a "AIR"
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is not ok
    And the message mentions "ícone"
    When the API responds "GET" at "/v1/icons"
    Then the route does not deliver the override "back"
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses the material "BLACK_BANNER"

  Scenario: an override without a material written straight in the database does not erase the button
    # The second barrier: not even a row inserted from outside the editor can
    # make a control disappear — the kernel ignores the override that would render empty.
    Given there is an override "back" with the material "" in the database
    And there is an override "close" with the material "AIR" in the database
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses the material "BLACK_BANNER"
    And the item in slot 45 has the patterns "rhombus:white,half_vertical_right:black,border:black"
    When the player "Alex" opens the menu "profile"
    Then the item in slot 53 is "Fechar"
    And the item in slot 53 uses the material "BLACK_BANNER"
    When the API responds "GET" at "/v1/icons"
    Then the route does not deliver the override "back"
    And the route does not deliver the override "close"

  Scenario: empty hand resets to the default
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    And the admin "PedroDkk" has an empty hand
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is ok
    And the response plays the sound "entity.item.break"
    And the icon "back" of the editor uses the material "BLACK_BANNER" and does not glow
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 uses the material "BLACK_BANNER"
    And the item in slot 45 has the patterns "rhombus:white,half_vertical_right:black,border:black"
