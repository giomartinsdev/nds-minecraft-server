# Professions: choose, switch (losing everything), the skill trail, and charisma.
#
# The truth lives in the NDSProfessions plugin (charisma, level, catalog, trail, SQLite).
# The API is a renderer: it receives the snapshot in the request and draws. These scenarios prove
# what a mishandled snapshot would hide:
#
#   1. choose/switch answer with the COMMAND the plugin executes — the API
#      writes nothing, so the only way the choice happens is for the command to go out;
#   2. switching LOSES everything, and so it asks for typed confirmation: the click cannot
#      be the only barrier between a menu and someone's level 30;
#   3. the level unlocks SKILLS, not an abstract bonus: the trail is the screen where
#      the player reads what each milestone gives, and it is per profession;
#   4. a missing catalog (old plugin, server without the jar) does not become a broken screen.
#
# The subprofession and the town hall shop are gone: the sub existed to give half the
# charisma to a shop that no longer sells anything, and `bonuses` were numbers that
# nobody felt in the game.

Feature: Professions in the menu

  Background:
    Given a test server with the seed applied

  # --- the entry door -------------------------------------------------------

  Scenario: /nds no longer has the professions door
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Profissões"
    When the player "Alex" opens the menu "professions"
    Then the response is 200
    And the open menu is "professions"

  Scenario: whoever has not chosen sees the invitation, not an empty trophy
    When the player "Alex" opens the menu "professions" without a profession
    Then the open menu has the key "profession.card"
    And the open menu does not have the key "profession.change"
    And the lore of the item "Alex" mentions "Sem profissão"
    And the lore of the item "Alex" mentions "Clique na sua cabeça para escolher"

  Scenario: someone without a profession chooses by clicking their own head
    When the player "Alex" opens the menu "professions" without a profession
    And the player "Alex" clicks the item "Alex" with the profession
    Then the open menu is "professions_choose"

  Scenario: someone who already has a profession sees level, bar, and the trail on the same screen
    When the player "Alex" opens the menu "professions" as minerador level 12
    Then the open menu has the key "profession.card"
    And the open menu has the item "Mineração Rápida"
    And the lore of the item "Minerador" mentions "Nível: 12"
    # The bar is what the player reads at a glance: 1.500 of 4.472 is not obvious.
    And the lore of the item "Minerador" mentions "|"
    And the lore of the item "Minerador" mentions "Habilidades: 1 de 3"
    And the lore of the item "Minerador" mentions "Veio Mine"
    And the lore of the item "Minerador" mentions "Clique na sua cabeça para trocar"

  Scenario: switching profession starts by clicking your own head
    When the player "Alex" opens the menu "professions" as minerador level 12
    And the player "Alex" clicks the item "Minerador" with the profession
    Then the open menu is "professions_change"

  # The plugin sends this key after applying the choice: the render that came
  # with the command was made BEFORE it, so the screen has to be requested
  # again — that is what shows the already saved profession.
  Scenario: the refresh key reopens the hub with the new sheet
    When the player "Alex" tries to click the key "profession.refresh" of the menu "professions"
    Then the open menu is "professions"

  # --- choose ---------------------------------------------------------------

  Scenario: the choose screen lists all fifteen, with the game icon
    When the player "Alex" opens the menu "professions_choose" without a profession
    Then the open menu has the key "profession.pick.minerador"
    And the open menu has the key "profession.pick.alquimista"
    And the open menu does not have the key "profession.pick.joalheiro"
    And the item "Lenhador" has the material "IRON_AXE"

  # Charisma is the XP within the level, and the RATE comes from the action: without it, the
  # player chooses their profession in the dark ("qual rende mais?").
  Scenario: the catalog shows how much each profession yields per action
    When the player "Alex" opens the menu "professions_choose" without a profession
    Then the lore of the item "Minerador" mentions "2 XP por pedra ou deepslate"
    And the lore of the item "Lenhador" mentions "2 XP por tronco"
    And the lore of the item "Pescador" mentions "2 XP por peixe"

  Scenario: the hub sheet shows the rate of the player's profession
    When the player "Alex" opens the menu "professions" as minerador level 12
    Then the lore of the item "Minerador" mentions "2 XP por pedra ou deepslate"

  Scenario: choosing sends the command the plugin executes
    When the player "Alex" opens the menu "professions_choose" without a profession
    And the player "Alex" clicks the item "Agricultor" with the profession
    Then the response is ok
    And the response runs the command "prof escolher agricultor"

  # The catalog belongs to the PLUGIN: an id it did not send cannot become a command. If the
  # API invented the list, this scenario would pass — and a dead id would go to chat.
  Scenario: an id outside the catalog does not become a command
    When the player "Alex" opens the menu "professions_choose" without a profession
    Then the open menu does not have the key "profession.pick.dentista"

  # --- switch (loses everything) --------------------------------------------

  Scenario: switching warns that everything is lost and waits for a chat confirmation
    When the player "Alex" opens the menu "professions_change" as minerador level 30
    And the player "Alex" clicks the item "Caçador" with the profession
    Then the response is ok
    And the response asks for text in chat
    And the message does not mention "prof trocar"

  Scenario: the typed confirmation is what performs the switch
    When the player "Alex" opens the menu "professions_change" as minerador level 30
    And the player "Alex" clicks the item "Caçador" with the profession
    And the player "Alex" answers the text "confirmar"
    Then the response is ok
    And the response runs the command "prof trocar cacador confirmar"

  # The anvil field opens with the value the API expects: without that the player read
  # "Digite aqui", typed over it, and the text became something else (which cancels).
  Scenario: the confirmation already comes filled with the expected value
    When the player "Alex" opens the menu "professions_change" as minerador level 30
    And the player "Alex" clicks the item "Caçador" with the profession
    Then the response asks for text in chat
    And the prompt expects the text "confirmar"

  Scenario: any other word cancels and nothing is lost
    When the player "Alex" opens the menu "professions_change" as minerador level 30
    And the player "Alex" clicks the item "Caçador" with the profession
    And the player "Alex" answers the text "sim"
    Then the response runs no command
    And the message mentions "Cancelado"

  # --- the trail ------------------------------------------------------------

  # The trail answers "o que eu ganho no nível 15?". Whoever is at 12 sees the level 15 node
  # as the NEXT one (yellow, "a próxima") and the level 10 one as open.
  #
  # The three nodes live in the HUB, next to the sheet: clicking a node does not open a
  # second screen with the same information — it is reading, not a button.
  Scenario: the miner's trail lives in the hub, with no second screen
    When the player "Alex" opens the menu "professions" as minerador level 12
    Then the open menu has the item "Mineração Rápida"
    And the lore of the item "Mineração Rápida" mentions "aberta"
    And the lore of the item "Veio Mine" mentions "a próxima"
    When the player "Alex" clicks the item "Mineração Rápida" with the profession
    Then the response does not open a menu

  # The same rule on a profession's trail: the nodes are reading. Without it the
  # click redrew the screen itself — a "refresh" that changed nothing.
  Scenario: the trail nodes are reading, not buttons
    When the player "Alex" opens the menu "professions" as minerador level 12
    And the player "Alex" opens the trail "minerador"
    And the player "Alex" clicks the item "Mineração Rápida" with the profession
    Then the response does not open a menu

  # Reading ANOTHER profession's trail is allowed, and that is exactly what avoids switching
  # in the dark. But the visitor's level does not count: no node appears open.
  Scenario: another profession's trail appears entirely locked
    When the player "Alex" opens the menu "professions" as minerador level 25
    And the player "Alex" opens the trail "pescador"
    Then the lore of the item "Águas Raras" mentions "bloqueada"

  # The fifteen third-tier nodes (25) have their own art in the pack. The model is what the
  # Java client draws in place of the material; on Bedrock the same name becomes
  # `textures/items/hab_<kind>` in the icon pack. If one of the three files in the
  # pack disappears, the player sees the purple cube — so the test checks the disk.
  Scenario: the level 25 skill uses its own icon in the hub and on the trail
    When the player "Alex" opens the menu "professions" as minerador level 25
    Then the item named "Visão de Minério" uses the model "icons/hab_ore_vision"
    When the player "Alex" opens the trail "lenhador"
    Then the item named "Viveiro de Diamante" uses the model "icons/hab_diamond_nursery"
    And the model "icons/hab_ore_vision" exists in the resource pack
    And the model "icons/hab_diamond_nursery" exists in the resource pack

  Scenario: the fifteen third-tier icons exist in the resource pack
    Then the model "icons/hab_diamond_furnace" exists in the resource pack
    And the model "icons/hab_diamond_greenhouse" exists in the resource pack
    And the model "icons/hab_tide_trap" exists in the resource pack
    And the model "icons/hab_ore_vision" exists in the resource pack
    And the model "icons/hab_extraction_altar" exists in the resource pack
    And the model "icons/hab_knife" exists in the resource pack
    And the model "icons/hab_diamond_stable" exists in the resource pack
    And the model "icons/hab_mix_cauldron" exists in the resource pack
    And the model "icons/hab_plating_table" exists in the resource pack
    And the model "icons/hab_tool_bench" exists in the resource pack
    And the model "icons/hab_forge_table" exists in the resource pack
    And the model "icons/hab_watch_tower" exists in the resource pack
    And the model "icons/hab_diamond_nursery" exists in the resource pack
    And the model "icons/hab_eat_flower" exists in the resource pack
    And the model "icons/hab_hunt_altar" exists in the resource pack

  # An id the plugin does not know does not open an empty grid, which looks like a defect.
  Scenario: an unknown trail says it is unknown
    When the player "Alex" opens the trail "dentista"
    Then the open menu has the item "Trilha desconhecida"

  # --- the trail of ANY player ----------------------------------------------

  # The ranking already travels in the request with each player's level and charisma, so another
  # player's trail is the same screen — with no second query and no state.
  Scenario: another player's trail shows level, what is missing, and the skills
    When the player "Alex" opens the trail of the player "TaldoJovis"
    Then the open menu is "professions_trail:TaldoJovis"
    And the open menu has the item "Trilha de TaldoJovis"
    And the lore of the item "Trilha de TaldoJovis" mentions "Nível: 6"
    And the lore of the item "Trilha de TaldoJovis" mentions "Faltam"
    And the lore of the item "Trilha de TaldoJovis" mentions "0 de 3"
    And the lore of the item "Colheita Farta" mentions "a próxima"
    And the lore of the item "Replantio" mentions "bloqueada"

  Scenario: from another player's trail you can compare the two sheets
    When the player "Alex" opens the trail of the player "TaldoJovis"
    And the player "Alex" clicks the item "Comparar comigo" with the profession
    Then the open menu is "professions_compare:Alex:TaldoJovis"
    And the lore of the item "TaldoJovis" mentions "Profissão: Agricultor"

  Scenario: a name that is not in the ranking says it was not found
    When the player "Alex" opens the trail of the player "ZéNinguém"
    Then the open menu has the item "Jogador não encontrado"

  # --- charisma -------------------------------------------------------------

  # The axis name in the game is CHARISMA. "XP" is plugin vocabulary, not the
  # player's; a number they cannot name does not serve as progress.
  Scenario: the snapshot speaks of charisma, not XP
    When the player "Alex" opens the menu "professions" as minerador level 12
    Then the lore of the item "Minerador" mentions "Carisma"

  Scenario: the hub is only the trail; charisma lives in the Scoreboard
    When the player "Alex" opens the menu "professions" as minerador level 12
    Then the open menu does not have the item "Carisma"
    And the open menu has the key "profession.card"

  # --- compare --------------------------------------------------------------

  # The ranking travels in the request, so the comparison is two of its rows side by
  # side — not a second query.
  Scenario: comparing two players puts the two sheets side by side
    When the player "Alex" opens the comparator of "Alex" with "TaldoJovis"
    Then the open menu has the item "Alex"
    And the open menu has the item "TaldoJovis"
    And the lore of the item "TaldoJovis" mentions "Profissão: Agricultor"
    And the lore of the item "TaldoJovis" mentions "Habilidades: 0 de 3"

  Scenario: comparing with someone not in the ranking says so
    When the player "Alex" opens the comparator of "Alex" with "ZéNinguém"
    Then the open menu has the item "Jogador não encontrado"

  # The hub sheet is the head of WHOEVER OPENED IT: without name and UUID, every player
  # would see the default skin in their own snapshot.
  Scenario: the hub sheet shows the skin of whoever opened it
    When the player "Alex" opens the menu "professions" with three players
    Then the item "Minerador" has the head of "Alex"

  # --- the missing plugin ---------------------------------------------------

  # Server without the jar, or an old plugin: the request arrives without a catalog. The screen has
  # to SAY that. An empty grid looks like a defect; a sentence does not.
  Scenario: without a catalog the choose screen explains, instead of staying empty
    When the player "Alex" opens the menu "professions_choose" without a catalog
    Then the open menu has the item "Catálogo indisponível"

  # --- module disabled ------------------------------------------------------

  Scenario: the admin disables professions and the screen closes without a deploy
    When the player "PedroDkk" opens the menu "admin_modules"
    And the player "PedroDkk" clicks the item "Profissões"
    Then the response is ok
    When the player "Alex" opens the menu "professions" as minerador level 12
    Then the open menu has the item "Módulo desligado"
    And the open menu does not have the key "profession.card"

  # --- admin: give/remove XP and the global cap -----------------------------

  # The cap is the rush lock: above it nobody gains charisma until the staff
  # unlocks it. It is a server decision, so it lives behind the admin door.
  Scenario: the admin center opens the professions panel
    When the player "PedroDkk" opens the menu "ndsa"
    And the player "PedroDkk" clicks the item "Profissões"
    Then the open menu is "admin_professions"

  Scenario: the professions panel is admin-only
    When the player "Alex" opens the menu "admin_professions" without a profession
    Then the open menu has the item "Só para admins"

  Scenario: the admin sees the current cap and the three doors
    When the admin "PedroDkk" opens the professions panel with cap 20
    Then the lore of the item "Cap em vigor" mentions "Nível 20"
    And the open menu has the key "profession.admin.give"
    And the open menu has the key "profession.admin.take"
    And the open menu has the key "profession.admin.cap"

  Scenario: giving XP picks the head and then asks only the amount
    # Choosing the person is a HEAD click (like in Pix). The chat keeps only
    # the number, which is the only datum a click does not carry.
    Given the players "TaldoJovis" are online
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Dar XP" with the profession
    Then the open menu starts with "admin_professions_pick:give"
    And the open menu has the item "TaldoJovis"
    And the item "TaldoJovis" has the head of "TaldoJovis"
    When the admin "PedroDkk" clicks the item "TaldoJovis" with the profession
    Then the response asks for text in chat
    When the admin "PedroDkk" answers the text "500"
    Then the response runs the command "prof admin darxp TaldoJovis 500"

  Scenario: removing XP uses the same picker, with the verb in the slug
    Given the players "TaldoJovis" are online
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Tirar XP" with the profession
    Then the open menu starts with "admin_professions_pick:take"
    When the admin "PedroDkk" clicks the item "TaldoJovis" with the profession
    Then the response asks for text in chat
    When the admin "PedroDkk" answers the text "250"
    Then the response runs the command "prof admin tirarxp TaldoJovis 250"

  Scenario: a non-numeric amount does not become a command
    Given the players "TaldoJovis" are online
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Dar XP" with the profession
    And the admin "PedroDkk" clicks the item "TaldoJovis" with the profession
    When the admin "PedroDkk" answers the text "muito"
    Then the response runs no command
    And the message mentions "quantidade"

  Scenario: offline players continue via the "Digitar nome" button
    # The head only exists for whoever is online; an offline target goes through the
    # old "jogador quantidade" format.
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Dar XP" with the profession
    Then the open menu starts with "admin_professions_pick:give"
    And the open menu has the item "Ninguém online"
    When the admin "PedroDkk" clicks the item "Digitar nome" with the profession
    Then the response asks for text in chat
    When the admin "PedroDkk" answers the text "TaldoJovis 500"
    Then the response runs the command "prof admin darxp TaldoJovis 500"

  Scenario: the XP picker does not offer the admin themselves
    Given the players "PedroDkk, TaldoJovis" are online
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Dar XP" with the profession
    Then the open menu has the item "TaldoJovis"
    And the open menu does not have the item "PedroDkk"

  # The field already comes with the current limit: taking the item without editing keeps the
  # cap (disables nothing), and editing is the rare case.
  Scenario: the cap field already comes with the current limit
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Limite de nível" with the profession
    Then the prompt expects the text "20"

  Scenario: the cap accepts a level
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Limite de nível" with the profession
    When the admin "PedroDkk" answers the text "20"
    Then the response runs the command "prof admin cap 20"

  Scenario: the cap turns off at zero
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Limite de nível" with the profession
    When the admin "PedroDkk" answers the text "0"
    Then the response runs the command "prof admin cap 0"

  Scenario: an out-of-range cap does not become a command
    When the admin "PedroDkk" opens the professions panel with cap 20
    And the admin "PedroDkk" clicks the item "Limite de nível" with the profession
    When the admin "PedroDkk" answers the text "-3"
    Then the response runs no command
    And the message mentions "0 e 30"
