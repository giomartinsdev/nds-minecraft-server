Feature: Server notice board

  The admin publishes entries through the /ndsa panel in two prompts (title and
  text). The board in the world shows only the most recent entry, which the plugin
  reads through the GET /v1/changelog route. There is no write route: publishing is
  always through the admin panel.

  Background:
    Given a test server with the seed applied

  Scenario: a regular player does not open the board panel
    When the player "Alex" opens the menu "admin_changelog"
    Then the response is 403

  Scenario: the center leads to the board panel
    When the player "PedroDkk" opens the menu "ndsa"
    Then the open menu has the item "Mural de avisos"
    When the player "PedroDkk" clicks the item "Mural de avisos"
    Then the open menu is "admin_changelog"
    And the open menu has the item "Publicar aviso"

  Scenario: the board starts empty
    Then the changelog route is empty

  Scenario: publishing in two prompts shows the entry in the panel and on the route
    Given the admin "PedroDkk" publishes the notice "Manutenção" with the text "Servidor reinicia às 20h"
    And the admin "PedroDkk" publishes the notice "Evento" with the text "Caça ao tesouro sábado"
    Then the open menu has the item "Evento"
    And the lore of the item "Evento" mentions "Caça ao tesouro sábado"
    And the open menu has the item "Manutenção"
    And the changelog route responds with the notice "Evento"
    And the changelog route responds with the text "Caça ao tesouro sábado"

  Scenario: canceling at the title publishes nothing
    Given the admin "PedroDkk" cancels the notice at the title
    Then the changelog route is empty

  Scenario: a disabled module hides the door and empties the board
    Given the admin "PedroDkk" publishes the notice "Evento" with the text "Sábado"
    When the module "changelog" is off
    And the player "PedroDkk" opens the menu "ndsa"
    Then the open menu does not have the item "Mural de avisos"
    When the player "PedroDkk" opens the menu "admin_changelog"
    Then the open menu has the item "Módulo desligado"
    And the changelog route is empty
    When the module "changelog" is on
    Then the changelog route responds with the notice "Evento"
