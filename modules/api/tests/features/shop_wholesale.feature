Feature: Preço unitário e preço de atacado

  Quem anuncia escolhe como quer cobrar: por unidade (o comprador digita quantas
  quer no chat/Bigorna) ou pelo estoque inteiro (o comprador leva tudo de uma
  vez). A venda começa no baú: as pilhas entram por ele, são agrupadas numa
  linha da prateleira e só viram anúncio depois do preço.

  O modo NÃO é um detalhe de tela. Ele é escolhido na tela de preço e
  confirmado junto com o valor digitado no prompt, e fica gravado no anúncio. Um
  anúncio de atacado não abre pergunta de quantidade: quem clica leva o lote
  inteiro pelo preço combinado.

  Essas duas coisas andam juntas por um motivo de dinheiro. Se o modo fosse só
  visual, um prompt de quantidade aberto antes do anúncio virar atacado cobraria
  "1 unidade" por um preço que é do lote inteiro. O cenário do prompt velho
  existe para fixar que a quantidade do cliente não manda no que é atacado: o
  anúncio manda.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------- venda em baú agrupada

  Scenario: o baú de venda agrupa pilhas iguais numa linha só
    When o jogador "Alex" deposita no baú de venda:
      | slot | material  | name      | qty |
      | 0    | gunpowder | gunpowder | 10  |
      | 1    | gunpowder | gunpowder | 6   |
      | 2    | diamond   | diamond   | 3   |
    Then a resposta é ok
    And o menu aberto é a tela "shop_shelf"
    And a mensagem menciona "Itens guardados"
    And a prateleira de "Alex" tem 2 linhas
    And a prateleira de "Alex" guarda 16 unidades de "gunpowder"
    And a prateleira de "Alex" guarda 3 unidades de "diamond"

  Scenario: o baú de venda divide o lote acima do teto do anúncio
    When o jogador "Alex" deposita no baú de venda:
      | slot | material  | name      | qty |
      | 0    | gunpowder | gunpowder | 64  |
      | 1    | gunpowder | gunpowder | 64  |
      | 2    | gunpowder | gunpowder | 64  |
      | 3    | gunpowder | gunpowder | 10  |
    Then a resposta é ok
    And a prateleira de "Alex" tem 2 linhas
    And a prateleira de "Alex" guarda 202 unidades de "gunpowder"

  Scenario: abrir o baú de venda não pergunta nada no chat
    When o jogador "Alex" abre o baú de venda
    Then a resposta é ok
    And a resposta não pede texto no chat
    And a resposta abre o baú de venda

  Scenario: cancelar o baú de venda fecha sem guardar nada
    When o jogador "Alex" abre o baú de venda
    And o jogador "Alex" cancela o baú de venda
    Then a resposta é ok
    And a resposta fecha o menu
    And a prateleira de "Alex" está vazia

  # --------------------------------------------- o modo na tela de preço

  Scenario: a tela de preço oferece os dois modos, sem teclado numérico
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" clica no slot "0" da prateleira
    Then o menu aberto é a tela "shop_price"
    And o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"
    And o menu aberto não tem o item "1"
    # O modo é escrito na tela antes do número: quem digita 100 precisa saber
    # se está pedindo 100 por unidade ou 100 pelo lote.
    And o lore do slot 4 menciona "unidade"
    And o lore do slot 4 menciona "lote inteiro"

  Scenario: responder o preço unitário grava preço unitário
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" define o preço da prateleira no slot "0" como "5" em "unitário"
    Then a resposta é ok
    And o menu aberto é a loja de "Alex"
    And a mensagem menciona "por unidade"
    And a mensagem não menciona "lote inteiro"
    And a prateleira de "Alex" tem preço "5" no slot "0"
    And a prateleira de "Alex" não tem preço de atacado no slot "0"

  # O ponto do pedido: o atacado é uma OPÇÃO QUE SE CONFIRMA, não um preço
  # digitado em outro lugar. Trocar o modo e responder o prompt com o número é o
  # que grava; escolher o modo e não responder não grava nada.
  Scenario: o modo de atacado é confirmado junto com o número no prompt
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" escolhe o modo atacado na tela de preço
    Then a resposta pede um texto no chat
    And a pergunta menciona "lote inteiro"
    When o jogador "Alex" responde "100" na pergunta que começa com "shelf_price:"
    Then a resposta é ok
    And a mensagem menciona "pelo lote inteiro"
    And a mensagem não menciona "cada"
    And a prateleira de "Alex" tem preço de atacado "100" no slot "0"

  Scenario: escolher o atacado e sair sem responder não grava preço
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" escolhe o modo atacado na tela de preço
    Then a resposta pede um texto no chat
    And a pergunta menciona "lote inteiro"
    And a prateleira de "Alex" não tem preço no slot "0"
    And a prateleira de "Alex" não tem preço de atacado no slot "0"

  # --------------------------------------------------- anunciar em atacado

  Scenario: anunciar em atacado leva o estoque inteiro pelo preço combinado
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "gunpowder"
    When o jogador "Alex" anuncia a prateleira no slot "0" em atacado por "100"
    Then a resposta é ok
    And a mensagem menciona "pelo lote inteiro"
    And a mensagem não menciona "cada"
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
    And o lore do item "gunpowder" não menciona "cada"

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

  # O caso de dinheiro: um prompt de quantidade pode estar aberto de antes (o
  # anúncio era unitário e virou atacado, ou o menu ficou velho na tela). A
  # quantidade que o cliente manda NÃO manda no atacado — cobrar "1 unidade" por
  # um preço que é do lote inteiro daria o estoque todo por 1/64 do preço.
  Scenario: um prompt de quantidade velho não compra meia carga pelo preço do lote
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 64 unidades de "gunpowder" em atacado por 100 NDSCoins
    When o jogador "Alex" confirma "1" unidades no prompt de compra do atacado de "gunpowder" de "Bia"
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

  Scenario: preço unitário abre a pergunta da quantidade no chat
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" clica no anúncio de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta pede a pergunta que começa com "shop_buy:"
    And a pergunta menciona "unidades"
    And a resposta não abre menu

  Scenario: comprar parte de um anúncio unitário não é atacado
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta entrega o item "gunpowder" com 4 unidades
    And o anúncio de "Bia" tem 6 unidades

  # ------------------------------------------------------ preço inválido

  Scenario: preço de atacado zero é recusado
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "gunpowder"
    When o jogador "Alex" tenta definir o preço da prateleira no slot "0" em "0" no modo atacado
    Then a resposta não é ok
    And a prateleira de "Alex" não tem preço no slot "0"
    And o jogador "Alex" tem 0 anúncios

  Scenario: preço de atacado acima do teto é recusado
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "gunpowder"
    When o jogador "Alex" tenta definir o preço da prateleira no slot "0" em "1000000001" no modo atacado
    Then a resposta não é ok
    And a prateleira de "Alex" não tem preço no slot "0"
    And o jogador "Alex" tem 0 anúncios
