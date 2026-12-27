Feature: Mural de avisos do servidor

  O admin publica entradas pelo painel do /ndsa em dois prompts (título e
  texto). O mural no mundo mostra somente a entrada mais recente, que o plugin
  lê pela rota GET /v1/changelog. Não existe rota de escrita: publicar é
  sempre pelo painel do admin.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: jogador comum não abre o painel do mural
    When o jogador "Alex" abre o menu "admin_changelog"
    Then a resposta é 403

  Scenario: a central leva ao painel do mural
    When o jogador "PedroDkk" abre o menu "ndsa"
    Then o menu aberto tem o item "Mural de avisos"
    When o jogador "PedroDkk" clica no item "Mural de avisos"
    Then o menu aberto é "admin_changelog"
    And o menu aberto tem o item "Publicar aviso"

  Scenario: o mural começa vazio
    Then a rota do changelog está vazia

  Scenario: publicar em dois prompts mostra a entrada no painel e na rota
    Given o admin "PedroDkk" publica o aviso "Manutenção" com o texto "Servidor reinicia às 20h"
    And o admin "PedroDkk" publica o aviso "Evento" com o texto "Caça ao tesouro sábado"
    Then o menu aberto tem o item "Evento"
    And o lore do item "Evento" menciona "Caça ao tesouro sábado"
    And o menu aberto tem o item "Manutenção"
    And a rota do changelog responde o aviso "Evento"
    And a rota do changelog responde o texto "Caça ao tesouro sábado"

  Scenario: cancelar no título não publica nada
    Given o admin "PedroDkk" cancela o aviso no título
    Then a rota do changelog está vazia

  Scenario: módulo desligado esconde a porta e esvazia o mural
    Given o admin "PedroDkk" publica o aviso "Evento" com o texto "Sábado"
    When o módulo "changelog" está desligado
    And o jogador "PedroDkk" abre o menu "ndsa"
    Then o menu aberto não tem o item "Mural de avisos"
    When o jogador "PedroDkk" abre o menu "admin_changelog"
    Then o menu aberto tem o item "Módulo desligado"
    And a rota do changelog está vazia
    When o módulo "changelog" está ligado
    Then a rota do changelog responde o aviso "Evento"
