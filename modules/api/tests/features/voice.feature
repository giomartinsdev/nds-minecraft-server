Feature: Voice Mobile (DVC)

  Server voice is a command nobody gets right: `/dvc start`, `/dvc stop`,
  `/dvc group join <id> <senha>`. Mobile players don't have Simple Voice
  Chat on the client, and get the command wrong even more often — they are
  precisely the ones who rely on the Discord bridge.

  This tab is a proxy: the menu shows one item per action and returns the right
  command. The real state (open session, groups, password, members) lives in the
  voice chat plugin and in DVC, not in the database: the plugin reads it through
  the Simple Voice Chat API and sends a snapshot with the request, the same way
  the profile sends Paper's statistics. The database only stores the screen

  Two consequences that the scenarios below pin down:

  1. The SESSION LIMIT does not appear on the screen. It is the number of bots in
     DVC's `config.yml`, and changes without code. Hardcoding "3" would be a lie
     the next day; the one who refuses is DVC, with its own message.
  2. The menu does not invent state: without a session, it shows "Iniciar"; with
     a session, it shows "Parar" and the groups. The one that knows whether the session is open is the plugin.

  Background:
    Given a test server with the seed applied

  # -------------------------------------------------------- the home item

  Scenario: the home has the Voice Mobile shortcut
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the open menu has the item "VoiceMobile"
    And the open menu has the key "main.voice"
    And the open menu does not have the item "Ranking de jogadores"

  Scenario: clicking Voice Mobile opens the voice screen
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "VoiceMobile"
    Then the response is ok
    And the open menu is "voice"

  Scenario: disabling the voice module hides the home entry
    Given the module "voice" is off
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "VoiceMobile"
    And the open menu does not have the key "main.voice"

  # ------------------------------------------------------- the voice screen

  Scenario: without a session, only "iniciar" exists
    When the player "Alex" opens the voice screen without an active session
    Then the response is 200
    And the open menu is "voice"
    And the open menu has the item "Iniciar voice"
    And the open menu does not have the item "Parar voice"
    And the open menu does not have the item "Juntar a um grupo"

  Scenario: with a session, the item becomes "parar" and the groups appear
    When the player "Alex" opens the voice screen with an active session
    Then the open menu has the item "Parar voice"
    And the open menu does not have the item "Iniciar voice"
    And the open menu has the item "Juntar a um grupo"

  Scenario: the bot limit is not shown on the screen
    When the player "Alex" opens the voice screen with an active session
    Then no menu item talks about a session limit

  Scenario: someone already in a group sees how to leave
    When the player "Alex" opens the voice screen with an active session in a group
    Then the open menu has the item "Sair do grupo"

  Scenario: without the voice plugin, the screen warns instead of promising
    When the player "Alex" opens the voice screen with voice unavailable
    Then the response is 200
    And the open menu has the item "Voice indisponível"
    And the open menu does not have the item "Iniciar voice"

  Scenario: without DVC, the start item stays honest
    When the player "Alex" opens the voice screen without the Discord bridge
    Then the lore of the item "Iniciar voice" mentions "não está instalada"

  # --------------------------------------------- the mod on the player's client

  # Simple Voice Chat knows TWO things about each player's client, and the
  # screen never asked either of them: `isInstalled()` says whether the mod is on
  # the client, `isConnected()` whether it has already talked to the voice server.
  # Without that snapshot, someone with the mod installed saw exactly the same
  # screen as someone without it — and the conclusion was "the menu doesn't recognize the mod".

  Scenario: the player with the mod connected is recognized
    When the player "Alex" opens the voice screen with the mod connected
    Then the response is 200
    And the open menu has the item "Mod detectado"
    And the open menu does not have the item "Iniciar voice"

  Scenario: with the mod connected there is nothing to start on the bridge
    When the player "Alex" opens the voice screen with the mod connected
    And the player "Alex" clicks the item "Mod detectado"
    Then the response is ok
    And the response runs no command

  Scenario: with the mod connected, joins the group without starting the bridge
    When the player "Alex" opens the voice screen with the mod connected
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the open menu is "voice_groups"
    And the player "Alex" clicks the item "Sala do café"
    And the player "Alex" clicks the item "Juntar-se"
    Then the response is ok
    And the response runs the command "voicechat join aaaaaaaa-0000-0000-0000-000000000001"

  Scenario: the installed but still disconnected mod asks to connect
    When the player "Alex" opens the voice screen with the mod installed but disconnected
    Then the open menu has the item "Mod detectado"
    And the lore of the item "Mod detectado" mentions "conectar"

  Scenario: the player without the mod still sees the bridge as a path
    When the player "Alex" opens the voice screen without the mod in the client
    Then the open menu has the item "Iniciar voice"
    And the open menu does not have the item "Mod detectado"

  Scenario: the voice screen has back and close, and one item per slot
    When the player "Alex" opens the voice screen with an active session
    Then the open menu has the item "Voltar"
    And the open menu has the item "Fechar"
    And the open menu does not have two items in the same slot

  # ------------------------------------------------ command proxy

  Scenario: "iniciar voice" sends DVC's start command
    When the player "Alex" opens the voice screen without an active session
    And the player "Alex" clicks the item "Iniciar voice"
    Then the response is ok
    And the response runs the command "dvc start"

  Scenario: "parar voice" sends the stop command
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Parar voice"
    Then the response is ok
    And the response runs the command "dvc stop"

  Scenario: "sair do grupo" tells it to leave
    When the player "Alex" opens the voice screen with an active session in a group
    And the player "Alex" clicks the item "Sair do grupo"
    Then the response is ok
    And the response runs the command "dvc group leave"

  # ------------------------------------------------------- the group list

  Scenario: "juntar a um grupo" lists the open groups
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the response is ok
    And the open menu is "voice_groups"
    And the open menu has the item "Sala do café"
    And the open menu has the item "Sala trancada"

  Scenario: a password-protected group says it has a password
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the lore of the item "Sala trancada" mentions "senha"

  Scenario: a group without a password says it is open
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the lore of the item "Sala do café" mentions "sem senha"

  Scenario: with no open group, the screen says so
    When the player "Alex" opens the voice screen with an active session and no groups
    And the player "Alex" clicks the item "Juntar a um grupo"
    Then the open menu is "voice_groups"
    And the open menu has the item "Nenhum grupo aberto"

  # ---------------------------------------------------- the group detail

  Scenario: clicking a group shows who is in it
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala do café"
    Then the response is ok
    And the open menu is "voice_group:aaaaaaaa-0000-0000-0000-000000000001"
    And the voice menu shows the member "Bia"

  Scenario: clicking a group member answers who they are, not "Slot vazio"
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala do café"
    And the player "Alex" clicks the item "Bia"
    Then the response is ok
    And the message mentions "Bia"
    And the message does not mention "Slot vazio"

  # /voicechat join refuses anyone without the mod on the client (isCompatible).
  # Mobile players using DVC can only join through the DVC command, with the friendly ID
  # the plugin sends in the snapshot.
  Scenario: joining a group without a password asks for nothing
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala do café"
    And the player "Alex" clicks the item "Juntar-se"
    Then the response is ok
    And the response runs the command "dvc group join 1"

  Scenario: a group without a DVC ID does not return a command that doesn't work
    When the player "Alex" opens the voice screen with an active session without a DVC ID for the group "aaaaaaaa-0000-0000-0000-000000000001"
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala do café"
    And the player "Alex" clicks the item "Juntar-se"
    Then the response is not ok
    And the message mentions "DVC"
    And the response runs no command

  Scenario: a password-protected group asks for the password before joining
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala trancada"
    And the player "Alex" clicks the item "Juntar-se"
    Then the response is ok
    And the response asks for text in chat
    And the prompt mentions "senha"
    And the response does not join the player to any group

  Scenario: with the password typed, the player joins the group
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala trancada"
    And the player "Alex" clicks the item "Juntar-se"
    And the player "Alex" answers the password "abacaxi"
    Then the response is ok
    And the response runs the command "dvc group join 2 abacaxi"

  Scenario: cancelling the password joins nothing
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala trancada"
    And the player "Alex" clicks the item "Juntar-se"
    And the player "Alex" answers the password "cancelar"
    Then the response is ok
    And the response does not join the player to any group
    And the message mentions "cancel"

  # ------------------------------------------------------------- edges

  Scenario: joining without a voice session is refused
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" clicks the item "Juntar a um grupo"
    And the player "Alex" clicks the item "Sala do café"
    And the player "Alex" tries to join the group without a voice session
    Then the response is not ok
    And the message mentions "ative"

  # ------------------------------------------------- the raw DVC commands

  Scenario: listing DVC groups sends the DVC command
    When the player "Alex" opens the voice screen without an active session
    And the player "Alex" clicks the item "Listar grupos no DVC"
    Then the response is ok
    And the response runs the command "dvc group list"

  Scenario: without the Discord bridge, the raw commands are not offered
    When the player "Alex" opens the voice screen without the Discord bridge
    Then the open menu does not have the item "Listar grupos no DVC"
    And the open menu does not have the key "voice.dvc_list"

  Scenario: group info only appears to someone in a group
    When the player "Alex" opens the voice screen with an active session
    Then the open menu does not have the item "Info do grupo"
    When the player "Alex" opens the voice screen with an active session in a group
    And the player "Alex" clicks the item "Info do grupo"
    Then the response is ok
    And the response runs the command "dvc group info"

  Scenario: the refresh key reopens the voice screen with a fresh snapshot
    When the player "Alex" opens the voice screen with an active session
    And the player "Alex" tries to click the key "voice.refresh" of the menu "voice"
    Then the response is ok
    And the open menu is "voice"
    And the open menu has the item "Parar voice"

  Scenario: a group that closed between the click and the opening gives 404
    When the player "Alex" opens the group screen "aaaaaaaa-0000-0000-0000-000000000099" without that group
    Then the response is 404

  Scenario: an old plugin that sends no voice state does not break the screen
    When the player "Alex" opens the menu "voice"
    Then the response is 200
    And the open menu is "voice"
    And the open menu has the item "Voice indisponível"
