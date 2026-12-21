Feature: Extrato da carteira

  O extrato é uma leitura pura das tabelas que guardam o dinheiro: `sales` (os
  dois lados da compra e o imposto), `welcome_bonuses` e `mission_claims`. Zero
  cópia, zero cron — o extrato não pode discordar do saldo, porque não tem
  opinião própria. Estornado não some: aparece marcado, para o histórico não
  mentir.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: o extrato vazio é um aviso
    When o jogador "Alex" abre o menu "ledger"
    Then o menu aberto tem o item "Carteira parada"
    And o lore do item "Carteira parada" menciona "missão"

  Scenario: o perfil leva ao extrato, e o extrato volta ao perfil
    When o jogador "Alex" abre o menu "profile" com as estatísticas
    And o jogador "Alex" clica no item "Extrato"
    Then o menu aberto é "ledger"
    And o menu aberto tem o item "Voltar"
    When o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "profile"

  Scenario: compra, bônus e imposto aparecem, cada um no seu lado
    Given o jogador "Alex" entrou no servidor pela primeira vez
    And o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Bia" anunciou 2 unidades de "DIAMOND" a 50 NDSCoins cada
    And o jogador "Alex" compra 2 unidades de "DIAMOND" de "Bia"
    When o jogador "Alex" abre o menu "ledger"
    Then o menu aberto tem o item "DIAMOND"
    And o lore do item "DIAMOND" menciona "Compra"
    And o lore do item "DIAMOND" menciona "De: Bia"
    And o menu aberto tem o item "Bônus de boas-vindas"
    And o lore do item "Bônus de boas-vindas" menciona "100 NDSC"
    # A MESMA compra, do lado de quem vendeu: 100 de venda, 5 de imposto.
    When o jogador "Bia" abre o menu "ledger"
    Then o lore do item "DIAMOND" menciona "Venda"
    And o lore do item "DIAMOND" menciona "Para: Alex"
    And o lore do item "DIAMOND" menciona "95 NDSC"
    And o menu aberto tem o item "Imposto da venda"
    And o lore do item "Imposto da venda" menciona "5 NDSC"

  Scenario: a venda estornada aparece marcada, não desaparece
    Given o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "DIAMOND" a 50 NDSCoins cada
    And o jogador "Alex" compra 1 unidades de "DIAMOND" de "Bia"
    And a venda é estornada porque a entrega falhou
    When o jogador "Alex" abre o menu "ledger"
    Then o lore do item "DIAMOND" menciona "Estornado"
    When o jogador "Bia" abre o menu "ledger"
    Then o lore do item "DIAMOND" menciona "Estornado"

  Scenario: o extrato pagina como o Forbes
    Given o extrato de "Alex" tem "40" vendas antigas
    When o jogador "Alex" abre o menu "ledger"
    Then o menu aberto tem "28" linhas do extrato
    And o menu aberto tem a chave "ledger.page.next"
    And o menu aberto não tem a chave "ledger.page.prev"
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto é "ledger:2"
    And o menu aberto tem "12" linhas do extrato
    And o menu aberto tem a chave "ledger.page.prev"
    And o menu aberto não tem a chave "ledger.page.next"

  Scenario: a missão semanal paga aparece no extrato
    Given a missão semanal "Mate 300 zumbis" de "Alex" pagou "70" NDSC
    When o jogador "Alex" abre o menu "ledger"
    Then o menu aberto tem o item "Missão cumprida"
    And o lore do item "Missão cumprida" menciona "70 NDSC"
    And o lore do item "Missão cumprida" menciona "Mate 300 zumbis"

  Scenario: clicar numa linha do extrato não faz nada além de ler
    Given o jogador "Alex" entrou no servidor pela primeira vez
    When o jogador "Alex" abre o menu "ledger"
    And o jogador "Alex" clica no item "Bônus de boas-vindas"
    Then a resposta é ok
    And a mensagem menciona "só leitura"
