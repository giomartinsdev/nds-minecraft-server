Feature: O plugin renderiza o que a API manda
  O plugin do Minecraft é burro de propósito: ele pede o menu, desenha os slots
  e devolve o clique. Quem decide o que aparece em cada slot é a API, lendo as
  tabelas `screens` e `screen_items`. Um menu novo é um INSERT, não um deploy
  do jar.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: o menu principal usa título e tamanho do banco
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o menu aberto é "nds"
    And o menu aberto tem o título "&6☀ &e&lNascer do Sol &8› &fMenu"
    And o menu aberto tem 54 slots

  Scenario: o item de enquetes abre a lista de enquetes
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Enquetes"
    Then a resposta é 200
    And a resposta é ok
    And o menu aberto é "polls"

  Scenario: o item de fechar fecha sem abrir outro menu
    When o jogador "Alex" abre o menu "polls"
    And o jogador "Alex" clica no item "Fechar"
    Then a resposta é ok
    And a resposta fecha o menu
    And a resposta não abre menu

  # O livro "Como funciona" explicava o modelo de voto — e ficava na HOME, onde
  # ninguém está votando. Quem abre a home vê enquetes, loja, ranking; a
  # explicação pertence à tela de enquetes, ao lado do que ela explica.
  Scenario: a home não tem o livro de votação
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem o item "Como funciona"

  Scenario: o livro de enquetes continua na aba de enquetes
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Como funciona"

  # O módulo de corações nasce DESLIGADO: a linha existe no seed, mas o kernel
  # a esconde enquanto o admin não libera a mecânica.
  Scenario: a home não tem o botão de corações com o módulo desligado
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem o item "Corações"
    And o menu aberto não tem a chave "main.hearts"

  Scenario: clique em slot de preenchimento não faz nada
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no slot 0
    Then a resposta é 200
    And a resposta não é ok
    And a mensagem menciona "vazio"

  Scenario: menu inexistente é 404
    When o jogador "Alex" abre o menu "nao_existe"
    Then a resposta é 404

  Scenario: os ids antigos da v2 não existem mais
    # /nds é a porta única; o sufixo `v2` saiu do banco e nenhum link pode
    # continuar apontando para ele.
    When o jogador "Alex" abre o menu "ndsv2"
    Then a resposta é 404
    When o jogador "Alex" abre o menu "ndsv2_shop"
    Then a resposta é 404

  Scenario: sem a chave da API nada é servido
    When eu peço o menu "nds" sem a chave da API
    Then a resposta é 401

  Scenario: chave da API errada é recusada
    When eu peço o menu "nds" com a chave da API errada
    Then a resposta é 401

  Scenario: uuid inválido é 400
    When eu peço o menu "nds" com o uuid "nao-e-uuid"
    Then a resposta é 400

  Scenario: um menu novo é só um INSERT
    Given um menu "extra" definido só no banco com o item do slot 13 abrindo "nds"
    When o jogador "Alex" abre o menu "extra"
    Then a resposta é 200
    And o menu aberto tem o título "&aExtra"
    And o item do slot 13 tem a ação "open"

  Scenario: o placeholder do jogador é resolvido no lore
    Given um menu "extra" com o item do slot 13 mostrando o nome do jogador
    When o jogador "Alex" abre o menu "extra"
    Then o lore do slot 13 menciona "Alex"

  Scenario: o clique pode vir pela chave do item, não só pelo slot
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica na chave do slot 29
    Then a resposta é ok
    And o menu aberto é "polls"
