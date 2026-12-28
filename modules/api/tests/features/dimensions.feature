Feature: Preços e duração dos ingressos de dimensão no /ndsa
  O painel de dimensões é uma tela derivada do `/ndsa`: preço e duração de
  Nether e The End moram em `server_settings` (`ndsdimensions.*`), as mesmas
  linhas que `GET /v1/nds-dimensions/config` entrega ao plugin. O admin edita
  por prompt; número fora da faixa é recusado antes de qualquer escrita.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: jogador comum não abre o painel de dimensões
    When o jogador "Alex" abre o menu "admin_dimensions"
    Then a resposta é 403

  Scenario: a central do admin leva ao painel de dimensões
    When o jogador "PedroDkk" abre o menu "ndsa"
    Then a resposta é 200
    And o menu aberto tem o item "Dimensões"
    When o jogador "PedroDkk" clica no item "Dimensões"
    Then a resposta é ok
    And o menu aberto é "admin_dimensions"
    And o menu aberto tem o item "Preço do Nether"
    And o menu aberto tem o item "Preço do The End"
    And o menu aberto tem o item "Duração do Nether"
    And o menu aberto tem o item "Duração do The End"
    And o lore do item "Preço do Nether" menciona "9999 NDSCoins"
    And o lore do item "Duração do Nether" menciona "1800s"

  Scenario: o admin muda o preço do Nether pelo painel
    When o jogador "PedroDkk" abre o menu "admin_dimensions"
    And o jogador "PedroDkk" clica no item "Preço do Nether"
    Then a resposta é ok
    And a resposta pede um texto no chat
    And a pergunta espera o texto "9999"
    When o jogador "PedroDkk" digita "1234" na pergunta "dimensions_edit:price.nether"
    Then a resposta é ok
    And a mensagem menciona "Preço do Nether agora é 1234 NDSCoins"
    And o lore do item "Preço do Nether" menciona "1234 NDSCoins"
    And a API de dimensões anuncia o preço de "nether" como "1234"
    And a API de dimensões anuncia o preço de "end" como "9999"

  Scenario: o admin muda a duração do The End pelo painel
    When o jogador "PedroDkk" abre o menu "admin_dimensions"
    And o jogador "PedroDkk" clica no item "Duração do The End"
    Then a resposta é ok
    And a pergunta espera o texto "1800"
    When o jogador "PedroDkk" digita "600" na pergunta "dimensions_edit:duration-seconds.end"
    Then a resposta é ok
    And o lore do item "Duração do The End" menciona "600s"
    And a API de dimensões anuncia a duração de "end" como "600"
    And a API de dimensões anuncia a duração de "nether" como "1800"

  Scenario: valor fora da faixa é recusado sem gravar
    When o jogador "PedroDkk" abre o menu "admin_dimensions"
    And o jogador "PedroDkk" clica no item "Preço do The End"
    Then a resposta é ok
    When o jogador "PedroDkk" digita "-1" na pergunta "dimensions_edit:price.end"
    Then a resposta não é ok
    And a mensagem menciona "Valor inválido"
    And o lore do item "Preço do The End" menciona "9999 NDSCoins"
    And a API de dimensões anuncia o preço de "end" como "9999"

  Scenario: duração zero é recusada sem gravar
    When o jogador "PedroDkk" abre o menu "admin_dimensions"
    And o jogador "PedroDkk" clica no item "Duração do Nether"
    Then a resposta é ok
    When o jogador "PedroDkk" digita "0" na pergunta "dimensions_edit:duration-seconds.nether"
    Then a resposta não é ok
    And a mensagem menciona "Valor inválido"
    And a API de dimensões anuncia a duração de "nether" como "1800"
