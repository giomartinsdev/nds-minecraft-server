Feature: Lista de enquetes
  A votação virou ENQUETE: cada enquete é uma linha da tabela `polls`, criada
  por qualquer jogador, com as opções que o dono definir. Cadastrar uma nova é
  um INSERT (ou um clique no botão "Criar enquete"), nunca um deploy do jar.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: o menu principal tem os itens combinados
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o menu aberto tem o item "Enquetes"
    # O admin saiu da home: o módulo tem porta própria (/ndsa) e o jogador
    # não vê mais coisa de admin no menu.
    And o menu aberto não tem o item "Painel do admin"
    And o menu aberto não tem o item "Minha loja"
    And o menu aberto não tem o item "Voice Mobile"
    And o menu aberto tem o item "Baú virtual"
    And o menu aberto tem o item "Profissões"
    And o menu aberto tem o item "Meu perfil"

  Scenario: o menu principal leva à lista de enquetes
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Enquetes"
    Then a resposta é ok
    And o menu aberto é "polls"

  Scenario: a lista mostra a enquete semeada
    When o jogador "Alex" abre o menu "polls"
    Then a resposta é 200
    And o menu aberto tem o item "Melhor mob do servidor"

  Scenario: clicar numa enquete abre a tela daquela enquete
    When o jogador "Alex" abre o menu "polls"
    And o jogador "Alex" clica no item "Melhor mob do servidor"
    Then a resposta é ok
    And o menu aberto é "poll:mayor"
    And o menu aberto tem o título "&e&lEnquete &8› &e&lEnquetes"

  Scenario: a lista mostra o prazo quando há data de fim
    Given a enquete "mayor" termina em 2 horas
    When o jogador "Alex" abre o menu "polls"
    Then o lore do item "Melhor mob do servidor" menciona "Encerra em"

  Scenario: sem data de fim a lista não inventa prazo
    When o jogador "Alex" abre o menu "polls"
    Then o lore do item "Melhor mob do servidor" menciona "Sem prazo"

  Scenario: a lista diz quantas opções a enquete tem
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    When o jogador "Alex" abre o menu "polls"
    Then o lore do item "Melhor mob do servidor" menciona "2"

  Scenario: uma enquete nova cadastrada no banco aparece na lista
    Given uma enquete "syndic" chamada "Melhor bloco do servidor"
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Melhor bloco do servidor"

  Scenario: Profissões abre a tela de verdade, não um aviso
    # Profissões era o último placeholder do menu. Agora o botão abre a tela
    # (ver `professions.feature`): um item que responde "em breve" é dívida,
    # não recurso.
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Profissões"
    Then a resposta é ok
    And o menu aberto é "professions"
