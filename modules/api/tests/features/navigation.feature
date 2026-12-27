Feature: Fechar e voltar em todas as telas

  Um menu sem saída prende o jogador. Antes disto os botões eram inconsistentes:
  a lista de enquetes não tinha "Fechar", o perfil não tinha "Voltar". A regra
  agora é uma só:

    - "Fechar" existe em todas as telas e fecha o menu.
    - "Voltar" existe em todas as telas menos a home, e sobe UM nível.

  Por que "um nível" e não "para a home": nas telas de topo (enquetes, perfil)
  subir um nível É a home. Nas telas profundas (uma enquete, o detalhamento, o
  painel de enquetes do admin) ir direto para a home apagaria o caminho natural —
  quem está dentro de uma enquete quer voltar à lista de enquetes, não
  recomeçar. De qualquer tela se chega à home clicando em "Voltar" repetidamente.
  A central do admin é raiz como a home: dela se desce, para ela se volta.

  A home não tem "Voltar" porque não existe para onde voltar: um botão que
  recarrega a mesma tela parece defeito.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------------- a home

  Scenario: a home tem "Fechar"
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Fechar"

  Scenario: a home não tem "Voltar", porque não há para onde voltar
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem o item "Voltar"

  Scenario: fechar na home fecha o menu
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Fechar"
    Then a resposta fecha o menu

  # ------------------------------------------------------------- telas de topo

  Scenario: a lista de enquetes tem "Voltar" e "Fechar"
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: voltar da lista de enquetes vai para a home
    When o jogador "Alex" abre o menu "polls"
    And o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "nds"

  Scenario: fechar na lista de enquetes fecha o menu
    When o jogador "Alex" abre o menu "polls"
    And o jogador "Alex" clica no item "Fechar"
    Then a resposta fecha o menu

  Scenario: na tela de Pets do NPC, Voltar fecha o menu
    When o jogador "Alex" abre o menu "pets"
    And o jogador "Alex" clica no item "Voltar"
    Then a resposta fecha o menu

  Scenario: no álbum de Pets aberto pelo /nds, Voltar vai para a home
    When o jogador "Alex" abre o menu "pets:@nds"
    And o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "nds"

  Scenario: o perfil tem "Voltar" e "Fechar"
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: voltar do perfil vai para a home
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Voltar"
    Then o menu aberto é "nds"

  Scenario: fechar no perfil fecha o menu
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Fechar"
    Then a resposta fecha o menu

  # ---------------------------------------------------------- telas profundas

  Scenario: uma enquete aberta tem "Voltar" e "Fechar"
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: voltar de uma enquete vai para a lista, nao para a home
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "polls"

  Scenario: fechar dentro de uma enquete fecha o menu
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Fechar"
    Then a resposta fecha o menu

  Scenario: o detalhamento tem "Voltar" e "Fechar"
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: voltar do detalhamento vai para o perfil, nao para a home
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Voltar"
    Then o menu aberto é "profile"

  # ------------------------------------------------------------ central admin

  Scenario: a central do admin tem "Fechar" e o painel de enquetes tem "Voltar"
    When o jogador "PedroDkk" abre o menu "admin"
    Then o menu aberto tem o item "Fechar"
    And o menu aberto não tem o item "Voltar"
    When o jogador "PedroDkk" abre o menu "admin_polls"
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: voltar do painel de enquetes vai para a central
    When o jogador "PedroDkk" abre o menu "admin_polls"
    And o jogador "PedroDkk" clica no item "Voltar"
    Then o menu aberto é "admin"

  Scenario: o painel de enquetes do admin tem o botao de criar
    When o jogador "PedroDkk" abre o menu "admin_polls"
    Then o menu aberto tem o item "Nova enquete"
