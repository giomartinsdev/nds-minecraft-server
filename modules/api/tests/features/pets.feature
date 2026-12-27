Feature: Pets no /nds sem porta para a loja

  O jogador troca, ativa, desativa e renomeia os pets que já tem pelo /nds.
  A compra de pets permanece exclusiva do aldeão no spawn: no álbum aberto
  pelo /nds o antigo botão "Loja de Pets" vira um aviso apontando para o NPC,
  e clicar nele não abre a loja.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: o /nds tem a porta de Pets que abre o álbum em modo gerenciamento
    Given o jogador "Alex" tem um pet "capivara" chamado "Capy" ativo
    When o jogador "Alex" abre o menu "nds"
    Then o item do slot 41 é "Pets"
    When o jogador "Alex" clica no item "Pets"
    Then o menu aberto é "pets:@nds"
    And o menu aberto tem o item "Capy"
    And o menu aberto tem o item "Loja no spawn"
    And o menu aberto não tem o item "Loja de Pets"
    And o menu aberto tem o item "Voltar"

  Scenario: clicar no aviso da loja dentro do álbum do /nds não abre a loja
    Given o jogador "Alex" tem um pet "capivara" chamado "Capy" ativo
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Pets"
    And o jogador "Alex" clica no item "Loja no spawn"
    Then a resposta não é ok
    And o menu aberto não é "pets_shop"
    And a mensagem menciona "spawn"

  Scenario: o pet aberto pelo /nds troca e volta para o álbum do /nds
    Given o jogador "Alex" tem um pet "capivara" chamado "Capy" ativo
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Pets"
    And o jogador "Alex" clica no item "Capy"
    Then o menu aberto é "pets_manage:@nds:pet-1"
    And o menu aberto tem o item "Desativar pet"
    When o jogador "Alex" clica no item "Desativar pet"
    Then a resposta devolve o comando "pets desequipar pet-1"
    And o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "pets:@nds"

  Scenario: a paginação do álbum aberto pelo /nds preserva a origem
    Given o jogador "Alex" tem 46 pets no retrato
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Pets"
    Then o menu aberto é "pets:@nds"
    And o menu aberto tem o item "Pet 01"
    And o menu aberto não tem o item "Loja de Pets"
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto é "pets:@nds:2"
    And o menu aberto tem o item "Pet 46"
    And o menu aberto não tem o item "Loja de Pets"
    When o jogador "Alex" clica no item "Página anterior"
    Then o menu aberto é "pets:@nds"
    And o menu aberto tem o item "Pet 01"

  Scenario: a tela do NPC mantém a loja de pets
    Given o jogador "Alex" tem um pet "capivara" chamado "Capy" ativo
    When o jogador "Alex" abre o menu "pets"
    Then o menu aberto tem o item "Loja de Pets"
    When o jogador "Alex" clica no item "Loja de Pets"
    Then o menu aberto é "pets_shop"
