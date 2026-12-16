# Ordens: Loja → Ordens (pedidos de compra)
Feature: Ordens na Loja

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a porta de Ordens está na Loja
    When o jogador "Alex" abre o menu "nds_shop"
    Then o menu aberto tem o item "Ordens"
    When o jogador "Alex" clica no item "Ordens"
    Then o menu aberto é "shop_orders"

  Scenario: buscar pelo nome, escolher o item, quantidade e preço cria o pedido
    Given o catálogo de Ordens tem "Diamond Sword" e "Diamond Block"
    And o jogador "Alex" tem 1000 NDSCoins
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Novo pedido"
    Then a resposta pede a pergunta "shop_order_search"
    When o jogador "Alex" digita "sword" na pergunta "shop_order_search"
    Then o menu aberto tem o item "Diamond Sword"
    And o menu aberto não tem o item "Diamond Block"
    When o jogador "Alex" clica no item "Diamond Sword"
    Then o menu aberto tem o item "Confirmar quantidade"
    When o jogador "Alex" clica no item "1"
    And o jogador "Alex" clica no item "0"
    And o jogador "Alex" clica no item "Confirmar quantidade"
    Then o menu aberto tem o item "Confirmar preço"
    When o jogador "Alex" clica no item "2"
    And o jogador "Alex" clica no item "5"
    And o jogador "Alex" clica no item "Confirmar preço"
    Then a resposta é ok
    And o jogador "Alex" tem 750 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia
    And o menu aberto tem o item "Diamond Sword"

  Scenario: criar pedido sem saldo é recusado sem mover dinheiro
    Given o catálogo de Ordens tem "Diamond Sword" e "Diamond Block"
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Novo pedido"
    Then a resposta pede a pergunta "shop_order_search"
    When o jogador "Alex" digita "sword" na pergunta "shop_order_search"
    When o jogador "Alex" clica no item "Diamond Sword"
    And o jogador "Alex" clica no item "1"
    And o jogador "Alex" clica no item "0"
    And o jogador "Alex" clica no item "Confirmar quantidade"
    And o jogador "Alex" clica no item "5"
    And o jogador "Alex" clica no item "Confirmar preço"
    Then a resposta não é ok
    And a carteira de "Alex" tem 0 NDSCoins
    And o jogador "Alex" tem 0 pedidos abertos

  Scenario: atender o pedido paga ao fornecedor com imposto e entrega no baú de quem pediu
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o jogador "Bia" está com 10 unidades de "DIAMOND" na mão
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta manda tirar o item da mão
    And a resposta traz o id da entrega do pedido
    And a resposta exige remover 10 unidades da mão
    And a carteira de "Bia" tem 238 NDSCoins
    And a carteira de "Alex" tem 750 NDSCoins
    And o pedido de "Alex" tem 0 unidades restantes e 0 NDSCoins em custódia
    And o pedido de "Alex" está concluído
    And o baú virtual de "Alex" tem 10 unidades de "DIAMOND"

  Scenario: atender com menos unidades que o pedido entrega só o que tem e deixa o resto aberto
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o jogador "Bia" está com 4 unidades de "DIAMOND" na mão
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta exige remover 4 unidades da mão
    And a carteira de "Bia" tem 95 NDSCoins
    And o pedido de "Alex" tem 6 unidades restantes e 150 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And o baú virtual de "Alex" tem 4 unidades de "DIAMOND"

  Scenario: atender o próprio pedido é recusado
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o jogador "Alex" está com 10 unidades de "DIAMOND" na mão
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" tenta atender o próprio pedido
    Then a resposta não é ok
    And a carteira de "Alex" tem 750 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia

  Scenario: baú cheio de quem pediu recusa a entrega sem cobrar nem perder item
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o baú de "Alex" está cheio com "STONE"
    And o jogador "Bia" está com 10 unidades de "DIAMOND" na mão
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta não é ok
    And a carteira de "Bia" tem 0 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"

  Scenario: cancelar o pedido devolve o valor em custódia
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Diamond"
    Then a resposta é ok
    And a carteira de "Alex" tem 1000 NDSCoins
    And o pedido de "Alex" está cancelado

  Scenario: a entrega parcial informada pelo plugin ajusta pagamento e custódia
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o jogador "Bia" está com 10 unidades de "DIAMOND" na mão
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When a entrega do pedido é ajustada para saíram 4 unidades
    Then a resposta é ok
    And a carteira de "Bia" tem 95 NDSCoins
    And o pedido de "Alex" tem 6 unidades restantes e 150 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And o baú virtual de "Alex" tem 4 unidades de "DIAMOND"
    When a entrega do pedido é ajustada novamente para saíram 4 unidades
    Then a resposta é ok
    And a carteira de "Bia" tem 95 NDSCoins
    And o baú virtual de "Alex" tem 4 unidades de "DIAMOND"

  Scenario: remoção falha desfaz a entrega inteira e reabre o pedido
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o jogador "Bia" está com 10 unidades de "DIAMOND" na mão
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When a entrega do pedido é ajustada para saíram 0 unidades
    Then a resposta é ok
    And a carteira de "Bia" tem 0 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"

  Scenario: o trim não aceita outro fornecedor
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    And o jogador "Bia" está com 10 unidades de "DIAMOND" na mão
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When a entrega do pedido é ajustada por "Caio" para saíram 0 unidades
    Then a resposta não é ok
    And a carteira de "Bia" tem 238 NDSCoins
    And o pedido de "Alex" tem 0 unidades restantes e 0 NDSCoins em custódia
    And o baú virtual de "Alex" tem 10 unidades de "DIAMOND"
