# A eleição de prefeito já tinha votos quando as enquetes subiram.
#
# A transposição é um script do operador (`ops/transpose-elections.sql`). O
# `schema.sql` derruba `elections`/`candidates`/`votes` — mas SÓ quando a cópia
# está completa: todo voto legado tem linha em `poll_votes`. Um DROP cego num
# banco onde o script nunca passou jogaria votos de jogador fora, e é isso que
# os dois primeiros cenários proíbem.
Feature: Transposição da eleição antiga para enquetes
  A votação antiga (`elections` + `candidates` + `votes`) vira uma enquete
  (`polls` + `poll_options` + `poll_votes`). Um voto era por pessoa POR eleição,
  e continua sendo por pessoa POR enquete — a chave muda de nome, a regra não.
  O script não apaga nada: uma execução errada se desfaz apagando a enquete.

  Background:
    Given um servidor de teste com o seed aplicado

  # O boot não pode decidir que os votos são descartáveis.
  Scenario: o boot não apaga a eleição que ainda não foi transposta
    Given um banco antigo com uma eleição de 3 votos
    When o servidor sobe e aplica o seed de novo
    Then o banco antigo ainda tem 3 votos
    And o banco antigo ainda tem 3 candidatos

  # Copiada a eleição inteira, guardar as três tabelas não protege mais nada.
  Scenario: o boot derruba a eleição antiga depois da transposição
    Given um banco antigo com uma eleição de 3 votos com o placar à vista
    When o operador roda o script de transposição
    And o servidor sobe e aplica o seed de novo
    Then a tabela "votes" não existe
    And a enquete transposta mostra "N3f4u" com 2 votos

  # O caso REAL: a eleição de produção escondia o placar (hide_results). O voto
  # tem que chegar na opção certa mesmo com a contagem invisível, então a
  # conferência é na tabela — e o placar continua escondido depois.
  Scenario: o script leva os votos da eleição para a enquete
    Given um banco antigo com uma eleição de 3 votos
    When o operador roda o script de transposição
    Then a enquete transposta tem as 3 opções dos candidatos
    And o voto de "Alex" na enquete transposta é "N3f4u"
    And o voto de "Caio" na enquete transposta é "Ezinim"
    And a enquete transposta esconde os resultados

  # Placar à vista: a contagem sai do render, então este é o cenário que prova
  # que o voto foi para a OPÇÃO certa e não só que existe uma linha.
  Scenario: uma eleição com o placar à vista mostra a contagem na enquete
    Given um banco antigo com uma eleição de 3 votos com o placar à vista
    When o operador roda o script de transposição
    Then a enquete transposta mostra "N3f4u" com 2 votos
    And a enquete transposta mostra "Ezinim" com 1 voto

  # Idempotência: o operador não precisa saber se já rodou. Rodar de novo tem
  # que deixar o mesmo estado, e não 3 votos virados 6.
  Scenario: rodar o script duas vezes não duplica voto
    Given um banco antigo com uma eleição de 3 votos com o placar à vista
    When o operador roda o script de transposição
    And o operador roda o script de transposição de novo
    Then a enquete transposta mostra "N3f4u" com 2 votos
    And a tabela de votos da enquete transposta tem 3 linhas

  # Uma eleição sem voto nenhum não pode virar enquete quebrada (opções sem
  # dono de voto) nem derrubar o script: só copia as opções.
  Scenario: uma eleição sem votos é transposta só com as opções
    Given um banco antigo com uma eleição sem votos
    When o operador roda o script de transposição
    Then a enquete transposta tem as 3 opções dos candidatos
    And a tabela de votos da enquete transposta tem 0 linhas
