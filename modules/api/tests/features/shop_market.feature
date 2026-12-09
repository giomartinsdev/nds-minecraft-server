# O mercado numa tela só: todos os anúncios de todo mundo, agrupados por item.
#
# ## Por que esta feature existe separada de `shop.feature`
#
# `shop.feature` fixa o dinheiro e a custódia (comprar, remover, estornar). Esta
# fixa a DESCOBERTA: o jogador abre a loja e vê o que existe, sem entrar de loja
# em loja. O modelo antigo — uma linha por vendedor, e o item só depois de um
# clique — obrigava a visitar N lojas para comparar N preços do mesmo item.
#
# ## A regra que não pode regredir
#
# Um grupo é o ITEM, não o material. Um `STICK` encantado e um `STICK` comum são
# materiais iguais e itens diferentes: agrupá-los faria o comprador achar que o
# palito barato é o encantado. A identidade do grupo é (material, nome, payload),
# e o payload é opaco para a API — comparado byte a byte, nunca interpretado.

Feature: O mercado mostra todos os itens, agrupados, numa tela só

  Background:
    Given um servidor de teste com o seed aplicado

  # -------------------------------------------------------- o mercado inteiro

  Scenario: o mercado mistura os itens de todos os vendedores
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 3 unidades de "diamond" a 100 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem o item "gunpowder"
    And o menu aberto tem o item "diamond"
    And o menu aberto tem "2" grupos

  Scenario: o mesmo item de dois vendedores vira uma linha só
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 4 unidades de "gunpowder" a 9 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem "1" grupo
    And o lore do item "gunpowder" menciona "2 ofertas"
    And o lore do item "gunpowder" menciona "5 NDSC"

  # Um `STICK` encantado no criativo e um `STICK` comum são o MESMO material e
  # itens DIFERENTES. Agrupar por material faria o comprador comparar um
  # Sharpness V com um graveto.
  Scenario: item encantado não se agrupa com o item comum
    Given o jogador "Bia" anunciou 10 unidades de "STICK" a 5 NDSCoins cada
    And o jogador "Caio" anunciou um "STICK" encantado por 50 NDSCoins
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem "2" grupos

  Scenario: o mercado vazio mostra um aviso, não um buraco
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem o item "Nenhum item à venda"

  # ------------------------------------------------------------- as ofertas

  Scenario: clicar no item mostra todas as ofertas daquele item
    Given o jogador "Caio" anunciou 4 unidades de "gunpowder" a 9 NDSCoins cada
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "gunpowder"
    Then o menu aberto tem "2" anúncios
    And o menu aberto não tem dois itens no mesmo slot
    And a oferta de "Bia" vem antes da oferta de "Caio"
    And o lore da oferta de "Bia" menciona "5 NDSC"
    And o lore da oferta de "Caio" menciona "9 NDSC"

  # Comprar dentro do grupo tem de comprar do VENDEDOR daquela linha, não do
  # mais barato do grupo: é o preço que o jogador clicou que vale.
  Scenario: comprar dentro do grupo compra do vendedor daquela oferta
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 4 unidades de "gunpowder" a 9 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "gunpowder"
    And o jogador "Alex" compra a oferta de "Caio" em 2 unidades
    Then a resposta é ok
    And a carteira de "Alex" tem 82 NDSCoins
    And a carteira de "Bia" tem 0 NDSCoins
    And o anúncio de "Caio" tem 2 unidades

  Scenario: ofertas de um item voltam para o mercado
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "gunpowder"
    And o jogador "Alex" clica no item "Voltar"
    Then a resposta é ok
    And o menu aberto é "shop"

  # Ordenar dentro das ofertas reordena AS OFERTAS: mandar o jogador de volta ao
  # mercado no meio da comparação perderia o item que ele acabou de abrir.
  Scenario: ordenar dentro das ofertas não sai do item
    Given o jogador "Caio" anunciou 4 unidades de "gunpowder" a 9 NDSCoins cada
    And o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "gunpowder"
    And o jogador "Alex" clica no item "Mais baratos"
    Then o menu aberto tem "2" anúncios
    And a oferta de "Bia" vem antes da oferta de "Caio"

  # ------------------------------------------------------- a visão por loja

  # O mercado agrupado é a tela padrão, mas quem procura "o que o fulano vende"
  # pensa em PESSOAS, não em itens. O botão ao lado da carteira abre a visão
  # antiga — uma linha por jogador — sem tirar o mercado do caminho de quem só
  # quer comparar preços.
  Scenario: os controles da loja ficam na mesma barra de Voltar e Fechar
    # Tudo o que é botão da loja mora na ÚLTIMA fileira, junto de Voltar/Fechar,
    # inclusive os três filtros de ordem: nada de controle no cabeçalho.
    When o jogador "Alex" abre o menu "shop"
    Then o item do slot 46 é "Minha loja"
    And o item do slot 46 tem a cabeça de "Alex"
    And o item do slot 47 é "Vender item"
    And o item do slot 49 é "Lojas dos jogadores"
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"

  Scenario: a visão por loja lista os jogadores com anúncio
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 3 unidades de "diamond" a 100 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Lojas dos jogadores"
    Then o menu aberto tem "2" lojas
    And o menu aberto tem o item "Bia"
    And o menu aberto tem o item "Caio"

  # Clicar num jogador dentro dessa visão abre a loja DELE: é o caminho antigo,
  # preservado, e a razão de a visão existir.
  Scenario: clicar num jogador na visão por loja abre a loja dele
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Lojas dos jogadores"
    And o jogador "Alex" clica no item "Bia"
    Then o menu aberto é a loja de "Bia"
    And o menu aberto tem o item "gunpowder"

  Scenario: a visão por loja volta para o mercado
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Lojas dos jogadores"
    And o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "shop"

  Scenario: a visão por loja vazia mostra um aviso
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Lojas dos jogadores"
    Then o menu aberto tem o item "Nenhuma loja ainda"

  # --------------------------------------------------------------- ordenar

  # O preço de um anúncio por atacado é o do LOTE (5 NDSC pelas 64 unidades), não
  # o da unidade. Dividir o lote pela quantidade dava 5/64 = 0 em inteiro, e a
  # linha anunciava "A partir de: 0 NDSC" num mercado onde nada custa zero. O
  # número honesto é o que o comprador PAGA para começar a comprar: no unitário
  # a unidade, no atacado o lote.
  Scenario: anúncio por atacado não anuncia "A partir de: 0"
    Given o jogador "Bia" anunciou 64 unidades de "glass" a 5 NDSCoins pelo lote
    When o jogador "Alex" abre o menu "shop"
    Then o lore do item "glass" menciona "A partir de: 5 NDSC"
    And o lore do item "glass" não menciona "A partir de: 0 NDSC"

  # A ordem ativa continua marcada, e as três opções ficam na MESMA fileira de
  # Voltar/Fechar, entre Lojas dos jogadores e Fechar. O pager saiu dessa
  # fileira (ela está cheia) e mora nos cantos do cabeçalho.
  Scenario: os filtros de ordem ficam na barra de Voltar e Fechar
    When o jogador "Alex" abre o menu "shop"
    Then o item do slot 50 é "Mais recentes"
    And o item do slot 51 é "Mais baratos"
    And o item do slot 52 é "Mais unidades"
    And o item do slot 6 é vidro

  Scenario: mais recentes primeiro é a ordem de entrada do mercado
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 3 unidades de "diamond" a 100 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    Then o item "diamond" vem antes do item "gunpowder"

  Scenario: ordenar por preço põe o mais barato primeiro
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 3 unidades de "diamond" a 100 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Mais baratos"
    Then o item "gunpowder" vem antes do item "diamond"

  Scenario: ordenar por unidades põe o estoque maior primeiro
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    And o jogador "Caio" anunciou 3 unidades de "diamond" a 100 NDSCoins cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Mais unidades"
    Then o item "gunpowder" vem antes do item "diamond"

  # A ordem continua valendo na página 2: quem folheou até lá não quer voltar
  # ao começo da lista para achar o próximo item.
  Scenario: a ordem escolhida sobrevive à paginação
    Given "40" jogadores têm um anúncio de item diferente cada
    When o jogador "Alex" abre o menu "shop"
    And o jogador "Alex" clica no item "Mais baratos"
    And o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto tem o título "&6&lLoja"
    And o menu aberto tem "4" grupos

  # ----------------------------------------------------------- paginação

  Scenario: os grupos paginam como as enquetes
    Given "40" jogadores têm um anúncio de item diferente cada
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem "36" grupos
    # A seta mora no canto do cabeçalho, não na fileira cheia de botões.
    And o item do slot 8 é "Próxima página"
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto tem "4" grupos
    And o item do slot 0 é "Página anterior"
    And o menu aberto não tem o item "Próxima página"
