# Ataques contra a loja — o que um jogador mal-intencionado tentaria
#
# A feature `shop.feature` prova que a loja FUNCIONA. Esta prova que ela não
# PODE SER ABUSADA. A diferença importa porque as duas falhas têm custos
# opostos: um bug funcional aparece (o jogador reclama), um buraco de duplicação
# é silencioso e cresce com o tempo.
#
# Cada cenário aqui ataca uma hipótese concreta, não um comportamento genérico:
#
#   1. duplicar item usando o caminho de COMPENSAÇÃO (`restore`), que existe
#      justamente para consertar entrega falha;
#   2. esconder ou apagar o anúncio de outro jogador (`cancel`);
#   3. estourar número em algum ponto que não o total da compra;
#   4. forjar o teclado de compra para comprar de si mesmo e mover dinheiro em
#      círculo.
#
# Nada aqui testa "o servidor é educado". Testa se o dinheiro e o item
# continuam contáveis depois do ataque.

Feature: A loja resiste a abuso

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------- o caminho de compensação
  #
  # `restore` é a rota que o plugin chama DEPOIS que o jogador saiu: o dono
  # clicou no próprio anúncio, levou o item, a mochila estava cheia e a entrega
  # falhou. A rota devolve o anúncio à custódia.
  #
  # O buraco: ela aceita `caller` vazio. Com `caller` vazio o SQL não filtra
  # vendedor, então QUALQUER anúncio removido volta para a loja. E um anúncio
  # removido é justamente um anúncio cujo item já está na mão do dono — devolvê-lo
  # coloca à venda um item que ninguém tem em custódia. O dono vende duas vezes.
  #
  # O plugin implantado já manda `caller` (confirmado no jar), então exigir o
  # parâmetro não quebra o rollback.

  Scenario: restaurar sem dizer quem chama não devolve o anúncio à custódia
    Given o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Bia" removeu o anúncio dela com a entrega falhando
    When o anúncio de "Bia" é restaurado sem caller
    Then a resposta não é ok
    And o jogador "Bia" tem 0 anúncios

  Scenario: restaurar sem dizer quem chama não duplica o anúncio que já voltou para a mão
    Given o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Bia" removeu o anúncio dela
    When o anúncio de "Bia" é restaurado sem caller
    Then a resposta não é ok
    And o jogador "Bia" tem 0 anúncios

  # ------------------------------------------------------- apagar o dos outros
  #
  # `cancel` encolhe ou apaga um anúncio. Com `caller` vazio o repositório não
  # filtra dono (`ownerUUID != "" && ...`), então um id errado do plugin — ou uma
  # chamada com a chave na mão — apaga o anúncio de outra pessoa. O item some da
  # loja sem o dono ter pedido.

  Scenario: cancelar sem dizer quem chama não apaga o anúncio de ninguém
    Given o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o anúncio de "Bia" é cancelado sem caller porque saíram 0 unidades
    Then a resposta não é ok
    And o jogador "Bia" tem 1 anúncio
    And o anúncio de "Bia" tem 5 unidades

  Scenario: cancelar o anúncio de outro jogador não encolhe o anúncio
    Given o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Alex" cancela o anúncio de "Bia" porque saíram 0 unidades
    Then a resposta não é ok
    And o jogador "Bia" tem 1 anúncio
    And o anúncio de "Bia" tem 5 unidades

  # ------------------------------------------------------------ números hostis
  #
  # `cleanNumber` toma o texto do chat. Um preço que é só separador vira string
  # vazia — e string vazia não pode virar preço 0, nem 1, nem estourar o parse.

  Scenario: um preço que é só separador não cria anúncio
    Given o jogador "Alex" está com 5 unidades de "gunpowder" na mão
    When o jogador "Alex" tenta anunciar o item da mão por ",00"
    Then a resposta não é ok
    And o jogador "Alex" tem 0 anúncios

  Scenario: uma quantidade que é só separador não compra
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Alex" tenta comprar ".00" unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a carteira de "Alex" tem 100 NDSCoins

  Scenario: comprar a quantidade máxima pelo preço máximo não cria dinheiro
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 192 unidades de "gunpowder" a 1000000000 NDSCoins cada
    When o jogador "Alex" tenta comprar "192" unidades de "gunpowder" de "Bia"
    Then a resposta não é ok
    And a carteira de "Alex" tem 100 NDSCoins
    And o anúncio de "Bia" tem 192 unidades

  # --------------------------------------------------------- o próprio anúncio
  #
  # O vendedor que clica no próprio item REMOVE o anúncio — é o caminho certo.
  # O ataque é outro: mandar a tecla de confirmar do teclado de compra com o id
  # do próprio anúncio. Aí a compra não passa por clique nenhum, e a checagem de
  # dono tem que estar no handler da compra.

  Scenario: confirmar a compra do próprio anúncio pelo teclado é recusado
    Given o jogador "Bia" tem 100 NDSCoins
    And o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Bia" confirma a compra do anúncio dele com "5"
    Then a resposta não é ok
    And a carteira de "Bia" tem 100 NDSCoins
    And o anúncio de "Bia" tem 5 unidades

  # ------------------------------------------------------------ integridade
  #
  # Depois de todos os ataques, o invariante que fecha a loja: a soma de todas
  # as carteiras tem que ser exatamente o que o cenário criou. Um ataque que
  # duplicasse dinheiro apareceria aqui mesmo se passasse por todos os outros.

  Scenario: nenhum ataque muda o total de NDSCoins do servidor
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" tem 100 NDSCoins
    And o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Alex" cancela o anúncio de "Bia" porque saíram 0 unidades
    And o jogador "Bia" confirma a compra do anúncio dele com "5"
    And o jogador "Alex" tenta comprar "192" unidades de "gunpowder" de "Bia"
    And o anúncio de "Bia" é restaurado sem caller
    Then o total de NDSCoins no servidor é 200
