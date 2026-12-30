Feature: The complete server journey end to end
  The other features prove ONE system at a time, in isolation. This one walks
  through everything in SEQUENCE, as a real player lives the server: opens the menu,
  sees the profile, votes, manages their own poll, receives the welcome bonus,
  lists an item, buys from another player, uses the virtual chest and voice — and then the
  admin enters, creates their own poll and swaps the whole server's icons.
  If any seam between the systems tears, this is the scenario that catches it.

  Background:
    Given a test server with the seed applied

  Scenario: a player's journey — profile, poll, bonus, listing, sale and chest
    # ---------------------------------------------------------- navigation
    When the player "Alex" opens the menu "nds"
    Then the response is 200
    And the open menu has an item named "Perfil"
    And the open menu does not have two items in the same slot
    When the player "Alex" opens the menu "profile"
    Then the response is 200
    And the open menu has the item "Mobs mortos"
    And the item in slot 45 is "Voltar"
    # Voltar returns exactly to where the player came from.
    When the player "Alex" clicks the item "Voltar"
    Then the open menu is "nds"

    # ------------------------------------------------------------- the poll
    # The fixture creates "mayor" with Alex as OWNER: he is the one who sees the controls.
    Given the poll "mayor" has the option "Zumbi"
    And the poll "mayor" has the option "Esqueleto"
    When the player "Alex" opens the menu "poll:mayor"
    And the player "Alex" clicks the option "Zumbi"
    Then the response is ok
    And the response plays the sound "entity.arrow.hit_player"
    And the option for "Zumbi" has 1 vote
    # Changing their mind moves the vote — and it still sounds like a vote.
    When the player "Alex" votes for "Esqueleto"
    Then the option for "Zumbi" has 0 votes
    And the option for "Esqueleto" has 1 vote

    # The owner manages it: extends the deadline and hides the count.
    When the player "Alex" clicks the item "Prazo: +1 dia"
    Then the response is ok
    And the message mentions "Prazo estendido"
    When the player "Alex" clicks the item "Contagem visível"
    Then the response is ok
    And the result of the poll "mayor" is hidden in the database

    # ----------------------------------------------- the bonus and the shop
    When the player "Alex" joins the server for the first time
    Then the bonus of "Alex" was granted
    And the wallet of "Alex" has 100 NDSCoins
    # The listed item leaves the hand and enters custody.
    Given the player "Alex" is holding 64 units of "gunpowder" in hand
    When the player "Alex" announces the held item for "5"
    Then the response is ok
    And the listing of "Alex" has 64 units

    # Bia lives the same path: welcome bonus and then buys from Alex.
    When the player "Bia" joins the server for the first time
    Then the wallet of "Bia" has 100 NDSCoins
    # 2 x 5 NDSC: 10 from the buyer, 0 tax (the 5% floor is zero).
    When the player "Bia" buys 2 units of "gunpowder" from "Alex"
    Then the response is ok
    And the response plays the sound "entity.experience_orb.pickup"
    And the wallet of "Bia" has 90 NDSCoins
    And the wallet of "Alex" has 110 NDSCoins
    And the listing of "Alex" has 62 units

    # -------------------------------------------------------------- the chest
    When the player "Alex" deposits the "4" units of "gunpowder" in the chest
    Then the response is ok
    And the chest of "Alex" has 4 units of "gunpowder"
    When the player "Alex" withdraws slot "0" from the chest
    Then the response is ok
    And the chest of "Alex" is empty

    # ---------------------------------------------------------------- voice
    # The bridge is external, but the SCREEN is ours: with an active session, the three
    # controls exist and the rest of the navigation stays intact.
    When the player "Alex" opens the voice screen with an active session
    Then the open menu has the item "Parar voice"
    And the open menu has the item "Juntar a um grupo"
    And the open menu does not have two items in the same slot

  Scenario: the Pix journey — from NDSCoin to both sides of the ledger
    # Pix is the other half of money: a shop purchase burns tax,
    # Pix moves NDSCoins from one player to another with no tax at all. The path
    # is the real player's: enters, receives the bonus, opens NDSCoin, chooses
    # who receives it and types the amount.
    When the player "Alex" joins the server for the first time
    And the player "Bia" joins the server for the first time
    Then the wallet of "Alex" has 100 NDSCoins
    And the wallet of "Bia" has 100 NDSCoins
    # The single Pix entry is in the center of NDSCoin, not on the home.
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Coins"
    Then the open menu is "ndscoin"
    And the item in slot 22 is "Enviar Pix"
    When the player "Alex" opens pix
    Then the open menu is "pix"
    And the open menu has the item "Bia"
    And the open menu does not have the item "Alex"
    When the player "Alex" chooses "Bia" in pix
    Then pix asks for the amount for "Bia"
    When the player "Alex" answers the text "40"
    Then the response is ok
    And the message mentions "Pix enviado"
    And the wallet of "Alex" in the database has 60 coins
    And the wallet of "Bia" in the database has 140 coins
    And the database recorded 1 pix
    # Both sides of the ledger tell the same story.
    When the player "Alex" opens the menu "ledger"
    Then the open menu has the item "Pix enviado"
    And the lore of the item "Pix enviado" mentions "Para: Bia"
    When the player "Bia" opens the menu "ledger"
    Then the open menu has the item "Pix recebido"
    And the lore of the item "Pix recebido" mentions "De: Alex"

  Scenario: the admin journey — central, own poll, icons end to end
    When the admin "PedroDkk" opens the menu "admin"
    Then the response is 200
    And the open menu has the item "Enquetes"
    And the open menu has the item "Ícones"
    When the player "PedroDkk" clicks the item "Enquetes"
    Then the response is ok
    And the open menu is "admin_polls"

    # -------------------------------------------------- the admin's poll
    When the admin "PedroDkk" creates the poll "&e&lMelhor bloco"
    Then the response is ok
    And the response plays the sound "block.note_block.chime"
    And the open menu has the item "Adicionar opção"
    When the player "PedroDkk" clicks the item "Adicionar opção"
    Then the response asks for text in chat
    When the player "PedroDkk" types "Bloco de esmeralda" at the prompt "poll_option"
    Then the response is ok
    And the message mentions "adicionada"
    When the player "PedroDkk" votes for "Bloco de esmeralda"
    Then the response is ok
    And the option for "Bloco de esmeralda" has 1 vote
    When the player "PedroDkk" clicks the item "Prazo: +1 dia"
    Then the response is ok

    # --------------------------------------------------- the icons, round trip
    # The admin swaps the WHOLE server's Voltar...
    When the admin "PedroDkk" holds a "GOLD_INGOT"
    And the admin "PedroDkk" clicks the icon "back"
    Then the response is ok
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 is "Voltar"
    And the item in slot 45 uses the material "GOLD_INGOT"
    # ...the native chest receives the override through the route...
    When the API responds "GET" at "/v1/icons"
    Then the response is 200
    And the route delivers the override "back" with material "GOLD_INGOT"
    # ...the trail records who applied it...
    When the admin "PedroDkk" opens the menu "admin_icons"
    And the lore of the icon "back" of the editor mentions "PedroDkk"
    # ...and "Restaurar tudo" restores the default all at once.
    When the player "PedroDkk" clicks the item "Restaurar tudo"
    Then the response is ok
    And the icon "back" of the editor uses the material "BLACK_BANNER" and does not glow
    When the player "Alex" opens the menu "polls"
    Then the item in slot 45 uses the material "BLACK_BANNER"

    # Navigation closes the journey: Fechar at 53 of an admin screen.
    When the player "PedroDkk" clicks the item "Fechar"
    Then the response closes the menu
