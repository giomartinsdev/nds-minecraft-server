Feature: O menu v2 é a mesma tela servida em outra superfície
  O /nds não inventa uma segunda fonte de verdade: ele lê `nds`/`ndsa`
  das mesmas tabelas do menu de baú e devolve o clique no mesmo /v1/click. O
  plugin só troca a superfície (formulário no Bedrock, diálogo no Java).

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a porta do jogador tem os seis módulos do v2
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o menu aberto é "nds"
    And o menu aberto tem o item "Placar"
    And o menu aberto tem o item "Meu Perfil"
    And o menu aberto tem o item "Enquetes"
    And o menu aberto tem o item "Loja"
    And o menu aberto tem o item "Baú Virtual"

  Scenario: Rankings abre o placar que já existe
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Placar"
    Then a resposta é ok
    And o menu aberto é "ranks"

  Scenario: Loja abre o submenu com "Minha Loja" e "Demais Lojas"
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Loja"
    Then a resposta é ok
    And o menu aberto é "nds_shop"
    And o menu aberto tem o item "Minha Loja"
    And o menu aberto tem o item "Demais Lojas"

  Scenario: a central do admin v2 tem os três controles pedidos
    When o admin "PedroDkk" abre o menu "ndsa"
    Then a resposta é 200
    And o menu aberto é "ndsa"
    And o menu aberto tem o item "Módulos ativos"
    And o menu aberto tem o item "Enquetes"
    # O módulo `hearts` nasce desligado: a linha existe no banco, mas o kernel
    # esconde a chave — e o v2 usa a MESMA chave do v1.
    And o menu aberto não tem a chave "admin.hearts"

  # O portão do /ndsa está no Paper, mas a API não confia nisso: o cliente
  # pode pedir a tela direto. Fechar aqui é o que torna o painel de staff staff.
  Scenario: a porta do admin v2 não abre para jogador comum
    When o jogador "Alex" abre o menu "ndsa"
    Then a resposta é 403

  # Sem o módulo `hearts` ligado, a linha some do render — a chave continua no
  # banco e o plugin continua interceptando `main.hearts` quando ele liga.
  Scenario: o coração do v2 é a mesma chave local do v1
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o menu aberto não tem a chave "main.hearts"
