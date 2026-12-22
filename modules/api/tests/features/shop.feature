Feature: Loja de jogadores e NDSCoins

  A NDSCoin é o dinheiro do servidor. Quem junta, compra; quem tem item, vende.
  Tudo o que toca dinheiro ou item passa por UMA transação no Postgres, e os
  cenários abaixo fixam justamente isso: uma compra recusada não deixa saldo
  mexido, um estorno repetido não paga duas vezes e uma compra queima só o
  imposto de 5% — o resto vai do comprador ao vendedor.

  O que a API guarda e o que ela NÃO guarda:

  - saldo, anúncios, vendas e o imposto: aqui, no Postgres;
  - o item em custódia: os bytes que o plugin serializou, amarrados ao anúncio.
    O item e o dinheiro vivem na MESMA linha do tempo, na mesma transação;
  - espaço no inventário: só o plugin sabe. Por isso a entrega do item volta no
    resultado do clique (`item`) e é o plugin que coloca na mochila.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------- a entrada

  Scenario: o item do menu principal abre a loja
    # A loja está aberta no seed: o clique abre o mercado. O fechamento de
    # lançamento agora é coisa do plugin (configmap `shop-enabled`), não do
    # banco.
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Loja"
    Then o menu aberto é "nds_shop"

  Scenario: o ícone da loja vem do resource pack
    When o jogador "Alex" abre o menu "nds"
    Then o item chamado "Loja" usa o modelo "icons/lojinha"

  Scenario: os controles da loja usam as artes do pack
    When o jogador "Alex" abre o menu "shop"
    Then o item chamado "Voltar" usa o modelo "icons/voltar"
    And o item chamado "Fechar" usa o modelo "icons/fechar"
    And o modelo "icons/voltar" existe no resource pack
    And o modelo "icons/fechar" existe no resource pack

  Scenario: a tela da loja responde quando pedida direto
    When o jogador "Alex" abre o menu "shop"
    Then a resposta é 200
    And o menu aberto tem o item "Voltar"

  Scenario: a loja não mostra mais a carteira nem a diária
    When o jogador "Alex" abre o menu "shop"
    Then a resposta é 200
    # A NDSCoin mora na tela raiz `ndscoin`; a loja é só o mercado.
    And o menu aberto não tem o item "Pegar NDSCoin"
    And o menu aberto não tem o item "Resgatar NDSCoin diária"
    # O ranking de dinheiro saiu da loja: ele é uma porta do Placar.
    And o menu aberto não tem o item "Ranking de NDSCoins"

  Scenario: a loja não tem dois itens no mesmo slot
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto não tem dois itens no mesmo slot

  # ------------------------------------------------ venda pelo baú de venda

  # A venda começa no baú: o jogador abre "Vender item", deposita as pilhas e
  # confirma. A API agrupa pilhas iguais, divide lotes acima do teto do anúncio
  # (192 unidades) e grava a prateleira sem preço na MESMA transação. O preço
  # vem depois, pela tela de preço + prompt do chat/Bigorna.

  Scenario: abrir o baú de venda mostra o baú certo, sem pedir texto no chat
    When o jogador "Alex" abre o baú de venda
    Then a resposta é ok
    And a resposta não pede texto no chat
    And a resposta não abre menu
    And a resposta abre o baú de venda
    And o baú de venda aberto tem o título "Vender itens"

  Scenario: cancelar o baú de venda fecha sem guardar nada
    When o jogador "Alex" abre o baú de venda
    And o jogador "Alex" cancela o baú de venda
    Then a resposta é ok
    And a resposta fecha o menu
    And a prateleira de "Alex" está vazia

  Scenario: o baú de venda agrupa pilhas iguais numa linha só
    When o jogador "Alex" deposita no baú de venda:
      | slot | material  | name      | qty |
      | 0    | gunpowder | gunpowder | 10  |
      | 1    | gunpowder | gunpowder | 6   |
      | 2    | diamond   | diamond   | 3   |
    Then a resposta é ok
    And o menu aberto é a tela "shop_shelf"
    And a mensagem menciona "Itens guardados"
    And a resposta não pede texto no chat
    And a prateleira de "Alex" tem 2 linhas
    And a prateleira de "Alex" guarda 16 unidades de "gunpowder"
    And a prateleira de "Alex" guarda 3 unidades de "diamond"

  Scenario: o baú de venda separa itens com nomes diferentes
    When o jogador "Alex" deposita no baú de venda:
      | slot | material  | name       | qty |
      | 0    | diamond   | Diamante A | 5   |
      | 1    | diamond   | Diamante B | 7   |
      | 2    | gunpowder | gunpowder  | 3   |
    Then a resposta é ok
    And a prateleira de "Alex" tem 3 linhas
    And a prateleira de "Alex" guarda 12 unidades de "diamond"
    And a prateleira de "Alex" guarda 3 unidades de "gunpowder"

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

  Scenario: item sem nome na prateleira recebe o nome do material
    When o jogador "Alex" confirma o baú de venda com um item sem nome
    Then a resposta é ok
    And o menu aberto é a tela "shop_shelf"
    And o menu aberto tem o item "DIAMOND"

  Scenario: slot fora do baú é ignorado sem recusar o resto
    When o jogador "Alex" deposita no baú de venda:
      | slot | material  | name      | qty |
      | 36   | gunpowder | gunpowder | 10  |
      | 0    | diamond   | diamond   | 3   |
    Then a resposta é ok
    And a prateleira de "Alex" tem exatamente uma linha
    And a prateleira de "Alex" guarda 3 unidades de "diamond"
    And a prateleira de "Alex" guarda 0 unidades de "gunpowder"

  Scenario: confirmar o baú de venda vazio não guarda nada
    When o jogador "Alex" confirma o baú de venda vazio
    Then a resposta não é ok
    And a mensagem menciona "baú"
    And a prateleira de "Alex" está vazia

  Scenario: item sem payload no baú de venda é recusado
    When o jogador "Alex" confirma o baú de venda com um item sem payload
    Then a resposta não é ok
    And a mensagem menciona "inválido"
    And a prateleira de "Alex" está vazia

  Scenario: item sem material no baú de venda é recusado
    When o jogador "Alex" confirma o baú de venda com um item sem material
    Then a resposta não é ok
    And a mensagem menciona "inválido"
    And a prateleira de "Alex" está vazia

  Scenario: pilha vazia no baú de venda é recusada
    When o jogador "Alex" deposita no baú de venda as "0" unidades de "diamond"
    Then a resposta não é ok
    And a mensagem menciona "vazia"
    And a prateleira de "Alex" está vazia

  Scenario: uma pilha acima de 64 unidades é recusada no baú de venda
    When o jogador "Alex" deposita no baú de venda as "65" unidades de "diamond"
    Then a resposta não é ok
    And a mensagem menciona "64"
    And a prateleira de "Alex" está vazia

  Scenario: prateleira cheia recusa o depósito inteiro sem comer o item
    Given a prateleira de "Alex" está cheia
    When o jogador "Alex" deposita no baú de venda as "1" unidades de "diamond"
    Then a resposta não é ok
    And a mensagem menciona "cheia"
    And a prateleira de "Alex" tem 36 linhas

  # ------------------------------------------ preço e prateleira por prompt

  Scenario: a prateleira vazia mostra um aviso, não um buraco
    When o jogador "Alex" abre o menu "shop_shelf"
    Then a resposta é 200
    And o menu aberto é a tela "shop_shelf"
    And o menu aberto tem o item "Prateleira vazia"
    And o item do slot 9 é "Prateleira vazia"
    And o menu aberto tem a chave "shelf.empty"
    And o menu aberto não tem a chave "shelf.add"
    And o menu aberto não tem o item "Adicionar item da mão"

  Scenario: a tela de preço oferece os dois modos, sem teclado numérico
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" clica no slot "0" da prateleira
    Then o menu aberto é a tela "shop_price"
    And o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"
    And o menu aberto tem o item "Tirar da prateleira"
    And o menu aberto não tem o item "1"
    And o lore do slot 4 menciona "unidade"
    And o lore do slot 4 menciona "lote inteiro"

  Scenario: escolher o modo unitário abre o prompt e grava o preço por unidade
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" clica no item "Por unidade"
    Then a resposta pede um texto no chat
    And a resposta pede a pergunta que começa com "shelf_price:"
    And a pergunta menciona "por unidade"
    When o jogador "Alex" responde "5" na pergunta que começa com "shelf_price:"
    Then a resposta é ok
    And a mensagem menciona "Preço definido"
    And a mensagem menciona "por unidade"
    And a mensagem não menciona "lote inteiro"
    And a prateleira de "Alex" tem preço "5" no slot "0"
    And o menu aberto é a loja de "Alex"

  Scenario: escolher o modo atacado abre o prompt e grava o preço pelo lote
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" clica no item "Lote inteiro (atacado)"
    Then a resposta pede um texto no chat
    And a resposta pede a pergunta que começa com "shelf_price:"
    And a pergunta menciona "lote inteiro"
    When o jogador "Alex" responde "100" na pergunta que começa com "shelf_price:"
    Then a resposta é ok
    And a mensagem menciona "Preço definido"
    And a mensagem menciona "pelo lote inteiro"
    And a mensagem não menciona "cada"
    And a prateleira de "Alex" tem preço de atacado "100" no slot "0"
    And o menu aberto é a loja de "Alex"

  Scenario: preço inválido no prompt não grava preço nem cria anúncio
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" tenta definir o preço do slot "0" da prateleira em "abc"
    Then a resposta não é ok
    And a mensagem menciona "Preço inválido"
    And a prateleira de "Alex" não tem preço no slot "0"
    And o jogador "Alex" tem 0 anúncios

  Scenario: depois do preço, clicar na linha anuncia e abre a loja
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" define o preço da prateleira no slot "0" como "5" em "unitário"
    And o jogador "Alex" anuncia o slot "0" da prateleira
    Then a resposta é ok
    And a mensagem menciona "Anúncio criado"
    And a resposta toca o som "block.note_block.chime"
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 64 unidades
    And a prateleira de "Alex" está vazia
    And o menu aberto é a loja de "Alex"
    And o menu aberto tem o item "diamond"

  Scenario: anunciar em atacado não diz cada e abre a loja
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "gunpowder"
    When o jogador "Alex" define o preço da prateleira no slot "0" como "100" em "atacado"
    And o jogador "Alex" anuncia o slot "0" da prateleira
    Then a resposta é ok
    And a mensagem menciona "pelo lote inteiro"
    And a mensagem não menciona "cada"
    And o anúncio de "Alex" é de atacado
    And o anúncio de "Alex" vale 100 NDSC
    And o menu aberto é a loja de "Alex"

  Scenario: tirar um item da prateleira devolve para a mochila
    Given o jogador "Alex" deposita no baú de venda as "64" unidades de "diamond"
    When o jogador "Alex" tira o item do slot "0" da prateleira
    Then a resposta é ok
    And a resposta entrega o item "DIAMOND" com 64 unidades
    And a resposta traz o id da prateleira
    And a prateleira de "Alex" está vazia
    And o menu aberto é a tela "shop_shelf"
    And o menu aberto tem o item "Prateleira vazia"
    And a mensagem menciona "Voltou para a mochila"

  # ------------------------------------------------------- anunciar item

  Scenario: anunciar o item da mão cria o anúncio
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão por "5"
    Then a resposta é ok
    And a resposta toca o som "block.note_block.chime"
    And a mensagem menciona "anúncio"
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 64 unidades
    And o menu aberto é a loja de "Alex"
    And o menu aberto tem o item "gunpowder"

  Scenario: anunciar não cobra nada de ninguém
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    And o jogador "Alex" tem 100 NDSCoins
    When o jogador "Alex" anuncia o item da mão por "5"
    Then a resposta é ok
    And a carteira de "Alex" tem 100 NDSCoins

  # O item anunciado sai da mão do vendedor no DEPÓSITO na prateleira, que é o
  # clique que o tira da mochila. A prova de que a API pede isso ao plugin está
  # em `storage.feature` ("pôr o item na prateleira manda o plugin tirar o item
  # da mão"): o anúncio em si só move a linha da prateleira para a loja.

  Scenario: um anúncio recusado não manda tirar o item da mão
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão por "0"
    Then a resposta não é ok
    And a resposta não manda tirar o item da mão

  # O anúncio nasce na API e o item sai da mão depois. Se ele já não estiver lá
  # (jogou no chão, guardou num baú, morreu no meio do round trip), o anúncio
  # ficaria de pé sem item nenhum — e o jogador teria o item E o anúncio.
  # Cancelar é a compensação: a mesma chave que pede a remoção.

  Scenario: o anúncio cujo item não saiu da mão é cancelado
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão por "5"
    And o anúncio criado é cancelado porque saíram 0 unidades da mochila
    Then a resposta é ok
    And o jogador "Alex" tem 0 anúncios
    And o total de NDSCoins no servidor é 0

  Scenario: cancelar só o que não saiu mantém o anúncio com o que saiu
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão por "5"
    And o anúncio criado é cancelado porque saíram 60 unidades da mochila
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 60 unidades

  Scenario: cancelar um anúncio que já vendeu é recusado
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    And o anúncio de "Bia" é cancelado porque saíram 0 unidades da mochila
    Then a resposta não é ok
    And o jogador "Bia" tem 1 anúncio
    And o anúncio de "Bia" tem 6 unidades

  Scenario: cancelar um anúncio que não existe é recusado
    When o anúncio "list_nao_existe" é cancelado porque saíram 0 unidades da mochila
    Then a resposta não é ok

  # --------------------------------------- o cancel não confia no cliente

  # `cancel` existe para CORRIGIR uma quantidade, então é a rota que mais precisa
  # desconfiar do número que chega. Duas coisas não podem passar: um `taken`
  # maior que o anúncio (inflaria custódia a partir do nada) e um `taken` sobre o
  # anúncio de outra pessoa (apagaria o item de quem não chamou).

  Scenario: cancelar com mais unidades do que o anúncio tem não infla nada
    Given o jogador "Alex" está com 1 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão por "5"
    And o anúncio criado é cancelado porque saíram 192 unidades da mochila
    Then a resposta não é ok
    And o anúncio de "Alex" tem 1 unidades

  Scenario: ninguém cancela o anúncio de outra pessoa
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" cancela o anúncio de "Bia" porque saíram 0 unidades
    Then a resposta não é ok
    And o jogador "Bia" tem 1 anúncio
    And o anúncio de "Bia" tem 10 unidades

  Scenario: ninguém restaura a remoção do anúncio de outra pessoa
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" restaura o anúncio de "Bia"
    Then a resposta não é ok
    And o jogador "Bia" tem 1 anúncio

  Scenario: preço que não é número não cria anúncio
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão por "abc"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios

  Scenario: preço zero não cria anúncio
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão por "0"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios

  Scenario: preço negativo não cria anúncio
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão por "-5"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios

  # Um preço que cabe num int64 mas não cabe num total: 2 unidades a
  # 9.223.372.036.854.775.807 dão um produto NEGATIVO, e "saldo >= total" passa a
  # ser verdade para qualquer carteira.
  #
  # O teto de preço (`MaxUnitPrice`) já impede que uma linha assim NASCÇA pela
  # rota do jogador; esta linha é inserida direto no banco para provar a última
  # barreira, que existe para uma linha antiga ou escrita por fora. Ela tem de
  # ser recusada ANTES de multiplicar, com uma frase — não com um 500 do Postgres.

  Scenario: preço acima do teto não cria anúncio
    Given o jogador "Alex" está com 1 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão por "1000000001"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios

  Scenario: preço no teto cria anúncio
    Given o jogador "Alex" está com 1 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão por "1000000000"
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio

  Scenario: um total que estouraria o int64 é recusado antes de multiplicar
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 2 unidades de "gunpowder" a 9223372036854775807 NDSCoins cada
    When o jogador "Alex" tenta comprar "2" unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a mensagem menciona "grande demais"
    And a carteira de "Alex" tem 100 NDSCoins
    And o anúncio de "Bia" tem 2 unidades

  Scenario: sem item na mão o baú de venda fica vazio e não cria anúncio
    When o jogador "Alex" tenta anunciar o item da mão por "5"
    Then a resposta não é ok
    And a mensagem menciona "baú"
    And o jogador "Alex" tem 0 anúncios

  # --------------------------------------------------------- a lista

  Scenario: a lista mostra os itens de quem tem anúncio
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 3 unidades de "diamond" a 100 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem o item "gunpowder"
    And o menu aberto tem o item "diamond"
    And o menu aberto tem "2" grupos

  Scenario: quem não tem anúncio não aparece no mercado
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem "1" grupo
    And o menu aberto não tem o item "diamond"

  Scenario: a lista vazia mostra um aviso, não um buraco
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem o item "Nenhum item à venda"

  # --------------------------------------------------------- a loja de alguém

  Scenario: abrir a loja de alguém mostra os itens dela
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a loja de "Bia"
    Then a resposta é 200
    And o menu aberto é a loja de "Bia"
    And o menu aberto tem o item "gunpowder"
    And o lore do item "gunpowder" menciona "5 NDSC"
    And o lore do item "gunpowder" menciona "10 unidades"

  Scenario: a loja de outra pessoa não oferece o baú de anunciar
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a loja de "Bia"
    Then o menu aberto tem o item "gunpowder"
    And o menu aberto não tem o item "Vender item"

  # ------------------------------------------------------------- comprar

  Scenario: comprar parte do anúncio cobra e entrega
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta toca o som "entity.experience_orb.pickup"
    And a resposta entrega o item "gunpowder" com 4 unidades
    And a carteira de "Alex" tem 80 NDSCoins
    # 20 NDSC de venda, 1 de imposto (5%, arredondado para baixo).
    And a carteira de "Bia" tem 19 NDSCoins
    And o anúncio de "Bia" tem 6 unidades

  Scenario: a compra avisa todo o servidor
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta avisa todo o servidor que "Alex" comprou 4 de "Bia" por 20 NDSCoins

  Scenario: comprar o resto do anúncio apaga o anúncio
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 10 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And o jogador "Bia" tem 0 anúncios
    # 50 NDSC de venda, 2 de imposto.
    And a carteira de "Bia" tem 48 NDSCoins

  Scenario: sem saldo a compra não acontece
    Given o jogador "Alex" tem 10 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a mensagem menciona "saldo"
    And a carteira de "Alex" tem 10 NDSCoins
    And a carteira de "Bia" tem 0 NDSCoins
    And o anúncio de "Bia" tem 10 unidades
    And nenhuma venda foi registrada

  Scenario: comprar mais do que existe não acontece
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 11 unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a carteira de "Alex" tem 1000 NDSCoins
    And o anúncio de "Bia" tem 10 unidades
    And nenhuma venda foi registrada

  Scenario: quantidade que não é número não compra
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" tenta comprar "abc" unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a carteira de "Alex" tem 100 NDSCoins
    And nenhuma venda foi registrada

  Scenario: quantidade zero não compra
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" tenta comprar "0" unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a carteira de "Alex" tem 100 NDSCoins

  Scenario: comprar um anúncio unitário pergunta a quantidade no chat
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Alex" abre a loja de "Bia"
    And o jogador "Alex" clica no item "gunpowder"
    Then a resposta é ok
    And a resposta não abre menu
    And a resposta pede a pergunta que começa com "shop_buy:"
    And a pergunta menciona "unidades"
    When o jogador "Alex" responde "2" na pergunta que começa com "shop_buy:"
    Then a resposta é ok
    And a carteira de "Alex" tem 80 NDSCoins
    And o anúncio de "Bia" tem 3 unidades

  Scenario: quantidade negativa não compra
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" tenta comprar "-1" unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a mensagem menciona "válida"
    And a carteira de "Alex" tem 100 NDSCoins
    And nenhuma venda foi registrada

  Scenario: uma compra queima só o imposto
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    # 100 - 1 de imposto: o resto continua nas carteiras.
    Then o total de NDSCoins no servidor é 99

  Scenario: comprar um anúncio que já não existe não cobra
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o anúncio de "Bia" foi removido
    When o jogador "Alex" tenta comprar 1 unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a carteira de "Alex" tem 100 NDSCoins
    And nenhuma venda foi registrada

  # ------------------------------------------------------ remover o anúncio

  Scenario: o dono clica no próprio item e o anúncio volta para a mão
    Given o jogador "Alex" anunciou 64 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a própria loja
    And o jogador "Alex" clica no item "gunpowder"
    Then a resposta é ok
    And a resposta entrega o item "gunpowder" com 64 unidades
    And o jogador "Alex" tem 0 anúncios

  Scenario: remover o anúncio não mexe em dinheiro nenhum
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Alex" anunciou 64 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a própria loja
    And o jogador "Alex" clica no item "gunpowder"
    Then a resposta é ok
    And a carteira de "Alex" tem 100 NDSCoins

  # ------------------------------------ remover sem perder o item

  # A remoção acontece na API, mas a ENTREGA acontece no plugin — e só ele sabe
  # se a mochila tem espaço. Se a entrega falhar, o item não pode simplesmente
  # desaparecer: ele volta para a custódia e o jogador tenta de novo depois de
  # esvaziar a mochila.

  Scenario: entrega que falha devolve o anúncio à custódia
    Given o jogador "Alex" anunciou 64 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a própria loja
    And o jogador "Alex" clica no item "gunpowder"
    And a entrega do item falha e o anúncio é restaurado
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 64 unidades
    And a mensagem menciona "mochila"

  Scenario: restaurar um anúncio que continua à venda não duplica nada
    Given o jogador "Alex" anunciou 64 unidades de "gunpowder" a 5 NDSCoins cada
    When o anúncio de "Alex" é restaurado sem ter sido removido
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 64 unidades

  Scenario: o anúncio restaurado pode ser comprado de novo
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Bia" remove o anúncio e a entrega falha
    And o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And a carteira de "Alex" tem 80 NDSCoins

  Scenario: restaurar um anúncio que não existe é recusado
    When o anúncio "list_nao_existe" é restaurado
    Then a resposta não é ok

  # ------------------------------------------------------------- Forbes

  Scenario: o Forbes lista do maior saldo para o menor
    Given o jogador "Alex" tem 10 NDSCoins
    And o jogador "Bia" tem 30 NDSCoins
    And o jogador "Caio" tem 20 NDSCoins
    When o jogador "Alex" abre o menu "forbes"
    Then o menu aberto é "forbes"
    And o menu aberto tem o item "Bia"
    And o item "Bia" vem antes do item "Caio"
    And o item "Caio" vem antes do item "Alex"
    And o lore do item "Bia" menciona "30 NDSC"

  Scenario: o Forbes vazio mostra um aviso, não um buraco
    When o jogador "Alex" abre o menu "forbes"
    Then o menu aberto tem o item "Ninguém ainda"

  # ---------------------------------------------------------- navegação

  Scenario: a loja tem Voltar e Fechar
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: o Forbes volta para o placar
    When o jogador "Alex" abre o menu "forbes"
    And o jogador "Alex" clica no item "Voltar"
    Then a resposta é ok
    And o menu aberto é "ranks"

  Scenario: a loja de alguém volta para a lista de lojas
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a loja de "Bia"
    And o jogador "Alex" clica no item "Voltar"
    Then a resposta é ok
    And o menu aberto é "shop"

  # ------------------------------------------------------- concorrência

  # O caso que quebra um marketplace ingênuo: dois compradores clicando ao mesmo
  # tempo no ÚLTIMO item. Sem lock, os dois leem "tem 1", os dois pagam e um
  # deles recebe um item que não existe mais. A transação serializa: um vence,
  # o outro lê de novo e é recusado.

  Scenario: dois compradores ao mesmo tempo no último item, só um leva
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Caio" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 5 NDSCoins cada
    When "Alex" e "Caio" compram 1 unidade de "gunpowder" de "Bia" ao mesmo tempo
    Then exatamente 1 compra foi concluída
    And o jogador "Bia" tem 0 anúncios
    And o total de NDSCoins no servidor é 200
    And nenhuma carteira ficou negativa

  # ------------------------------------------- a chave do estorno

  # O plugin precisa do id da venda para pedir o estorno quando a entrega do
  # item falhar. Sem ele na resposta, o rollback é impossível: o plugin teria
  # que adivinhar qual venda desfazer.

  Scenario: a compra devolve o id da venda que pode ser estornada
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta é ok
    And a resposta traz o id da venda registrada

  Scenario: o id devolvido estorna a compra que ele mesmo criou
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    And o estorno usado é o id que a compra devolveu
    Then a resposta é ok
    And a carteira de "Alex" tem 100 NDSCoins
    And o anúncio de "Bia" tem 10 unidades

  Scenario: uma compra recusada não devolve id de venda
    Given o jogador "Alex" tem 10 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a resposta não traz id de venda

  # ------------------------------------------------ estorno (entrega falhou)

  # A entrega do item acontece no plugin, depois do commit. Se ela falhar, a
  # venda precisa ser desfeita SEM perder dinheiro nem item — e o estorno
  # repetido não pode pagar o comprador duas vezes.

  Scenario: estornar uma venda devolve o dinheiro e o item ao vendedor
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    And a venda é estornada porque a entrega falhou
    Then a resposta é ok
    And a carteira de "Alex" tem 100 NDSCoins
    And a carteira de "Bia" tem 0 NDSCoins
    And o anúncio de "Bia" tem 10 unidades

  Scenario: estornar duas vezes não paga o comprador duas vezes
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    And a venda é estornada porque a entrega falhou
    And a venda é estornada de novo
    Then a carteira de "Alex" tem 100 NDSCoins
    And o anúncio de "Bia" tem 10 unidades

  Scenario: estornar uma venda que não existe não faz nada
    When a venda "sale_nao_existe" é estornada
    Then a resposta não é ok
    And o total de NDSCoins no servidor é 0

  Scenario: estorno com o vendedor sem saldo não desfaz nada
    # O vendedor recebeu e já gastou. Desfazer "pela metade" criaria NDSCoin do
    # nada: o comprador seria reembolsado com dinheiro que não existe. A venda
    # fica registrada como pendente e o estorno é recusado.
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" compra 4 unidades de "gunpowder" de "Bia"
    And o jogador "Bia" gasta todos os NDSCoins
    And a venda é estornada porque a entrega falhou
    Then a resposta não é ok
    And a mensagem menciona "estornar"
    And a carteira de "Alex" tem 80 NDSCoins
    And o anúncio de "Bia" tem 6 unidades
