# Observabilidade da API — o que aconteceu quando o jogador clicou
#
# A API não registrava NADA: nenhuma linha por requisição, nenhum contador. Um
# menu que não abria deixava como único rastro a ausência de resposta — sem
# status, sem rota, sem duração, sem jogador. Este arquivo cobre o mínimo para
# responder "quem está chamando o quê, e com que resultado".
#
# O teste roda contra o router REAL, com Postgres real (testcontainers): o que se
# prova é o efeito no handler HTTP, não uma função de formatação isolada.

Feature: A API expõe o que foi chamado

  Background:
    Given um servidor de teste com o seed aplicado

  # O painel do Grafana lê `/metrics` pelo Service, dentro do cluster. Sem esta
  # rota, "requisições por rota" só existiria inventando número.
  Scenario: as rotas chamadas aparecem em /metrics
    When o jogador "Alex" abre o menu "nds"
    And eu leio as métricas da API
    Then as métricas têm a rota "GET /v1/screens/{id}" com pelo menos 1 requisição

  Scenario: o clique é contado separado do GET
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Enquetes"
    And eu leio as métricas da API
    Then as métricas têm a rota "GET /v1/screens/{id}" com pelo menos 1 requisição
    And as métricas têm a rota "POST /v1/click" com pelo menos 1 requisição

  # O código de status é o que separa "o menu abriu" de "o jogador tomou 401".
  # Um contador só por rota mostraria as duas coisas iguais.
  Scenario: a resposta de erro é contada pelo status
    When eu chamo a API sem a chave
    And eu leio as métricas da API
    Then as métricas têm a rota "GET /v1/screens/{id}" com status "401"

  # `healthz` não pode poluir o painel: o kubelet chama isso a cada 15s, para
  # sempre, e a linha de menu sumiria na escala.
  Scenario: healthz não entra na contagem de rotas
    When eu chamo o healthz
    And eu leio as métricas da API
    Then as métricas não têm a rota "/healthz"

  # O log é o que sobrevive depois que o pod reinicia: o contador volta a zero,
  # a linha do log não. Sem isso, um erro de ontem é invisível.
  Scenario: toda requisição vira uma linha de log
    When o jogador "Alex" abre o menu "nds"
    Then há uma linha de log da requisição com método "GET" e status 200

  # O UUID do jogador é dado pessoal e não serve para operar: o log guarda o
  # caminho da rota, não a query. A chave da API também nunca aparece — um log
  # com a chave é a chave vazada.
  Scenario: o log não guarda a query nem a chave
    When o jogador "Alex" abre o menu "nds"
    Then o log da requisição não contém a chave da API
    And o log da requisição não contém o uuid do jogador
