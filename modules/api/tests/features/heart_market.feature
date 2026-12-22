# O coração NÃO vira item para ser vendido.
#
# ## A diferença que esta feature protege
#
# O caminho antigo transformava a posse num vale (`NETHER_STAR`) que o jogador
# levava para a loja: o coração saía da coleção, virava um item solto e podia ser
# duplicado, perdido num baú ou vendido duas vezes. Agora o anúncio é a POSSE: o
# dono continua com ela até alguém comprar, e a compra emite a linha
# `hearts vender <kind> <uuid do vendedor>`, que o jar aplica. Nada é entregue no
# inventário — por isso `result.Item` precisa continuar vazio.
#
# ## O que a API garante sozinha
#
# - o anúncio carrega `heart_kind`, então o mercado sabe que aquilo é um coração;
# - a compra revalida dono e contador de trocas DENTRO da transação, antes de
#   cobrar;
# - um anúncio morto (coração que saiu do vendedor ou gastou as trocas) sai da
#   loja em vez de ficar oferecendo algo que ninguém consegue vender;
# - o estorno devolve o dinheiro e o anúncio, porque a transferência é a única
#   ponta que pode falhar depois da cobrança.

Feature: O coração é anunciado e vendido como posse, sem virar item

  Background:
    Given um servidor de teste com o seed aplicado
    And o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" tem 100 NDSCoins
    And o plugin grava que o coração "zombie" é do jogador "Alex"

  Scenario: confirmar o preço cria um anúncio de posse
    When o jogador "Alex" abre a doação do coração "zombie"
    And o jogador "Alex" clica em vender o coração "zombie" na loja
    Then a resposta é ok
    And a resposta pede a pergunta "hearts_price:zombie"
    When o jogador "Alex" digita o preço "25" no prompt do coração
    Then a resposta é ok
    And o menu aberto é "hearts_transfer:zombie"
    And o anúncio do coração "zombie" está na loja por 25 NDSCoins
    And o jogador "Alex" tem 1 anúncio
    And o jogador "Alex" tem 100 NDSCoins

  Scenario: o anúncio aparece na loja do dono e no mercado
    When o jogador "Alex" abre a doação do coração "zombie"
    And o jogador "Alex" clica em vender o coração "zombie" na loja
    Then a resposta é ok
    And a resposta pede a pergunta "hearts_price:zombie"
    When o jogador "Alex" digita o preço "25" no prompt do coração
    Then a resposta é ok
    And o jogador "Alex" abre a própria loja
    Then o menu aberto tem o item "Coração de Zumbi"
    And o lore do item "Coração de Zumbi" menciona "posse"
    And o item chamado "Coração de Zumbi" usa o material "ROTTEN_FLESH"
    And o item chamado "Coração de Zumbi" usa o modelo "icons/coracao_zumbi"
    When o jogador "Bia" abre o menu "shop"
    Then o menu aberto tem o item "Coração de Zumbi"

  Scenario: comprar o coração cobra e manda transferir a posse
    Given o jogador "Alex" anunciou o coração "zombie" por 25 NDSCoins
    When o jogador "Bia" abre o menu "shop"
    And o jogador "Bia" clica no item "Coração de Zumbi"
    Then a resposta é ok
    And a resposta manda vender o coração "zombie" de "Alex"
    And a resposta traz o id da venda registrada
    And a resposta não entrega item
    And a carteira de "Bia" tem 75 NDSCoins
    And o jogador "Alex" tem 0 anúncios

  Scenario: o estorno devolve o dinheiro e o anúncio
    Given o jogador "Alex" anunciou o coração "zombie" por 25 NDSCoins
    And o jogador "Bia" comprou o coração "zombie" na loja
    When a venda é estornada porque a entrega falhou
    Then a carteira de "Bia" tem 100 NDSCoins
    And o jogador "Alex" tem 1 anúncio
    And o anúncio do coração "zombie" está na loja por 25 NDSCoins

  Scenario: um coração que gastou as trocas não pode ser anunciado
    Given o plugin grava que o coração "zombie" é do jogador "Alex" com 5 trocas
    When o jogador "Alex" abre a doação do coração "zombie"
    And o jogador "Alex" clica em vender o coração "zombie" na loja
    And o jogador "Alex" digita o preço "25" no prompt do coração
    Then a resposta não é ok
    And a mensagem menciona "abrir mão"
    And o jogador "Alex" tem 0 anúncios

  Scenario: um coração aposentado que voltou ao pool não volta à loja
    Given o plugin grava que o coração "zombie" é do jogador "Alex" com 5 trocas
    And o plugin tenta tirar o coração "zombie" do jogador "Alex"
    And o plugin grava que o coração "zombie" é do jogador "Alex"
    When o jogador "Alex" abre a doação do coração "zombie"
    And o jogador "Alex" clica em vender o coração "zombie" na loja
    And o jogador "Alex" digita o preço "25" no prompt do coração
    Then a resposta não é ok
    And a mensagem menciona "abrir mão"
    And o jogador "Alex" tem 0 anúncios

  Scenario: um coração que saiu do vendedor tira o anúncio da loja
    Given o jogador "Alex" anunciou o coração "zombie" por 25 NDSCoins
    And o plugin grava que o coração "zombie" é do jogador "Caio"
    When o jogador "Bia" abre o menu "shop"
    And o jogador "Bia" clica no item "Coração de Zumbi"
    Then a resposta não é ok
    And a mensagem menciona "não está mais com o vendedor"
    And a carteira de "Bia" tem 100 NDSCoins
    And o jogador "Alex" tem 0 anúncios
