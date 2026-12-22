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
    Then o menu aberto começa com "shop_order_pick:"
    And o menu aberto tem o item "Diamond Sword"
    And o menu aberto não tem o item "Diamond Block"
    When o jogador "Alex" clica no item "Diamond Sword"
    Then a resposta pede a pergunta "shop_order_qty:DIAMOND_SWORD"
    When o jogador "Alex" responde "10" na pergunta que começa com "shop_order_qty:"
    Then o menu aberto começa com "shop_order_price:DIAMOND_SWORD:10"
    And o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"
    When o jogador "Alex" clica no item "Por unidade"
    Then a resposta pede a pergunta "shop_order_price:DIAMOND_SWORD:10:unit"
    When o jogador "Alex" responde "25" na pergunta que começa com "shop_order_price:"
    Then a resposta é ok
    And a resposta toca o som "block.note_block.chime"
    And o jogador "Alex" tem 750 NDSCoins
    And o pedido de "Alex" tem modo "unit"
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia
    And o menu aberto tem o item "Diamond Sword"

  Scenario: criar pedido pelo lote inteiro cobra o preço do lote uma vez
    Given o catálogo de Ordens tem "Diamond Sword" e "Diamond Block"
    And o jogador "Alex" tem 1000 NDSCoins
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Novo pedido"
    Then a resposta pede a pergunta "shop_order_search"
    When o jogador "Alex" digita "sword" na pergunta "shop_order_search"
    When o jogador "Alex" clica no item "Diamond Sword"
    Then a resposta pede a pergunta "shop_order_qty:DIAMOND_SWORD"
    When o jogador "Alex" responde "10" na pergunta que começa com "shop_order_qty:"
    Then o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"
    When o jogador "Alex" clica no item "Lote inteiro (atacado)"
    Then a resposta pede a pergunta "shop_order_price:DIAMOND_SWORD:10:wholesale"
    When o jogador "Alex" responde "100" na pergunta que começa com "shop_order_price:"
    Then a resposta é ok
    And o jogador "Alex" tem 900 NDSCoins
    And o pedido de "Alex" tem modo "wholesale"
    And o pedido de "Alex" tem 10 unidades restantes e 100 NDSCoins em custódia
    And o menu aberto tem o item "Diamond Sword"

  Scenario: criar pedido sem saldo é recusado sem mover dinheiro
    Given o catálogo de Ordens tem "Diamond Sword" e "Diamond Block"
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Novo pedido"
    Then a resposta pede a pergunta "shop_order_search"
    When o jogador "Alex" digita "sword" na pergunta "shop_order_search"
    When o jogador "Alex" clica no item "Diamond Sword"
    When o jogador "Alex" responde "10" na pergunta que começa com "shop_order_qty:"
    When o jogador "Alex" clica no item "Por unidade"
    When o jogador "Alex" responde "5" na pergunta que começa com "shop_order_price:"
    Then a resposta não é ok
    And a carteira de "Alex" tem 0 NDSCoins
    And o jogador "Alex" tem 0 pedidos abertos

  Scenario: atender o pedido paga ao fornecedor com imposto e cria o resgate direto na mochila
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 10 "DIAMOND" no baú do pedido
    Then a resposta é ok
    And a resposta toca o som "block.note_block.bell"
    And a resposta não manda tirar o item da mão
    And a resposta traz o id da entrega do pedido
    And a carteira de "Bia" tem 238 NDSCoins
    And a carteira de "Alex" tem 750 NDSCoins
    And o pedido de "Alex" tem 0 unidades restantes e 0 NDSCoins em custódia
    And o pedido de "Alex" está concluído
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"
    And "Alex" tem 1 resgate pendente de 10 unidades de "DIAMOND"
    When o jogador "Alex" abre o menu "shop_orders"
    Then o menu aberto tem o item "Resgatar Diamond"
    When o jogador "Alex" clica no item "Resgatar Diamond"
    Then a resposta é ok
    And a resposta entrega 10 unidades de "DIAMOND" para a mochila
    And a resposta traz o id do resgate do pedido
    And "Alex" tem 0 resgates pendentes de "DIAMOND"
    And o menu aberto não tem o item "Resgatar Diamond"

  Scenario: cancelar o baú da entrega fecha sem mexer no pedido
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" cancela o baú do pedido
    Then a resposta é ok
    And a resposta fecha o menu
    And a carteira de "Bia" tem 0 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And "Alex" tem 0 resgates pendentes de "DIAMOND"

  Scenario: o resgate já usado é recusado de novo
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 1 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    And o jogador "Bia" confirma a entrega de 1 "DIAMOND" no baú do pedido
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Resgatar Diamond"
    Then a resposta é ok
    And a resposta traz o id do resgate do pedido
    When o jogador "Alex" tenta resgatar de novo o mesmo pedido
    Then a resposta não é ok
    And "Alex" tem 0 resgates pendentes de "DIAMOND"

  Scenario: atender com menos unidades que o pedido cria resgate só do que tem e deixa o resto aberto
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 4 "DIAMOND" no baú do pedido
    Then a resposta é ok
    And a resposta não manda tirar o item da mão
    And a carteira de "Bia" tem 95 NDSCoins
    And o pedido de "Alex" tem 6 unidades restantes e 150 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"
    And "Alex" tem 1 resgate pendente de 4 unidades de "DIAMOND"

  Scenario: pedido de atacado só é atendido com o lote inteiro no baú
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 100 NDSCoins pelo lote inteiro
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 4 "DIAMOND" no baú do pedido
    Then a resposta não é ok
    And a carteira de "Bia" tem 0 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 100 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And "Alex" tem 0 resgates pendentes de "DIAMOND"

  Scenario: atender o próprio pedido é recusado
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Alex" abre o menu "shop_orders"
    And o item do pedido de "Alex" na tela é para cancelar
    When o jogador "Alex" tenta atender o próprio pedido
    Then a resposta não é ok
    And a carteira de "Alex" tem 750 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia

  Scenario: resgate com a mochila cheia devolve o pedido para a lista sem perder o item
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    And o jogador "Bia" confirma a entrega de 10 "DIAMOND" no baú do pedido
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Resgatar Diamond"
    Then a resposta é ok
    And a resposta traz o id do resgate do pedido
    When a mochila de "Alex" está cheia e o plugin devolve o resgate
    Then a resposta é ok
    And "Alex" tem 1 resgate pendente de 10 unidades de "DIAMOND"
    When o jogador "Alex" abre o menu "shop_orders"
    Then o menu aberto tem o item "Resgatar Diamond"
    When o jogador "Alex" clica no item "Resgatar Diamond"
    Then a resposta é ok
    And a resposta entrega 10 unidades de "DIAMOND" para a mochila
    And "Alex" tem 0 resgates pendentes de "DIAMOND"

  Scenario: cancelar o pedido devolve o valor em custódia
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Alex" abre o menu "shop_orders"
    And o item do pedido de "Alex" na tela é para cancelar
    When o jogador "Alex" clica no item "Diamond"
    Then a resposta é ok
    And a carteira de "Alex" tem 1000 NDSCoins
    And o pedido de "Alex" está cancelado

  Scenario: a entrega parcial informada pelo plugin ajusta pagamento e custódia
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 10 "DIAMOND" no baú do pedido
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When a entrega do pedido é ajustada para saíram 4 unidades
    Then a resposta é ok
    And a carteira de "Bia" tem 95 NDSCoins
    And o pedido de "Alex" tem 6 unidades restantes e 150 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"
    And "Alex" tem 1 resgate pendente de 4 unidades de "DIAMOND"
    When a entrega do pedido é ajustada novamente para saíram 4 unidades
    Then a resposta é ok
    And a carteira de "Bia" tem 95 NDSCoins
    And "Alex" tem 1 resgate pendente de 4 unidades de "DIAMOND"

  Scenario: remoção falha desfaz a entrega inteira e reabre o pedido
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 10 "DIAMOND" no baú do pedido
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When a entrega do pedido é ajustada para saíram 0 unidades
    Then a resposta é ok
    And a carteira de "Bia" tem 0 NDSCoins
    And o pedido de "Alex" tem 10 unidades restantes e 250 NDSCoins em custódia
    And o pedido de "Alex" está aberto
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"
    And "Alex" tem 0 resgates pendentes de "DIAMOND"

  Scenario: o trim não aceita outro fornecedor
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 10 "DIAMOND" no baú do pedido
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When a entrega do pedido é ajustada por "Caio" para saíram 0 unidades
    Then a resposta não é ok
    And a carteira de "Bia" tem 238 NDSCoins
    And o pedido de "Alex" tem 0 unidades restantes e 0 NDSCoins em custódia
    And o baú virtual de "Alex" tem 0 unidades de "DIAMOND"
    And "Alex" tem 1 resgate pendente de 10 unidades de "DIAMOND"

  Scenario: depois do resgate o fornecedor não consegue mais encolher a entrega
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" abre o menu "shop_orders"
    And o jogador "Bia" clica no item "Diamond"
    Then a resposta é ok
    And a resposta abre o baú temporário do pedido
    When o jogador "Bia" confirma a entrega de 10 "DIAMOND" no baú do pedido
    Then a resposta é ok
    And a resposta traz o id da entrega do pedido
    When o jogador "Alex" abre o menu "shop_orders"
    And o jogador "Alex" clica no item "Resgatar Diamond"
    Then a resposta é ok
    When a entrega do pedido é ajustada para saíram 4 unidades
    Then a resposta não é ok
    And a carteira de "Bia" tem 238 NDSCoins
    And o pedido de "Alex" tem 0 unidades restantes e 0 NDSCoins em custódia
    And o pedido de "Alex" está concluído
