Feature: Hearts drawn by the API

  The catalog and ownership live in NDSHearts, which sees the mob that dies and the player who
  takes the hit. The API cannot read any of that: it DRAWS the snapshot that the
  plugin sends in the request. And every change comes back as a LINE — `hearts ...` —
  that the jar applies. A click that produces no line changed nothing in the world.

  Background:
    Given a test server with the seed applied
    And the module "hearts" is on

  Scenario: the hearts door disappears with the module disabled
    Given the module "hearts" is off
    When the player "Alex" opens the menu "nds"
    Then the open menu does not have the key "main.hearts"

  Scenario: the admin door disappears with the module disabled
    Given the module "hearts" is off
    When the admin "PedroDkk" opens the menu "ndsa"
    Then the open menu does not have the key "admin.hearts"

  Scenario: the home hearts door uses the same heart from the pack
    When the player "Alex" opens the menu "nds"
    Then the item named "Corações" uses the model "icons/coracao_central"
    And the model "icons/coracao_central" exists in the resource pack

  Scenario: the collection draws the catalog and the player's ownership
    When the player "Alex" opens the heart collection
    Then the response is 200
    And the open menu is "hearts"
    And the item in slot 4 is "Sua coleção"
    And the item named "Sua coleção" uses the model "icons/coracao_central"
    And the model "icons/coracao_central" exists in the resource pack
    And the lore of the item "Sua coleção" mentions "Corações: 2"
    And the lore of the item "Sua coleção" mentions "+4 HP"
    And the open menu has the item "Coração de Zumbi"
    And the open menu has the item "Coração de Blaze"
    And the item named "Coração de Zumbi" uses the material "ROTTEN_FLESH"
    # The pack texture is the drawing of the heart; the material remains the
    # fallback for those who play without the pack.
    And the item named "Coração de Zumbi" uses the model "icons/coracao_zumbi"
    And the model "icons/coracao_zumbi" exists in the resource pack

  Scenario: a heart without art in the pack keeps the vanilla icon
    When the player "Alex" opens the heart collection
    Then the item named "Coração de Blaze" uses the material "BLAZE_ROD"
    And the item named "Coração de Blaze" does not use a model

  Scenario: a heart that is not yours shows how to get it
    When the player "Alex" opens the heart collection
    Then the item named "Coração de Creeper" uses the material "GRAY_STAINED_GLASS_PANE"
    And the lore of the item "Coração de Creeper" mentions "Mate 3x Creeper"
    And the lore of the item "Coração de Creeper" mentions "Chance: 0,05%"
    And the lore of the item "Coração de Creeper" mentions "Passiva:"

  Scenario: the "quem tem" page shows owner, chance and ability
    When the player "Alex" opens the list "quem tem cada coração"
    Then the item in slot 4 is "Quem tem cada coração"
    And the open menu has the item "Coração de Zumbi"
    And the lore of the item "Coração de Zumbi" mentions "Dono: Alex"
    And the lore of the item "Coração de Zumbi" mentions "0,25%"
    And the lore of the item "Coração de Zumbi" mentions "Como: Mate 10x Zumbi"
    And the lore of the item "Coração de Zumbi" mentions "Passiva: Resistência I"
    # No owner: the heart is in the world waiting for someone to find it.
    And the lore of the item "Coração de Creeper" mentions "ninguém"
    And the lore of the item "Coração de Creeper" mentions "0,05%"
    And the lore of the item "Coração de Creeper" mentions "1 em 2.000"
    And the lore of the item "Coração de Creeper" mentions "Passiva: Queda lenta"

  Scenario: the header of the collection explains the trigger once
    When the player "Alex" opens the heart collection
    Then the open menu has the item "Como usar"
    And the lore of the item "Como usar" mentions "tecla F"

  Scenario: the sealed heart appears inert and the click returns "hearts ativar"
    When the player "Alex" opens the heart collection with a sealed heart
    Then the lore of the item "Sua coleção" mentions "Selados: 1"
    And the lore of the item "Sua coleção" mentions "11/12"
    And the lore of the item "Coração de Creeper" mentions "Selado"
    And the player "Alex" clicks the item "Coração de Creeper" in the heart collection
    Then the response is ok
    And the response returns the command "hearts ativar creeper"

  Scenario: an active heart cannot be "activated" again
    When the player "Alex" opens the heart collection with a sealed heart
    And the player "Alex" clicks the key "hearts.activate.zombie" with the hearts portrait
    Then the response mentions "já está ativo"

  Scenario: clicking a sealed heart without ownership produces no command
    When the player "Alex" opens the heart collection with a sealed heart
    And the player "Alex" clicks the key "hearts.activate.skeleton" with the hearts portrait
    Then the response mentions "não tem mais"

  Scenario: clicking one of your hearts opens the list of who can receive it
    When the player "Alex" opens the heart collection
    And the player "Alex" clicks the item "Coração de Zumbi" in the heart collection
    Then the response is ok
    And the open menu is "hearts_transfer:zombie"
    And the open menu has the item "Bia"
    And the open menu has the item "PedroDkk"
    And the open menu does not have the item "Alex"

  Scenario: the heart goes to whoever is chosen, via a command line
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks the item "Bia" in the heart collection
    Then the response is ok
    And the response returns the command "hearts doar zombie Bia"

  Scenario: the heart can be listed in the shop without becoming an item
    When the player "Alex" opens the donation of the heart "zombie"
    Then the open menu has the key "hearts.sell.zombie"
    And the item named "Vender na loja" uses the material "EMERALD"
    And the lore of the item "Vender na loja" mentions "POSSE"
    And the lore of the item "Vender na loja" does not mention "vale"
    And the lore of the item "Coração de Zumbi" mentions "Trocas de dono: 1/5"

  Scenario: selling opens the price question in chat
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks sell the heart "zombie" in the shop
    Then the response is ok
    And the response asks for the prompt "hearts_price:zombie"
    And the prompt mentions "preço"

  Scenario: selling a heart that is no longer yours does not ask the price
    When the player "Alex" opens the donation of the heart "skeleton"
    And the player "Alex" clicks the key "hearts.sell.skeleton" with the hearts portrait
    Then the response mentions "não tem mais"
    And the response does not ask for text in chat

  Scenario: without the plugin handshake selling does not appear
    When the player "Alex" opens the donation of the heart "zombie" without selling
    Then the open menu does not have the key "hearts.sell.zombie"

  Scenario: after five trades the heart can only be returned to the world
    When the player "Alex" opens the donation of a heart with no transfers left
    Then the open menu has the key "hearts.release.zombie"
    And the open menu does not have the key "hearts.sell.zombie"
    And the open menu does not have the key "hearts.donate.zombie.Bia"
    And the lore of the item "Coração de Zumbi" mentions "limite"

  Scenario: releasing returns the heart to the world
    When the player "Alex" opens the donation of a heart with no transfers left
    And the player "Alex" clicks the key "hearts.release.zombie" with the hearts portrait
    Then the response is ok
    And the response returns the command "hearts abrirmao zombie"

  Scenario: donating a heart that is no longer yours is refused without a command
    When the player "Alex" opens the donation of the heart "skeleton"
    Then the open menu has the item "Esse coração não está com você"
    And the open menu does not have the key "hearts.donate.skeleton.Bia"

  Scenario: an offline player does not receive the heart
    When the player "Alex" opens the donation of the heart "zombie"
    And the player "Alex" clicks the key "hearts.donate.zombie.Caio" with the hearts portrait
    Then the response mentions "online"

  Scenario: clicking a heart that is not yours produces no command
    When the player "Alex" opens the heart collection
    And the player "Alex" clicks the key "hearts.locked.creeper" with the hearts portrait
    Then the response mentions "como conseguir"

  Scenario: the collection without a catalog does not invent hearts
    When the player "Alex" opens the heart collection without a catalog
    Then the open menu has the item "Catálogo indisponível"
    And the open menu does not have the key "hearts.heart.zombie"

  Scenario: a regular player does not open the admin grid
    When the player "Alex" opens the heart grid
    Then the open menu has the item "Só para admins"
    And the open menu does not have the item "Coração de Zumbi"

  Scenario: the admin sees the target and their ownership
    When the admin "PedroDkk" opens the heart grid of "Bia"
    Then the item in slot 4 is "Bia"
    And the lore of the item "Bia" mentions "Corações: 1"
    And the item named "Coração de Esqueleto" uses the material "BONE"

  Scenario: the admin gives a heart the target does not have
    When the admin "PedroDkk" opens the heart grid of "Bia"
    And the admin "PedroDkk" clicks the item "Coração de Creeper" in the heart grid
    Then the response is ok
    And the response returns the command "hearts admin dar Bia creeper"

  Scenario: the admin takes a heart the target has
    When the admin "PedroDkk" opens the heart grid of "Bia"
    And the admin "PedroDkk" clicks the item "Coração de Esqueleto" in the heart grid
    Then the response is ok
    And the response returns the command "hearts admin tirar Bia skeleton"

  Scenario: the admin clears the target's collection at once
    When the admin "PedroDkk" opens the heart grid of "Bia"
    And the admin "PedroDkk" clicks the item "Tirar todos" in the heart grid
    Then the response is ok
    And the response returns the command "hearts admin limpar Bia"

  Scenario: a target outside the roster does not become an invented grid
    When the admin "PedroDkk" opens the heart grid of "Caio"
    Then the open menu has the item "Jogador não encontrado"
    And the open menu does not have the key "hearts.admin.toggle.creeper"

  Scenario: refresh reopens the same screen after the change
    When the player "Alex" opens the heart collection
    And the player "Alex" clicks the key "hearts.refresh" with the hearts portrait
    Then the response is ok
    And the open menu is "hearts"

  # The catalog has 30 hearts and the list strip fits 28. Without pages, the last
  # two would be invisible — and, in the admin grid, impossible to give.
  Scenario: the collection pages the catalog that does not fit in the grid
    When the player "Alex" opens the heart collection with 30 hearts
    Then the response is 200
    And the open menu is "hearts"
    And the open menu has the item "Coração 01"
    And the open menu does not have the item "Coração 30"
    And the open menu has the key "hearts.page.next"
    And the open menu does not have the key "hearts.page.prev"

  Scenario: the second page of the collection shows the rest and goes back
    When the player "Alex" opens the heart collection with 30 hearts
    And the player "Alex" clicks the key "hearts.page.next" with the hearts portrait
    Then the response is ok
    And the open menu is "hearts:2"
    And the open menu has the item "Coração 30"
    And the open menu does not have the item "Coração 01"
    And the open menu has the key "hearts.page.prev"
    And the open menu does not have the key "hearts.page.next"

  Scenario: a page past the end falls to the last one, not an empty screen
    When the player "Alex" opens the heart collection on page 9 with 30 hearts
    Then the open menu has the item "Coração 30"
    And the open menu does not have the key "hearts.page.next"
    And the player "Alex" clicks the key "hearts.page.prev" with the hearts portrait
    Then the open menu is "hearts:1"

  Scenario: the admin grid pages without losing the target
    When the admin "PedroDkk" opens the heart grid of "Bia" with 30 hearts
    Then the open menu has the item "Coração 01"
    And the open menu does not have the item "Coração 30"
    And the admin "PedroDkk" clicks the key "hearts_admin.page.next" with the hearts portrait
    Then the open menu is "hearts_admin:Bia:2"
    And the open menu has the item "Coração 30"
    And the admin "PedroDkk" clicks the item "Coração 30" in the heart grid
    And the response returns the command "hearts admin dar Bia kind30"

  Scenario: the donation pages a roster larger than the grid
    When the player "Alex" opens the donation of the heart "zombie" with 30 players
    Then the open menu has the item "Jogador01"
    And the open menu does not have the item "Jogador30"
    And the player "Alex" clicks the key "hearts_transfer.page.next" with the hearts portrait
    Then the open menu is "hearts_transfer:zombie:2"
    And the open menu has the item "Jogador30"
    And the player "Alex" clicks the item "Jogador30" in the heart collection
    And the response returns the command "hearts doar zombie Jogador30"

  Scenario: the admin player list pages
    When the admin "PedroDkk" opens the heart grid with 30 players
    Then the open menu has the item "Jogador01"
    And the open menu does not have the item "Jogador30"
    And the admin "PedroDkk" clicks the key "hearts_admin.page.next" with the hearts portrait
    Then the open menu is "hearts_admin:@2"
    And the open menu has the item "Jogador30"
    And the admin "PedroDkk" clicks the item "Jogador30" in the heart grid
    And the open menu is "hearts_admin:Jogador30"

  Scenario: the "quem tem" list pages the catalog that does not fit in the grid
    When the player "Alex" opens the list "quem tem cada coração" with 30 hearts
    Then the open menu is "hearts_catalog"
    And the open menu has the item "Coração 01"
    And the open menu does not have the item "Coração 30"
    And the open menu has the key "hearts_catalog.page.next"
    When the player "Alex" clicks the key "hearts_catalog.page.next" with the hearts portrait
    Then the response is ok
    And the open menu is "hearts_catalog:2"
    And the open menu has the item "Coração 30"
    And the open menu does not have the key "hearts_catalog.page.next"
    And the open menu has the key "hearts_catalog.page.prev"
