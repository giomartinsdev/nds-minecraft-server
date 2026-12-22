# Ataques contra a loja pelas ROTAS HTTP, não pelo bus
#
# ## Por que esta feature existe separada de `shop.feature`
#
# `shop.feature` chama o BUS diretamente para `refund`, `restore` e `cancel`. Isso
# prova a regra de negócio, mas pula o HANDLER — e é no handler que ficam a
# validação do `caller`, a exigência de `taken` e a conversão do JSON. Um handler
# que aceitasse `taken: -1`, ou que tratasse `caller` vazio como "qualquer um",
# passaria verde na suíte atual.
#
# Aqui cada ataque é um `POST` de verdade contra o router real, com a API key de
# verdade. É a superfície que um cliente comprometido veria — e a única que um
# dia vai receber um pedido de alguém além do plugin.
#
# ## O que NÃO está aqui, e por quê
#
# Não há cenário de "jogador forja o UUID": o plugin é quem põe o UUID no corpo,
# a partir da conexão do jogador, e a rota confia na API key para isso. Quem
# forja UUID está com a chave na mão, e aí a loja é o menor dos problemas. O que
# dá para garantir sem a chave na mão é o que está abaixo.

Feature: As rotas de compensação não são uma porta dos fundos

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------- autenticação primeiro
  #
  # Toda rota `/v1` exige a chave. Se uma delas fosse anônima, qualquer scanner
  # que achasse o host poderia estornar vendas. O `healthz` é a única exceção
  # declarada e não toca em nada.

  Scenario: estorno sem a chave da API não passa
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    When eu chamo a rota "POST /v1/sales/SALE_ID/refund" sem a chave
    Then a resposta HTTP é 401
    And a carteira de "Alex" tem 90 NDSCoins

  Scenario: restauração sem a chave da API não passa
    Given o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    When eu chamo a rota "POST /v1/listings/LISTING_ID/restore" sem a chave
    Then a resposta HTTP é 401

  # ------------------------------------------------------ identidade no restore
  #
  # `restore` tira um anúncio de `removed_at`, devolvendo o item à custódia. Um
  # anúncio removido é um cujo item JÁ está na mão do dono, então devolvê-lo
  # coloca à venda um item que ninguém tem em custódia — o dono vende duas vezes.
  # A rota exige `caller` e o confere contra o dono; ausente é 400, e o
  # repositório também falha fechado, para nenhum outro chamador esquecer.

  Scenario: restaurar sem dizer quem chama é recusado pelo handler
    Given o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Bia" removeu o anúncio dela
    When eu chamo a rota de restaurar o anúncio de "Bia" sem caller
    Then a resposta HTTP é 400
    And o jogador "Bia" tem 0 anúncios

  Scenario: restaurar o anúncio de outra pessoa, dizendo quem chama, é recusado
    Given o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Bia" removeu o anúncio dela
    When o jogador "Alex" chama a rota de restaurar o anúncio de "Bia"
    Then a resposta não é ok
    # "não existe mais" seria uma mentira: o anúncio existe, só não é dele. A
    # frase importa porque o plugin a mostra ao jogador e um operador a lê no log
    # quando investiga custódia.
    And a mensagem menciona "não é seu"
    And o jogador "Bia" tem 0 anúncios

  Scenario: restaurar o próprio anúncio com a entrega falha devolve o item à loja
    Given o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Bia" removeu o anúncio dela
    When a rota de restaurar o anúncio de "Bia" é chamada pela dona
    Then a resposta é ok
    And o jogador "Bia" tem 1 anúncio
    And o anúncio de "Bia" tem 1 unidades

  # ---------------------------------------- o baú e a prateleira (mesma porta)
  #
  # `restore` e `trim` do baú e da prateleira existem pelo mesmo motivo do
  # `restore` do anúncio: o item saiu da custódia na API e a entrega pode falhar
  # no plugin. As rotas são novas, então precisam da MESMA prova: a chave é
  # exigida, `caller` é obrigatório e ninguém compensa a custódia de outra
  # pessoa. Sem isso, uma rota nova seria a porta dos fundos que esta feature
  # existe para fechar.

  Scenario: restaurar o baú sem a chave da API não passa
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When eu chamo a rota "POST /v1/storage/STORAGE_ID/restore" sem a chave
    Then a resposta HTTP é 401

  Scenario: restaurar a prateleira sem a chave da API não passa
    Given o jogador "Alex" deposita as "4" unidades de "diamond" na prateleira
    When eu chamo a rota "POST /v1/shelf/SHELF_ID/restore" sem a chave
    Then a resposta HTTP é 401

  Scenario: restaurar o baú sem dizer quem chama é recusado pelo handler
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When eu chamo a rota de restaurar o baú de "Alex" sem caller
    Then a resposta HTTP é 400

  Scenario: restaurar a prateleira sem dizer quem chama é recusado pelo handler
    Given o jogador "Alex" deposita as "4" unidades de "diamond" na prateleira
    When eu chamo a rota de restaurar a prateleira de "Alex" sem caller
    Then a resposta HTTP é 400

  Scenario: corrigir o depósito do baú sem dizer quem chama é recusado
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When eu chamo a rota de corrigir o baú de "Alex" sem caller
    Then a resposta HTTP é 400

  Scenario: corrigir o depósito da prateleira sem dizer quem chama é recusado
    Given o jogador "Alex" deposita as "4" unidades de "diamond" na prateleira
    When eu chamo a rota de corrigir a prateleira de "Alex" sem caller
    Then a resposta HTTP é 400

  Scenario: corrigir o baú com taken negativo é recusado pelo handler
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When o jogador "Alex" chama a rota de corrigir o baú dizendo que saíram -1
    Then a resposta HTTP é 400
    And o baú de "Alex" tem 4 unidades de "diamond"

  # A custódia é de UM jogador. Se a rota aceitasse `caller` de outra pessoa, um
  # cliente com a chave moveria o item do baú de alguém para o próprio.
  Scenario: restaurar o baú de outra pessoa pela rota é recusado
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When o jogador "Bia" chama a rota de restaurar o baú de "Alex"
    Then a resposta não é ok
    And a mensagem menciona "não é seu"

  Scenario: corrigir o depósito do baú de outra pessoa pela rota é recusado
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When o jogador "Bia" chama a rota de corrigir o baú de "Alex" dizendo que saíram 0
    Then a resposta não é ok
    And a mensagem menciona "não é seu"
    And o baú de "Alex" tem 4 unidades de "diamond"

  # E a dona consegue, que é o caminho que o plugin usa de verdade.
  Scenario: a dona restaura a própria retirada do baú pela rota
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    And o jogador "Alex" retira o slot "0" do baú
    When a rota de restaurar o baú de "Alex" é chamada pela dona
    Then a resposta é ok
    And o baú de "Alex" tem 4 unidades de "diamond"

  Scenario: a dona corrige o próprio depósito do baú pela rota
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When a rota de corrigir o baú de "Alex" é chamada pela dona dizendo que saíram 2
    Then a resposta é ok
    And o baú de "Alex" tem 2 unidades de "diamond"

  Scenario: a dona corrige o próprio depósito da prateleira pela rota
    Given o jogador "Alex" deposita as "4" unidades de "diamond" na prateleira
    When a rota de corrigir a prateleira de "Alex" é chamada pela dona dizendo que saíram 3
    Then a resposta é ok
    And a prateleira de "Alex" tem 3 unidades de "diamond"

  Scenario: corrigir o depósito duas vezes pela rota não infla nada
    Given o jogador "Alex" guardou 4 unidades de "diamond" no baú
    When a rota de corrigir o baú de "Alex" é chamada pela dona dizendo que saíram 2
    And a rota de corrigir o baú de "Alex" é chamada pela dona dizendo que saíram 2 de novo
    Then o baú de "Alex" tem 2 unidades de "diamond"

  # ---------------------------------------------------------- números inválidos
  #
  # O `taken` do cancelamento é um número vindo de fora. Negativo não pode
  # significar "devolve tudo" (viraria item do nada), e ausente não pode virar
  # zero por acidente (apagaria o anúncio inteiro).

  Scenario: cancelar com taken negativo é recusado pelo handler
    Given o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When eu chamo cancelar o anúncio de "Bia" com taken -1
    Then a resposta HTTP é 400
    And o anúncio de "Bia" tem 5 unidades

  Scenario: cancelar sem taken é recusado pelo handler
    Given o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When eu chamo cancelar o anúncio de "Bia" sem taken
    Then a resposta HTTP é 400
    And o anúncio de "Bia" tem 5 unidades

  Scenario: cancelar um anúncio de outra pessoa pela rota é recusado
    Given o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Alex" chama cancelar o anúncio de "Bia" dizendo que saíram 5
    Then a resposta não é ok
    And o anúncio de "Bia" tem 5 unidades

  # ------------------------------------------------- os ids CODIFICADOS na URL
  #
  # O plugin Java monta a URL com `URLEncoder.encode(screenId)`, que transforma o
  # `:` em `%3A`. Telas com slug dependem disso: a loja de alguém
  # (`shop:<uuid>`), a tela de preço (`shop_price:<id>`), uma votação e um grupo
  # de voz. A compra unitária não é tela: o clique devolve o prompt
  # `shop_buy:<id>` e a quantidade volta pelo chat.
  #
  # Medido contra a API de dev: `/v1/screens/shop%3A<uuid>` respondia 404
  # "não encontrado" enquanto `/v1/screens/shop:<uuid>` respondia 200. Ou seja,
  # NENHUMA dessas telas abria no jogo — o roteador não desescapa o parâmetro — e
  # o teste antigo não pegava porque ele monta a URL com o `:` cru.
  #
  # O cenário usa o caminho do plugin, não o conveniente: é a URL que o jogador
  # recebe.

  Scenario: a loja de alguém abre com o id codificado como o plugin manda
    Given o jogador "Bia" anunciou 10 unidades de "gunpowder" a 5 NDSCoins cada
    When o jogador "Alex" abre a loja de "Bia" pela URL codificada
    Then a resposta HTTP é 200
    And o menu aberto tem o item "gunpowder"

  Scenario: a tela de preço abre com o id codificado
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    And o jogador "Alex" põe o item da mão na prateleira
    When o jogador "Alex" abre a tela de preço pela URL codificada
    Then a resposta HTTP é 200
    And o menu aberto é a tela de preço
    And o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"

  # -------------------------------------------------------------- idempotência
  #
  # O estorno é chamado quando a entrega falha. Se a chamada for repetida (o
  # plugin tenta de novo, ou o jogador reconecta e o cliente reenvia), o segundo
  # POST não pode pagar de novo. A rota é a mesma; o efeito tem que ser nenhum.

  Scenario: estornar a mesma venda duas vezes pela rota paga uma vez só
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 10 NDSCoins cada
    And o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    When eu chamo a rota de estornar a última venda
    And eu chamo a rota de estornar a última venda de novo
    Then a carteira de "Alex" tem 100 NDSCoins
    And a carteira de "Bia" tem 0 NDSCoins
