Feature: NDSCoin — bônus de entrada, missões diárias e imposto

  A NDSCoin deixou de ser uma diária: o primeiro acesso ao servidor paga um
  bônus único de 100, e o dinheiro do dia passa a vir de cinco missões rotativas
  que o jogador cumpre e resgata na tela raiz `ndscoin`. Toda compra queima 5%
  do valor como imposto, para a economia não inflar.

  O bônus é único por jogador, as missões são as mesmas durante o dia (para
  todos os servidores e réplicas), e o resgate é manual e idempotente.

  Background:
    Given um servidor de teste com o seed aplicado

  # --------------------------------------------------------- primeiro acesso

  Scenario: o primeiro acesso credita exatamente 100 NDSCoins
    When o jogador "Alex" entra no servidor pela primeira vez
    Then a resposta é ok
    And o bônus de "Alex" foi concedido
    And a carteira de "Alex" tem 100 NDSCoins
    And o bônus de "Alex" tem 100 NDSCoins no banco

  Scenario: o bônus é único por jogador
    Given o jogador "Alex" entrou no servidor pela primeira vez
    When o jogador "Alex" entra no servidor pela primeira vez
    Then a resposta é ok
    And o bônus de "Alex" não foi concedido de novo
    And a carteira de "Alex" tem 100 NDSCoins

  Scenario: um jogador antigo recebe o bônus uma vez
    Given o jogador "Alex" tem 250 NDSCoins
    When o jogador "Alex" entra no servidor pela primeira vez
    Then o bônus de "Alex" foi concedido
    And a carteira de "Alex" tem 350 NDSCoins

  Scenario: o bootstrap de dev deixa todo mundo com 100 exatas
    Given o jogador "Alex" tem 1234 NDSCoins
    And o jogador "Bia" tem 7 NDSCoins
    When o bootstrap de dev roda com 100
    Then a carteira de "Alex" tem 100 NDSCoins
    And a carteira de "Bia" tem 100 NDSCoins
    And o jogador "Bia" gasta todos os NDSCoins
    When o bootstrap de dev roda com 100 de novo
    Then a carteira de "Bia" tem 0 NDSCoins

  Scenario: quem já foi semeado no dev não recebe o bônus duas vezes
    Given o jogador "Alex" tem 1234 NDSCoins
    When o bootstrap de dev roda com 100
    And o jogador "Alex" entra no servidor pela primeira vez
    Then o bônus de "Alex" não foi concedido de novo
    And a carteira de "Alex" tem 100 NDSCoins

  # ------------------------------------------------------------- a tela raiz

  Scenario: a home tem a porta do NDSCoin no centro, sem repetir o Pix
    When o jogador "Alex" abre o menu "nds"
    Then o item do slot 31 é "NDSCoin"
    And o item do slot 22 é "Guildas"
    And o menu aberto não tem o item "Pix"
    When o jogador "Alex" clica no item "NDSCoin"
    Then o menu aberto é "ndscoin"

  Scenario: a tela mostra saldo, Pix e cinco missões
    Given o jogador "Alex" tem 100 NDSCoins
    When o jogador "Alex" abre o menu "ndscoin"
    Then o menu aberto tem o item "NDSCoin"
    And o lore do item "NDSCoin" menciona "100 NDSC"
    And o item do slot 22 é "Enviar Pix"
    And o slot 20 está vazio
    And o menu aberto tem o item "Enviar Pix"
    And o menu aberto tem "5" missões diárias
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: o Pix sai da tela do NDSCoin
    When o jogador "Alex" abre o menu "ndscoin"
    And o jogador "Alex" clica no item "Enviar Pix"
    Then o menu aberto é "pix"

  Scenario: a loja não tem mais a carteira nem a diária
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto não tem o item "Pegar NDSCoin"
    And o menu aberto não tem o item "Resgate diário"

  # --------------------------------------------------------------- missões

  Scenario: as cinco missões são as mesmas durante o dia e mudam no dia seguinte
    When o jogador "Alex" abre o menu "ndscoin"
    Then as missões de hoje são cinco e sem repetição
    And as missões de amanhã são diferentes das de hoje

  Scenario: o nerf e a pesca valem do dia seguinte em diante
    # O corte é por DATA: o dia 10 já começou com a tabela antiga e não muda
    # embaixo de quem está jogando. Do dia 11 em diante a rotação é a nova —
    # sem PvP (as missões de matar jogador viraram pesca) e com recompensas
    # de ~40% do valor anterior.
    Then as missões do dia "2026-12-10" pagam no máximo 145 NDSCoins
    And as missões do dia "2026-12-11" não têm missão de PvP
    And as missões do dia "2026-12-11" pagam no máximo 60 NDSCoins

  Scenario: cumprir uma missão credita a recompensa uma vez
    Given o jogador "Alex" abriu o NDSCoin sem progresso
    When o jogador "Alex" cumpre a missão 1
    Then a resposta é ok
    And a carteira de "Alex" tem a recompensa da missão 1
    When o jogador "Alex" cumpre a missão 1 de novo
    Then a resposta não é ok
    And a carteira de "Alex" continua com a recompensa da missão 1

  Scenario: missão incompleta não paga
    Given o jogador "Alex" abriu o NDSCoin sem progresso
    When o jogador "Alex" tenta resgatar a missão 1 sem progresso
    Then a resposta não é ok
    And a mensagem menciona "incompleta"
    And a carteira de "Alex" tem 0 NDSCoins

  Scenario: no dia seguinte as missões resgatadas não voltam marcadas
    Given o jogador "Alex" abriu o NDSCoin sem progresso
    When o jogador "Alex" cumpre a missão 1
    And já é o dia seguinte
    And o jogador "Alex" abre o menu "ndscoin"
    Then o menu aberto não tem nenhuma missão resgatada
    And o menu aberto tem "5" missões diárias

  # ---------------------------------------------------------------- imposto

  Scenario: o imposto de 5% sai do vendedor
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    When o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    Then a carteira de "Alex" tem 0 NDSCoins
    And a carteira de "Bia" tem 95 NDSCoins
    And o total de NDSCoins no servidor é 95

  Scenario: o imposto aparece no extrato do vendedor
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    And o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    When o jogador "Bia" abre o menu "ledger"
    Then o menu aberto tem o item "Imposto da venda"
    And o lore do item "Imposto da venda" menciona "5 NDSC"
    And o lore do item "gunpowder" menciona "95 NDSC"

  Scenario: o estorno devolve o imposto ao comprador
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    And o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    And a venda é estornada porque a entrega falhou
    Then a carteira de "Alex" tem 100 NDSCoins
    And a carteira de "Bia" tem 0 NDSCoins
    And o total de NDSCoins no servidor é 100

  # ---------------------------------------------------------------- extrato

  Scenario: o bônus e a missão aparecem no extrato
    Given o jogador "Alex" entrou no servidor pela primeira vez
    And o jogador "Alex" abriu o NDSCoin sem progresso
    And o jogador "Alex" cumpre a missão 1
    When o jogador "Alex" abre o menu "ledger"
    Then o menu aberto tem o item "Bônus de boas-vindas"
    And o lore do item "Bônus de boas-vindas" menciona "100 NDSC"
    And o menu aberto tem o item "Missão cumprida"
