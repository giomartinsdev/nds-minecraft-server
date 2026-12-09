# O diário de auditoria
#
# Todo caminho que guarda um item ou move uma moeda escreve numa tabela do
# Postgres. Em vez de instrumentar cada função (e esquecer uma), o banco escreve
# o diário: uma linha por mudança de linha, com o ANTES e o DEPOIS completos.
#
# ## Por que no banco e não no código
#
# O `Trim` corrige um depósito com `UPDATE qty`, sobrescrevendo a quantidade. Um
# log escrito pela aplicação precisaria lembrar de registrar o valor antigo em
# cada um dos quatro caminhos (depositar, retirar, restaurar, corrigir). O
# trigger vê a linha inteira antes e depois, então o valor antigo existe mesmo
# quando o código o descarta — e um caminho novo que esquecer de logar continua
# auditado.
#
# ## O que o diário NÃO é
#
# Não é uma tabela de estado: nada aqui é lido para desenhar o baú. É o livro
# razão. Se ele discordar de `storage_slots`, o diário é a verdade e o estado é o
# suspeito.
#
# ## Ator
#
# O diário grava o dono da LINHA quando ela tem um (`player_uuid`, `seller_uuid`,
# `buyer_uuid`). Ele não grava "quem clicou" quando a linha não tem esse dado
# (`module_flags` guarda o interruptor, não o admin). O caminho para isso é a
# trilha de eventos, que leva o jogador no payload — não um campo inventado.

Feature: Diário de auditoria de itens e dinheiro

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------- custódia

  Scenario: depositar guarda a linha inteira no diário
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then o diário registra 1 criação em "storage_slots" de "Alex"
    And o diário mostra 64 unidades de "diamond" na criação do slot 0 de "Alex"
    And o diário guarda o payload e o material da criação do slot 0 de "Alex"

  Scenario: retirar aparece no diário como saída, não como desaparecimento
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    Then o diário registra 1 alteração em "storage_slots" de "Alex"
    And o diário mostra a saída do slot 0 de "Alex"

  Scenario: a restauração de uma entrega que falhou também fica registrada
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    And a entrega do item falha e o slot é restaurado
    Then o diário registra 2 alterações em "storage_slots" de "Alex"
    And o diário mostra a volta do slot 0 de "Alex"

  # O furo que o diário fecha: a correção parcial sobrescreve `qty`, e sem o
  # ANTES no diário a pilha original de 64 não existiria em lugar nenhum.
  Scenario: a correção parcial guarda a quantidade anterior
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    And a saída do depósito falha e saíram 40 unidades
    Then o diário mostra a quantidade do slot 0 de "Alex" mudando de 64 para 40

  Scenario: depositar zero desfaz o depósito e o diário mostra a saída
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    And a saída do depósito falha e saíram 0 unidades
    Then o diário mostra a saída do slot 0 de "Alex"

  Scenario: o diário de um jogador não recebe linha de outro
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then o diário não tem criação em "storage_slots" de "Bia"

  Scenario: a prateleira é auditada pelo mesmo diário
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    Then o diário registra 1 criação em "shop_shelf" de "Alex"

  # --------------------------------------------------------------- dinheiro

  Scenario: a compra move duas carteiras e o diário mostra as duas
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "DIAMOND" a 50 NDSCoins cada
    When o jogador "Alex" compra 1 unidades de "DIAMOND" de "Bia"
    Then o diário registra uma alteração em "wallets" de "Alex"
    And o diário registra uma alteração em "wallets" de "Bia"
    # A loja da prefeitura saiu: não há mais tesouro municipal movendo dinheiro
    # numa venda entre jogadores. O preço vai inteiro do comprador ao vendedor.
    And o diário não registra nenhuma alteração em "treasury"

  Scenario: o bônus de boas-vindas credita e registra quem recebeu
    When o jogador "Alex" entra no servidor pela primeira vez
    Then o diário registra uma alteração em "wallets" de "Alex"
    And o diário registra 1 criação em "welcome_bonuses" de "Alex"

  Scenario: o interruptor de módulo do admin fica registrado
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Baú virtual"
    Then o diário registra uma alteração em "module_flags"

  # --------------------------------------------------------------- eventos

  # O diário diz que a LINHA mudou; o evento diz o que o jogador FEZ. Os dois
  # existem porque respondem perguntas diferentes: "como estava o baú às 3h" é
  # diário, "quem depositou e quando" é evento.

  Scenario: o depósito publica o evento de item guardado
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then o diário de eventos registra "storage.item_stored" de "Alex"

  Scenario: a retirada publica o evento de item retirado
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    Then o diário de eventos registra "storage.item_withdrawn" de "Alex"

  Scenario: o voto de uma enquete é persistido como evento
    Given a enquete "mayor" tem a opção "Mayor"
    When o jogador "Alex" vota em "Mayor"
    Then o diário de eventos registra "poll.vote_cast" de "Alex"

  Scenario: a compra é persistida como evento
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "DIAMOND" a 50 NDSCoins cada
    When o jogador "Alex" compra 1 unidades de "DIAMOND" de "Bia"
    Then o diário de eventos registra "shop.sale_completed" de "Alex"

  # ------------------------------------------------------------ imutável

  Scenario: o diário não pode ser editado nem apagado
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    And o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    When o banco tenta alterar o diário
    Then a alteração do diário é recusada
    When o banco tenta apagar o diário
    Then a remoção do diário é recusada

  Scenario: o diário de eventos também é imutável
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    And o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    When o banco tenta apagar o diário de eventos
    Then a remoção do diário é recusada
