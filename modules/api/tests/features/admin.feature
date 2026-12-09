Feature: Central do admin
  O admin entra numa CENTRAL (a screen `admin`, estática): um módulo por botão,
  no molde da home. As enquetes são o módulo `admin_polls` — a lista de TODAS as
  enquetes, igual ao painel antigo, agora uma tela atrás do hub. Clicar numa
  linha abre a enquete em si, com os controles do dono — o admin vale como dono
  dentro dela. Criar enquete usa o mesmo prompt de qualquer jogador. O hub e o
  painel só são acessíveis a quem tem `nascerdosol.admin` — o plugin manda
  `admin: true` no corpo do clique, e a API recusa o resto.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: jogador comum não abre a central
    When o jogador "Alex" abre o menu "admin"
    Then a resposta é 403

  Scenario: jogador comum não abre o painel de enquetes
    When o jogador "Alex" abre o menu "admin_polls"
    Then a resposta é 403

  Scenario: a central leva ao painel de enquetes
    When o jogador "PedroDkk" abre o menu "admin"
    Then a resposta é 200
    And o menu aberto tem o item "Enquetes"
    And o menu aberto tem o item "Ícones"
    When o jogador "PedroDkk" clica no item "Enquetes"
    Then a resposta é ok
    And o menu aberto é "admin_polls"
    And o menu aberto tem o item "Melhor mob do servidor"
    And o menu aberto tem o item "Nova enquete"
    And o item chamado "Nova enquete" usa o modelo "icons/formulario"

  Scenario: clicar numa enquete do painel abre a enquete como dono
    When o jogador "PedroDkk" abre o menu "admin_polls"
    And o jogador "PedroDkk" clica no item "Melhor mob do servidor"
    Then a resposta é ok
    And o menu aberto é "poll:mayor"
    And o menu aberto tem o item "Adicionar opção"

  Scenario: o admin esconde a contagem de dentro da enquete
    Given a enquete "mayor" tem a opção "Zumbi"
    And o jogador "Bia" vota em "Zumbi"
    When o admin "PedroDkk" abre o menu "poll:mayor"
    And o jogador "PedroDkk" clica no item "Contagem visível"
    Then a resposta é ok
    And a mensagem menciona "escondida"
    And o resultado da enquete "mayor" está escondido no banco
    When o jogador "Bia" abre o menu "poll:mayor"
    Then a opção de "Zumbi" não mostra a contagem

  Scenario: a central não tem o botão de corações
    When o jogador "PedroDkk" abre o menu "ndsa"
    Then a resposta é 200
    And o menu aberto não tem o item "Corações"
    And o menu aberto não tem a chave "admin.hearts"

  Scenario: jogador comum não usa o painel
    # O clique num item derivado do painel resolve ANTES do banco, mas o kernel
    # recusa a tela `admin_polls` inteira para quem não é admin — inclusive a
    # chave.
    When o jogador "Alex" tenta clicar na chave "admin_polls.item.mayor" do menu "admin_polls"
    Then a resposta não é ok
    And a mensagem menciona "permissão"

  Scenario: o admin cria uma enquete nova pelo menu
    When o admin "PedroDkk" cria a enquete "&e&lMelhor bloco"
    Then a resposta é ok
    And a resposta toca o som "block.note_block.chime"
    And a mensagem menciona "criada"
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Melhor bloco"

  Scenario: o painel pagina como a lista de enquetes
    Given o admin "PedroDkk" cria "40" enquetes
    When o jogador "PedroDkk" abre o menu "admin_polls"
    Then o menu aberto tem "28" enquetes
    When o jogador "PedroDkk" clica no item "Próxima página"
    Then o menu aberto tem "13" enquetes
    And o menu aberto não tem o item "Próxima página"

  Scenario: o painel lista um item por enquete do banco
    Given uma enquete "syndic" chamada "Melhor bloco do servidor"
    When o jogador "PedroDkk" abre o menu "admin_polls"
    Then a lista de enquetes tem um item por enquete do banco
