Feature: Preço unitário e preço de atacado

  Quem anuncia escolhe como quer cobrar: por unidade (o comprador digita quantas
  quer) ou pelo estoque inteiro (o comprador leva tudo de uma vez).

  O modo NÃO é um detalhe de tela. Ele é escolhido no teclado de preço e
  confirmado junto com o número, e fica gravado no anúncio. Um anúncio de
  atacado não abre teclado de quantidade: quem clica leva o lote inteiro pelo
  preço combinado.

  Essas duas coisas andam juntas por um motivo de dinheiro. Se o modo fosse só
  visual, um teclado de quantidade aberto antes do anúncio virar atacado
  cobraria "1 unidade" por um preço que é do lote inteiro. O cenário do teclado
  velho existe para fixar que a quantidade do cliente não manda no que é
  atacado: o anúncio manda.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------- o modo no teclado

  Scenario: o teclado de preço abre no modo unitário
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    Then o menu aberto é a tela "shop_price"
    # O modo é escrito na tela antes do número: quem digita 100 precisa saber
    # se está pedindo 100 por unidade ou 100 pelo lote.
    And o lore do slot 4 menciona "unidade"

  Scenario: definir preço sem trocar de modo grava preço unitário
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    Then a prateleira de "Alex" tem preço "5" no slot "0"
    And a prateleira de "Alex" não tem preço de atacado no slot "0"

  # O ponto do pedido: o atacado é uma OPÇÃO QUE SE CONFIRMA, não um preço
  # digitado em outro lugar. Trocar o modo e confirmar com o número é o que
  # grava; escolher o modo e sair não grava nada.
  Scenario: o modo de atacado é confirmado junto com o número
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" escolhe o modo atacado no teclado de preço
    Then o lore do slot 4 menciona "estoque inteiro"
    When o jogador "Alex" define o preço do slot "0" da prateleira em "100" no modo atacado
    Then a prateleira de "Alex" tem preço de atacado "100" no slot "0"

  Scenario: escolher o atacado e sair do teclado não grava preço
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" escolhe o modo atacado no teclado de preço
    And o jogador "Alex" clica no item "Voltar"
    Then a prateleira de "Alex" não tem preço no slot "0"
    And a prateleira de "Alex" não tem preço de atacado no slot "0"

  # --------------------------------------------------- anunciar em atacado

  Scenario: anunciar em atacado leva o estoque inteiro pelo preço combinado
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão em atacado por "100"
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 64 unidades
    And o anúncio de "Alex" é de atacado
    And o anúncio de "Alex" vale 100 NDSC

  # ----------------------------------------------------- comprar o atacado

  # O atacado TIRA a etapa da quantidade. O clique no anúncio é a compra e é a
  # confirmação: o preço do lote já está escrito no lore.
  Scenario: comprar o atacado leva tudo num clique só
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 64 unidades de "gunpowder" em atacado por 100 NDSCoins
    When o jogador "Alex" compra o atacado de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta não abre menu
    And a resposta entrega o item "gunpowder" com 64 unidades
    And a carteira de "Alex" tem 0 NDSCoins
    # 100 de venda, 5 de imposto.
    And a carteira de "Bia" tem 95 NDSCoins
    And o jogador "Bia" tem 0 anúncios

  Scenario: o anúncio de atacado avisa que leva o estoque inteiro
    Given o jogador "Bia" anunciou 64 unidades de "gunpowder" em atacado por 100 NDSCoins
    When o jogador "Alex" abre a loja de "Bia"
    Then o lore do item "gunpowder" menciona "estoque inteiro"
    And o lore do item "gunpowder" menciona "100 NDSC"

  Scenario: comprar o atacado sem saldo não leva nada
    Given o jogador "Alex" tem 10 NDSCoins
    And o jogador "Bia" anunciou 64 unidades de "gunpowder" em atacado por 100 NDSCoins
    When o jogador "Alex" compra o atacado de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a mensagem menciona "saldo"
    And a carteira de "Alex" tem 10 NDSCoins
    And o jogador "Bia" tem 1 anúncio
    And o anúncio de "Bia" tem 64 unidades
    And nenhuma venda foi registrada

  # O caso de dinheiro: um teclado de quantidade pode estar aberto de antes (o
  # anúncio era unitário e virou atacado, ou o menu ficou velho na tela). A
  # quantidade que o cliente manda NÃO manda no atacado — cobrar "1 unidade" por
  # um preço que é do lote inteiro daria o estoque todo por 1/64 do preço.
  Scenario: um teclado de quantidade velho não compra meia carga pelo preço do lote
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 64 unidades de "gunpowder" em atacado por 100 NDSCoins
    When o jogador "Alex" confirma "1" unidades no teclado do atacado de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta entrega o item "gunpowder" com 64 unidades
    And a carteira de "Alex" tem 0 NDSCoins

  # ------------------------------------------------------------- beira

  Scenario: atacado de uma unidade funciona
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" em atacado por 7 NDSCoins
    When o jogador "Alex" compra o atacado de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta entrega o item "gunpowder" com 1 unidades
    And a carteira de "Alex" tem 93 NDSCoins

  Scenario: o dono remove o atacado e o lote volta inteiro
    Given o jogador "Alex" anunciou 64 unidades de "gunpowder" em atacado por 100 NDSCoins
    When o jogador "Alex" abre a própria loja
    And o jogador "Alex" clica no item "gunpowder"
    Then a resposta é ok
    And a resposta entrega o item "gunpowder" com 64 unidades
    And o jogador "Alex" tem 0 anúncios

  # ------------------------------------------------ o unitário não mudou

  Scenario: preço unitário continua abrindo o teclado de quantidade
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" clica no anúncio de "gunpowder" de "Bia"
    Then o menu aberto é a tela "shop_buy"

  Scenario: comprar parte de um anúncio unitário não é atacado
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta entrega o item "gunpowder" com 4 unidades
    And o anúncio de "Bia" tem 6 unidades

  # ------------------------------------------------------ preço inválido

  Scenario: preço de atacado zero é recusado
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão em atacado por "0"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios

  Scenario: preço de atacado acima do teto é recusado
    Given o jogador "Alex" está com 1 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão em atacado por "1000000001"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios
