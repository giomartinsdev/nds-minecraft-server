Feature: Guilds (clans) of Nascer do Sol

  A guild is a group of players with its own name and tag. A player can
  be in MORE THAN ONE guild, and that is not shown to others: the screen only
  lists the guilds of whoever is looking. The tag chosen in the profile is the only
  public part, and even then only when the player wants it.

  The chat is the guild group: a member's message reaches all members,
  stays in the history, and the admin can read it to moderate.

  Background:
    Given a test server with the seed applied

  Scenario: the guilds hub offers create, invites and tags
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the item "Guildas"
    When the player "Alex" opens the menu "guilds"
    Then the open menu is "guilds"
    And the open menu has the item "Criar guilda"
    And the open menu has the item "Convites"
    And the open menu has the item "Tags"
    And the open menu does not have the item "Convidar"
    And the open menu does not have the item "Configurações"
    And the open menu has the item "Voltar"
    And the open menu has the item "Fechar"

  Scenario: create a guild with name and tag
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Criar guilda"
    Then the response asks for text in chat
    When the player "Alex" types "Lobos" at the prompt "guild_name"
    Then the response asks for text in chat
    When the player "Alex" types "LOB" at the prompt "guild_tag"
    Then the response is ok
    And the open menu is "guilds"
    And the open menu has the item "Lobos"
    And the lore of the item "Lobos" mentions "[LOB]"

  Scenario: a tag in the wrong format is refused
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Criar guilda"
    And the player "Alex" types "Lobos" at the prompt "guild_name"
    And the player "Alex" types "lobos" at the prompt "guild_tag"
    Then the response is not ok
    And the message mentions "tag"

  Scenario: an already used tag is refused
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Criar guilda"
    And the player "Bia" types "Corvos" at the prompt "guild_name"
    And the player "Bia" types "LOB" at the prompt "guild_tag"
    Then the response is not ok
    And the message mentions "tag"

  Scenario: inviting and accepting puts the player in the guild
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the players "Bia" are known
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Bia"
    And the item "Bia" has the head of "Bia"
    When the player "Alex" clicks the item "Bia"
    Then the response is ok
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Convites"
    Then the response is ok
    When the player "Bia" clicks the item "Lobos"
    Then the open menu starts with "guild:"
    And the open menu has the item "Bia"
    And the item "Bia" has the head of "Bia"

  Scenario: the owner kicks a member
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Bia"
    Then the open menu starts with "guild_transfer_confirm:"
    And the open menu has the item "Expulsar"
    And the open menu has the item "Cancelar"
    When the player "Alex" clicks the item "Expulsar"
    Then the response is ok
    And the open menu starts with "guild:"
    And the open menu does not have the item "Bia"

  Scenario: canceling the kick leaves the member in the guild
    # Confirmation is a click on the HEAD; "Cancelar" goes back without touching anything.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    And "Caio" is a member of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" clicks the item "Caio"
    Then the open menu starts with "guild_kick_confirm:"
    And the open menu has the item "Cancelar"
    When the player "Bia" clicks the item "Cancelar"
    Then the response is ok
    And the open menu starts with "guild:"
    And the open menu has the item "Caio"

  Scenario: the invite picker does not offer existing guild members nor the owner himself
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And the players "Alex, Bia, Caio" are known
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Caio"
    And the open menu does not have the item "Bia"
    And the open menu does not have the item "Alex"

  Scenario: with no known players the invite picker warns
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Ninguém para convidar"

  Scenario: a regular member kicks nobody
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" clicks the item "Alex"
    Then the response is not ok

  Scenario: the owner promotes a member to co-leader and they can now invite
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And the players "Caio" are known
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Co-líder"
    Then the open menu starts with "guild_coleader_pick:"
    And the open menu has the item "Bia"
    When the player "Alex" clicks the item "Bia"
    Then the response is ok
    And the message mentions "co-líder"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    Then the open menu has the item "Convidar"
    When the player "Bia" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Caio"
    When the player "Bia" clicks the item "Caio"
    Then the response is ok
    When the player "Caio" opens the menu "guilds"
    And the player "Caio" clicks the item "Convites"
    And the player "Caio" clicks the item "Lobos"
    Then the open menu starts with "guild:"
    And the open menu has the item "Caio"

  Scenario: the co-leader invites, but does not rename, re-tag, or deactivate
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    Then the open menu has the item "Convidar"
    And the open menu does not have the item "Configurações"
    And the open menu does not have the item "Renomear"
    And the open menu does not have the item "Trocar tag"
    And the open menu does not have the item "Inativar guilda"
    And the open menu does not have the item "Co-líder"
    And the open menu has the item "Sair da guilda"

  Scenario: the co-leader kicks a regular member
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    And "Caio" is a member of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" clicks the item "Caio"
    Then the open menu starts with "guild_kick_confirm:"
    When the player "Bia" clicks the item "Expulsar"
    Then the response is ok
    And the open menu starts with "guild:"
    And the open menu does not have the item "Caio"

  Scenario: a kick started on the guild screen returns to the guild screen
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    And "Caio" is a member of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" clicks the item "Caio"
    Then the open menu starts with "guild_kick_confirm:"
    When the player "Bia" clicks the item "Cancelar"
    Then the response is ok
    And the open menu starts with "guild:"
    And the open menu has the item "Caio"

  Scenario: the co-leader does not kick another co-leader nor the owner
    # The hierarchy exists so the co-leader cannot empty the guild one click at a time.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    And "Caio" is a co-leader of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" clicks the item "Caio"
    Then the response is not ok
    When the player "Bia" clicks the item "Alex"
    Then the response is not ok

  Scenario: the owner demotes the co-leader
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Co-líder"
    Then the open menu starts with "guild_coleader_pick:"
    When the player "Alex" clicks the item "Bia"
    Then the response is ok
    And the message mentions "membro"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    Then the open menu does not have the item "Convidar"

  Scenario: a regular member does not pick a co-leader
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Caio" is a member of the guild "Lobos"
    When the player "Caio" opens the menu "guilds"
    And the player "Caio" clicks the item "Lobos"
    Then the open menu does not have the item "Co-líder"
    And the open menu does not have the item "Configurações"
    And the open menu has the item "Sair da guilda"

  Scenario: the guild screen lists members directly without members or chat buttons
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    Then the open menu starts with "guild:"
    And the open menu has the item "Bia"
    And the item "Bia" has the head of "Bia"
    And the open menu does not have the item "Membros"
    And the open menu does not have the item "Chat"

  Scenario: deactivating makes the guild disappear from lists and the scoreboard
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Alex" recorded 3 deaths on the scoreboard
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Configurações"
    Then the open menu starts with "guild_settings:"
    And the open menu has the item "Trocar nome"
    And the open menu has the item "Trocar tag"
    And the open menu has the item "Inativar guilda"
    When the player "Alex" clicks the item "Inativar guilda"
    And the player "Alex" types "INATIVAR" at the prompt "guild_deactivate"
    Then the response is ok
    And the open menu is "guilds"
    And the open menu does not have the item "Lobos"
    When the player "Alex" opens the menu "rank_guild_deaths"
    Then the open menu does not have the item "Lobos"

  Scenario: the owner renames and retags through the configuration screen
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Configurações"
    And the player "Alex" clicks the item "Trocar nome"
    And the player "Alex" types "Lobos do Sol" at the prompt "guild_rename"
    Then the response is ok
    And the open menu starts with "guild_settings:"
    And the lore of the item "Trocar nome" mentions "Lobos do Sol"
    When the player "Alex" clicks the item "Trocar tag"
    And the player "Alex" types "LDS" at the prompt "guild_retag"
    Then the response is ok
    And the open menu starts with "guild_settings:"
    And the lore of the item "Trocar tag" mentions "[LDS]"
    When the player "Alex" clicks the item "Voltar"
    Then the open menu starts with "guild:"
    And the open menu has the item "Lobos do Sol"

  Scenario: only the owner or staff manages the configuration screen
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a co-leader of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" tries to click the key "guild.settings" of the open menu
    Then the open menu starts with "guild_settings:"
    And the open menu has the item "Sem permissão"
    When the player "Bia" tries to click the key "guild.rename" of the open menu
    Then the response is not ok
    When the player "Bia" tries to click the key "guild.deactivate" of the open menu
    Then the response is not ok

  Scenario: the staff admin manages a guild through the configuration screen
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "PedroDkk" opens the menu "admin_guilds"
    And the player "PedroDkk" clicks the item "Lobos"
    And the player "PedroDkk" clicks the item "Configurações"
    Then the open menu starts with "guild_settings:"
    And the open menu has the item "Trocar nome"
    When the player "PedroDkk" clicks the item "Trocar nome"
    And the player "PedroDkk" types "Lobos do Sol" at the prompt "guild_rename"
    Then the response is ok
    And the open menu starts with "admin_guild:"
    And the open menu has the item "Lobos do Sol"
    When the player "PedroDkk" clicks the item "Configurações"
    And the player "PedroDkk" clicks the item "Voltar"
    Then the open menu starts with "admin_guild:"
    And the open menu has the item "Membros"

  Scenario: the owner transfers leadership by clicking a member head
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    Then the open menu has the item "Bia"
    And the item "Bia" has the head of "Bia"
    When the player "Alex" clicks the item "Bia"
    Then the open menu starts with "guild_transfer_confirm:"
    And the open menu has the item "Transferir liderança"
    When the player "Alex" clicks the item "Transferir liderança"
    Then the response is ok
    And the message mentions "Bia"
    And the open menu starts with "guild:"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    Then the open menu has the item "Configurações"
    And the open menu does not have the item "Sair da guilda"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    Then the open menu has the item "Sair da guilda"
    And the open menu does not have the item "Configurações"

  Scenario: canceling leadership transfer keeps the owner
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Bia"
    And the player "Alex" clicks the item "Cancelar"
    Then the response is ok
    And the open menu starts with "guild:"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    Then the open menu has the item "Configurações"

  Scenario: a member leaves the guild from the guild screen
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    And the player "Bia" clicks the item "Sair da guilda"
    Then the response is ok
    And the open menu is "guilds"
    And the open menu does not have the item "Lobos"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    Then the open menu does not have the item "Bia"

  Scenario: a staff admin who is a plain member sees the leave button and can leave
    # Admin powers belong to the admin panel; a member who happens to hold the
    # permission is still a plain member of somebody else's guild.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "PedroDkk" is a member of the guild "Lobos"
    When the player "PedroDkk" opens the menu "guilds"
    And the player "PedroDkk" clicks the item "Lobos"
    Then the open menu does not have the item "Configurações"
    And the open menu does not have the item "Co-líder"
    And the open menu does not have the item "Convidar"
    And the open menu has the item "Sair da guilda"
    When the player "PedroDkk" clicks the item "Sair da guilda"
    Then the response is ok
    And the open menu is "guilds"
    And the open menu does not have the item "Lobos"

  Scenario: the invite picker searches the persistent directory by name
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the players "Bia, Caio" are known
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Bia"
    And the open menu has the item "Caio"
    And the open menu has the item "Buscar jogador"
    When the player "Alex" clicks the item "Buscar jogador"
    Then the response asks for the prompt "guild_invite_search"
    When the player "Alex" types "Cai" at the prompt "guild_invite_search"
    Then the response is ok
    And the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Caio"
    And the open menu does not have the item "Bia"
    And the lore of the item "Buscar jogador" mentions "Cai"

  Scenario: the invite picker paginates the persistent directory
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And there are 30 known players named "Jogador"
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Jogador01"
    And the open menu does not have the item "Jogador30"
    And the open menu has the item "Próxima página"
    When the player "Alex" clicks the item "Próxima página"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Jogador29"
    And the open menu has the item "Jogador30"
    And the open menu does not have the item "Jogador01"
    And the open menu has the item "Página anterior"

  Scenario: the invite picker includes players known only from a wallet
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the wallet of "Caio" has 10 coins
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    And the player "Alex" clicks the item "Convidar"
    Then the open menu starts with "guild_invite_pick:"
    And the open menu has the item "Caio"

  Scenario: a person can be in two guilds and each one only sees its own
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" is a member of the guild "Corvos"
    When the player "Bia" opens the menu "guilds"
    Then the open menu has the item "Lobos"
    And the open menu has the item "Corvos"
    When the player "Alex" opens the menu "guilds"
    Then the open menu has the item "Lobos"
    And the open menu does not have the item "Corvos"

  Scenario: guild chat reaches all members and stays in history
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" sends "oi time" to the guild "LOB"
    Then the response is ok
    When the player "Alex" opens the menu "guilds"
    And the player "Alex" clicks the item "Lobos"
    Then the lore of the item "Lobos" mentions "oi time"
    When the player "Bia" opens the menu "guilds"
    And the player "Bia" clicks the item "Lobos"
    Then the lore of the item "Lobos" mentions "oi time"

  Scenario: the guild message reaches members' chat, and does not come back to whoever wrote it
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" sends "oi time" to the guild "LOB"
    Then the notification feed of "Bia" has the guild message "oi time" from "Alex"
    And the notification feed of "Alex" does not have an event of type "guild_chat"
    And the notification feed of "Caio" does not have an event of type "guild_chat"

  Scenario: the guild message appears on the recipient's notifications screen
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And the inbox of "Bia" was read "10" minutes ago
    When the player "Alex" sends "oi time" to the guild "LOB"
    And the player "Bia" opens the menu "notifications"
    Then the notification feed of "Bia" has the guild message "oi time" from "Alex"
    And the open menu has the item "[LOB] Alex"
    And the open menu does not have the item "Chat da guilda"

  Scenario: /nds guild sends the message by tag, without opening a menu
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" sends "oi time" to the guild "LOB"
    Then the response is ok
    And the notification feed of "Bia" has the guild message "oi time" from "Alex"
    And the notification feed of "Alex" does not have an event of type "guild_chat"

  Scenario: /nds guild goes only to the guild of the tag, even with the player in two
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" is a member of the guild "Corvos"
    When the player "Bia" sends "só lobos" to the guild "LOB"
    Then the response is ok
    And the notification feed of "Alex" has the guild message "só lobos" from "Bia"
    And the notification feed of "Caio" does not have an event of type "guild_chat"

  Scenario: /nds guild refuses non-members
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Caio" sends "oi" to the guild "LOB"
    Then the response is not ok
    And the message mentions "membro"
    And the notification feed of "Alex" does not have an event of type "guild_chat"

  Scenario: /nds guild refuses a tag that does not exist
    When the player "Alex" sends "oi" to the guild "XXX"
    Then the response is not ok
    And the message mentions "guilda"

  Scenario: /nds guild refuses an empty message
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" sends "" to the guild "LOB"
    Then the response is not ok
    And the message mentions "mensagem"

  Scenario: /nds guild refuses a message that is too long
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" sends a message of 200 letters to the guild "LOB"
    Then the response is not ok
    And the message mentions "longa"

  Scenario: the displayed tag is chosen in the profile among guilds and admin tags
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    And "Bia" received the admin tag "VIP"
    When the player "Bia" opens the menu "profile"
    And the player "Bia" clicks the item "Tags"
    Then the open menu is "tags"
    And the open menu has the item "[LOB]"
    And the open menu has the item "[VIP]"
    And the lore of the item "[LOB]" does not mention "em uso"
    When the player "Bia" clicks the item "[LOB]"
    Then the response is ok
    And the lore of the item "[LOB]" mentions "em uso"
    When the player "Bia" clicks the item "Sem tag"
    Then the response is ok
    And the lore of the item "[LOB]" does not mention "em uso"

  Scenario: the admin screen is admin-only and shows guilds, members, and chat
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "Alex" sends "segredo do time" to the guild "LOB"
    When the player "Bia" opens the menu "admin_guilds"
    Then the response is 403
    When the player "PedroDkk" opens the menu "admin_guilds"
    Then the open menu has the item "Lobos"
    When the player "PedroDkk" clicks the item "Lobos"
    Then the open menu starts with "admin_guild:"
    And the open menu has the item "Inativar guilda"
    And the lore of the item "Lobos" mentions "segredo do time"
    When the player "PedroDkk" clicks the item "Inativar guilda"
    And the player "PedroDkk" types "INATIVAR" at the prompt "guild_deactivate"
    Then the response is ok
    And the open menu has the item "Reativar guilda"

  Scenario: the admin kicks a member and returns to the admin list
    # The SAME members list serves the player and the staff; the confirmation stores
    # the ORIGIN in the slug so that "Voltar" (and the end of the kick) stops at the
    # admin panel, not the player screen.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "PedroDkk" opens the menu "admin_guilds"
    And the player "PedroDkk" clicks the item "Lobos"
    And the player "PedroDkk" clicks the item "Membros"
    And the player "PedroDkk" clicks the item "Bia"
    Then the open menu starts with "guild_kick_confirm:"
    When the player "PedroDkk" clicks the item "Expulsar"
    Then the response is ok
    And the open menu starts with "admin_guild_members:"
    And the open menu does not have the item "Bia"

  Scenario: the admin's "Voltar" from members returns to the admin panel
    # The members list is the SAME screen in both worlds; the prefix
    # `admin_guild_members:` is what makes staff's "Voltar" stop at the admin
    # panel, and not at the player screen.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And "Bia" is a member of the guild "Lobos"
    When the player "PedroDkk" opens the menu "admin_guilds"
    And the player "PedroDkk" clicks the item "Lobos"
    And the player "PedroDkk" clicks the item "Membros"
    Then the open menu starts with "admin_guild_members:"
    And the open menu has the item "Bia"
    When the player "PedroDkk" clicks the item "Voltar"
    Then the open menu starts with "admin_guild:"
    And the open menu has the item "Membros"

  Scenario: the guild scoreboard sums members and lets you see per person
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    And "Bia" is a member of the guild "Lobos"
    And "Alex" recorded 3 deaths on the scoreboard
    And "Bia" recorded 2 deaths on the scoreboard
    And "Caio" recorded 10 deaths on the scoreboard
    When the player "Alex" opens the menu "ranks"
    And the player "Alex" clicks the item "Por guilda"
    Then the open menu is "rank_guilds"
    And the open menu has the item "Mortes"
    When the player "Alex" clicks the item "Mortes"
    Then the open menu is "rank_guild_deaths"
    And the item in slot 10 is "Corvos"
    And the item in slot 11 is "Lobos"
    And the lore of the item "Lobos" mentions "5"
    When the player "Alex" clicks the item "Lobos"
    Then the open menu starts with "rank_guild_deaths:"
    And the open menu has the item "Bia"
    When the player "Alex" clicks the item "Voltar"
    Then the open menu is "rank_guild_deaths"

  Scenario: the guild scoreboard sums wallet and hearts
    # Money and hearts are not a profile snapshot: they have their own table, so
    # even someone who never opened the profile is included in the sum.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    And "Bia" is a member of the guild "Lobos"
    And the wallet of "Alex" has 100 coins
    And the wallet of "Bia" has 50 coins
    And the wallet of "Caio" has 400 coins
    And the heart "forca" belongs to the player "Alex"
    And the heart "voo" belongs to the player "Alex"
    And the module "hearts" is on
    When the player "Alex" opens the menu "ranks"
    And the player "Alex" clicks the item "Por guilda"
    Then the open menu is "rank_guilds"
    And the open menu has the item "Ranking de NDSCoins"
    And the open menu has the item "Corações"
    When the player "Alex" clicks the item "Ranking de NDSCoins"
    Then the open menu is "rank_guild_forbes"
    And the item in slot 10 is "Corvos"
    And the item in slot 11 is "Lobos"
    And the lore of the item "Lobos" mentions "150"
    And the lore of the item "Lobos" mentions "NDSC"
    When the player "Alex" clicks the item "Voltar"
    And the player "Alex" clicks the item "Corações"
    Then the open menu is "rank_guild_hearts"
    And the item in slot 10 is "Lobos"
    And the item in slot 11 is "Corvos"
    And the lore of the item "Lobos" mentions "2"

  Scenario: profession charisma also sums by guild
    # The level does NOT live in the database: it travels in the click, in the plugin's snapshot. The
    # scenario sends the ranking the way the plugin sends it, and the screen sums per member.
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    And the guild "Corvos" with the tag "COR" owned by "Caio"
    And "Bia" is a member of the guild "Lobos"
    And the professions ranking has "Alex" at level 10
    And the professions ranking has "Bia" at level 6
    And the professions ranking has "Caio" at level 3
    When the player "Alex" opens the menu "ranks"
    And the player "Alex" clicks the item "Por guilda"
    And the player "Alex" clicks the item "Carisma de profissão" with the professions ranking
    Then the open menu is "rank_guild_professions"
    And the item in slot 10 is "Lobos"
    And the item in slot 11 is "Corvos"
    And the lore of the item "Lobos" mentions "16"
    And the lore of the item "Lobos" mentions "2 de 2"
    When the player "Alex" clicks the item "Lobos" with the professions ranking
    Then the open menu starts with "rank_guild_professions:"
    And the open menu has the item "Bia"
    And the lore of the item "Bia" mentions "Nível: 6"

  Scenario: charisma by guild without the plugin snapshot asks to click again
    Given the guild "Lobos" with the tag "LOB" owned by "Alex"
    When the player "Alex" opens the menu "ranks"
    And the player "Alex" clicks the item "Por guilda"
    And the player "Alex" clicks the item "Carisma de profissão"
    Then the open menu is "rank_guild_professions"
    And the open menu has the item "Sem retrato de profissões"

  Scenario: without a guild the hub explains instead of opening an empty list
    When the player "Alex" opens the menu "guilds"
    Then the open menu has the item "Nenhuma guilda ainda"
    And the response is not ok
