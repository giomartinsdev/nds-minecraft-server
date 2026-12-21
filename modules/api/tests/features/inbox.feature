Feature: Caixa de entrada

  As novidades não moram numa tabela de mensagens: cada tipo é DERIVADO da
  tabela que já o registrou — venda (`sales`), compra (o outro lado de
  `sales`), boas-vindas (`welcome_bonuses`), missão (`mission_claims`), resgate
  diário (`daily_claims`), Pix (`pix_transfers`) e enquete encerrada (o relógio).
  O que existe é a marca d'água (`inbox_reads`): o instant da última leitura. A
  home avisa com um sino brilhando enquanto houver novidade — e "marcar como
  lidas" é gesto do jogador, nunca automático ao abrir.

  O mesmo retrato sai em JSON em `GET /v1/inbox`, pronto para um SSE futuro: a
  tela e o feed leem a mesma fonte, então não há uma segunda verdade para
  atualizar quando um tipo novo aparecer.

  Quem NUNCA abriu a caixa não fica no escuro para sempre: sem marca d'água a
  janela é as últimas 4 semanas. Antes disso o sino nunca acendia — a única
  forma de criar a marca era clicar "marcar como lidas" dentro de uma tela que
  não tinha motivo para abrir.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a caixa vazia é um aviso, não um erro
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Tudo em dia"
    And o lore do item "Tudo em dia" menciona "Nada novo"

  Scenario: sem novidade nenhuma a home não avisa
    When o jogador "Alex" abre o menu "nds"
    Then o lore do item "Notificações" não menciona "novidades"

  Scenario: quem nunca abriu a caixa vê a venda das últimas semanas
    Given a venda de "Alex" para "Bia" aconteceu há "3" dias
    When o jogador "Alex" abre o menu "nds"
    Then o lore do item "Notificações" menciona "novidades"
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "DIAMOND"
    And o lore do item "DIAMOND" menciona "Bia comprou"

  Scenario: a janela inicial tem limite
    Given a venda de "Alex" para "Bia" aconteceu há "45" dias
    When o jogador "Alex" abre o menu "nds"
    Then o lore do item "Notificações" não menciona "novidades"
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Tudo em dia"

  Scenario: a venda vira novidade, e "marcar como lidas" limpa o aviso
    # A primeira leitura cria a marca d'água: sem ela, o histórico inteiro
    # nasceria "não lido".
    When o jogador "Alex" abre o menu "inbox"
    And o jogador "Alex" clica no item "Marcar como lidas"
    Then a resposta é ok
    Given o jogador "Alex" anunciou 2 unidades de "DIAMOND" a 50 NDSCoins cada
    And o jogador "Bia" tem 1000 NDSCoins
    And o jogador "Bia" compra 2 unidades de "DIAMOND" de "Alex"
    When o jogador "Alex" abre o menu "nds"
    Then o lore do item "Notificações" menciona "novidades"
    When o jogador "Alex" clica no item "Notificações"
    And o jogador "Alex" clica no item "Caixa de entrada"
    Then o menu aberto é "inbox"
    And o menu aberto tem o item "DIAMOND"
    And o lore do item "DIAMOND" menciona "Bia comprou 2x"
    When o jogador "Alex" clica no item "Marcar como lidas"
    Then a resposta é ok
    And o menu aberto tem o item "Tudo em dia"
    When o jogador "Alex" abre o menu "nds"
    Then o lore do item "Notificações" não menciona "novidades"

  Scenario: a enquete do dono que encerrou também é novidade
    Given a caixa de "Alex" foi lida há "10" minutos
    And uma enquete "prazo" do dono "Alex" encerrou há pouco
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Enquete encerrada"
    And o lore do item "Enquete encerrada" menciona "veja o resultado"
    When o jogador "Alex" clica no item "Enquete encerrada"
    Then a resposta é ok
    And a mensagem menciona "só leitura"

  Scenario: a caixa de entrada não tem dois itens no mesmo slot
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto não tem dois itens no mesmo slot

  # A caixa não é só "venda + enquete": ela deriva TODA notificação das mesmas
  # tabelas do extrato. Cada cenário abaixo é um tipo, com a marca d'água no
  # passado para o evento contar como novidade.
  Scenario: a compra do jogador também é novidade
    Given a caixa de "Alex" foi lida há "10" minutos
    And o jogador "Bia" anunciou 2 unidades de "EMERALD" a 50 NDSCoins cada
    And o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" compra 2 unidades de "EMERALD" de "Bia"
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "EMERALD"
    And o lore do item "EMERALD" menciona "Você comprou 2x"
    And o feed da caixa de "Alex" tem um evento do tipo "buy"

  Scenario: a recompensa de boas-vindas é novidade
    Given a caixa de "Alex" foi lida há "10" minutos
    And a recompensa de boas-vindas de "Alex" pagou "100" NDSC
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Bônus de boas-vindas"
    And o lore do item "Bônus de boas-vindas" menciona "+ 100 NDSC"

  Scenario: a missão cumprida é novidade
    Given a caixa de "Alex" foi lida há "10" minutos
    And a missão "Mate 10 zumbis" de "Alex" pagou "50" NDSC
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Missão cumprida"
    And o lore do item "Missão cumprida" menciona "Mate 10 zumbis"

  Scenario: a missão semanal cumprida também é novidade
    Given a caixa de "Alex" foi lida há "10" minutos
    And a missão semanal "Mate 300 zumbis" de "Alex" pagou "70" NDSC
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Missão semanal cumprida"
    And o lore do item "Missão semanal cumprida" menciona "Mate 300 zumbis"

  Scenario: o resgate diário é novidade
    Given a caixa de "Alex" foi lida há "10" minutos
    And o resgate diário de "Alex" pagou "20" NDSC
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Resgate diário"
    And o lore do item "Resgate diário" menciona "+ 20 NDSC"

  Scenario: o Pix tem os dois lados na caixa
    Given a caixa de "Alex" foi lida há "10" minutos
    And a caixa de "Bia" foi lida há "10" minutos
    And "Bia" fez um Pix de 30 NDSC para "Alex"
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Pix recebido"
    And o lore do item "Pix recebido" menciona "Bia te enviou 30 NDSC"
    When o jogador "Bia" abre o menu "inbox"
    Then o menu aberto tem o item "Pix enviado"
    And o lore do item "Pix enviado" menciona "para Alex"

  Scenario: o feed JSON conta e lista todas as novidades
    Given a caixa de "Alex" foi lida há "10" minutos
    And a recompensa de boas-vindas de "Alex" pagou "100" NDSC
    And a missão "Mate 10 zumbis" de "Alex" pagou "50" NDSC
    And o resgate diário de "Alex" pagou "20" NDSC
    And uma enquete "feed" do dono "Alex" encerrou há pouco
    Then o feed da caixa de "Alex" tem "4" novidades
    And o feed da caixa de "Alex" tem um evento do tipo "welcome"
    And o feed da caixa de "Alex" tem um evento do tipo "mission"
    And o feed da caixa de "Alex" tem um evento do tipo "daily"
    And o feed da caixa de "Alex" tem um evento do tipo "poll"
