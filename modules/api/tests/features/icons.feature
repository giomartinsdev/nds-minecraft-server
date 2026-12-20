Feature: Os ícones do sistema são configuráveis em runtime
  Um admin segura um item na mão, abre o editor (/ndsa › Ícones) e
  clica no ícone que quer trocar. O item da mão vira aquele ícone PARA TODO
  MUNDO, em todas as telas, já no render seguinte — sem restart, sem deploy.
  Mão vazia reseta ao padrão. O que troca é só a CARA do item (material e
  padrões de banner): nome, lore, posição e clique continuam do seed.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------- o acesso

  Scenario: jogador comum não abre o editor
    When o jogador "Alex" abre o menu "admin_icons"
    Then a resposta é 403

  Scenario: jogador comum não muda ícone
    When o jogador "Alex" tenta clicar na chave "icon.back" do menu "admin_icons"
    Then a resposta não é ok
    And a mensagem menciona "permissão"

  Scenario: clicar num id fora do catálogo recusa
    When o jogador "PedroDkk" tenta clicar na chave "icon.nao_existe" do menu "admin_icons"
    Then a resposta não é ok
    And a mensagem menciona "catálogo"

  # ------------------------------------------------------------ o catálogo

  Scenario: o editor lista o catálogo com os padrões de sempre
    When o jogador "PedroDkk" abre o menu "admin_icons"
    Then a resposta é 200
    And o menu aberto tem um item chamado "Voltar"
    And o menu aberto tem um item chamado "Dígito 7"
    And o menu aberto tem um item chamado "Adicionar opção"
    And o menu aberto tem um item chamado "Loja"
    And o ícone "back" usa o material "BLACK_BANNER"
    And o ícone "back" tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    And o ícone "pager.prev" usa o material "BLACK_BANNER"
    And o ícone "pager.prev" tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    And o ícone "pager.next" usa o material "BLACK_BANNER"
    And o ícone "pager.next" tem os padrões "rhombus:white,half_vertical_left:black,border:black"
    And o ícone "digit.7" tem os padrões "stripe_downleft:white,stripe_top:white,border:black"
    And o ícone "main.profile" usa o material "PLAYER_HEAD"
    And o ícone "poll.add" usa o material "WRITABLE_BOOK"
    And nenhum ícone do catálogo brilha

  Scenario: o editor abre pela cara nova do admin
    When o jogador "PedroDkk" abre o menu "ndsa"
    Then o menu aberto tem o item "Ícones"
    When o jogador "PedroDkk" clica no item "Ícones"
    Then o menu aberto é "admin_icons"

  Scenario: o editor abre pelo painel do admin
    When o jogador "PedroDkk" abre o menu "admin"
    Then o menu aberto tem o item "Ícones"
    When o jogador "PedroDkk" clica no item "Ícones"
    Then o menu aberto é "admin_icons"

  # --------------------------------------------------------- aplicar/reset

  Scenario: o admin troca o Voltar por um item da mão
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta é ok
    And a resposta toca o som "entity.player.levelup"
    And o ícone "back" do editor usa o material "GOLD_INGOT" e brilha
    # Vale para TODO jogador, em TODA tela, sem restart:
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa o material "GOLD_INGOT"
    And o item do slot 45 tem os padrões vazios

  Scenario: o admin aplica um banner com padrões
    When o admin "PedroDkk" segura um banner "LIME_BANNER" com os padrões "cross:black,border:lime"
    And o admin "PedroDkk" clica no ícone "close"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "profile"
    Then o item do slot 53 é "Fechar"
    And o item do slot 53 usa o material "LIME_BANNER"
    And o item do slot 53 tem os padrões "cross:black,border:lime"

  Scenario: o ícone do dígito vale nos teclados
    When o admin "PedroDkk" segura um "DIAMOND"
    And o admin "PedroDkk" clica no ícone "digit.7"
    Then a resposta é ok
    When o jogador "Alex" deposita as "1" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    Then o item chamado "7" usa o material "DIAMOND"
    And o item chamado "Confirmar preço" tem os padrões "border:black"

  Scenario: o ícone dos botões da home troca pela chave
    When o admin "PedroDkk" segura um "DIAMOND_SWORD"
    And o admin "PedroDkk" clica no ícone "main.profile"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "nds"
    Then o item do slot 20 é "Meu perfil"
    And o item do slot 20 usa o material "DIAMOND_SWORD"

  Scenario: o ícone do controle de enquete vale para o dono
    When o admin "PedroDkk" segura um "DIAMOND"
    And o admin "PedroDkk" clica no ícone "poll.add"
    Then a resposta é ok
    # Alex é o DONO da enquete "mayor": é ele quem vê a linha de controles.
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o item do slot 46 é "Adicionar opção"
    And o item do slot 46 usa o material "DIAMOND"
    And o item do slot 47 usa o material "LIME_DYE"

  Scenario: o ícone do NDSCoin troca pela chave do seed
    When o admin "PedroDkk" segura um "NETHER_STAR"
    And o admin "PedroDkk" clica no ícone "main.ndscoin"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "nds"
    Then o item do slot 31 é "NDSCoin"
    And o item do slot 31 usa o material "NETHER_STAR"
    # O override do admin é a escolha dele: o modelo do pack não pode continuar
    # desenhando por cima do material novo.
    And o item chamado "NDSCoin" não usa modelo

  Scenario: o ícone do perfil troca pela chave do seed
    When o admin "PedroDkk" segura um "OBSIDIAN"
    And o admin "PedroDkk" clica no ícone "profile.deaths"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "profile"
    Then o item do slot 19 é "Mortes"
    And o item do slot 19 usa o material "OBSIDIAN"

  Scenario: a rota /v1/icons entrega os overrides ao plugin
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta é ok
    When a API responde "GET" em "/v1/icons"
    Then a resposta é 200
    And a rota entrega o override "back" com material "GOLD_INGOT"

  Scenario: a rota /v1/icons vem vazia sem override
    When a API responde "GET" em "/v1/icons"
    Then a resposta é 200
    And a rota não entrega o override "back"

  # ------------------------------------------------------------ a paginação

  Scenario: o catálogo pagina em duas páginas
    # A página é a faixa inteira da tela: 28 ids (sete colunas, quatro linhas).
    # A página 1 fecha nos dois "estender enquete" e a 2 começa na carteira da
    # loja e leva voz, admin e perfil. As provas vão por CHAVE, não por nome — o
    # ícone do catálogo "Página anterior" (pager.prev) e a seta de navegação se
    # chamam igual.
    When o jogador "PedroDkk" abre o menu "admin_icons"
    Then o menu aberto tem a chave "admin_icons.page.next"
    And o menu aberto não tem a chave "admin_icons.page.prev"
    And o menu aberto tem a chave "icon.main.ranks"
    And o menu aberto tem a chave "icon.main.notifications"
    And o menu aberto tem a chave "icon.poll.extend.168h"
    And o menu aberto não tem a chave "icon.main.ndscoin"
    And o menu aberto não tem a chave "icon.voice.leave"
    And o menu aberto não tem a chave "icon.profile.playtime"
    When o jogador "PedroDkk" clica no item "Próxima página"
    Then o menu aberto é "admin_icons:2"
    And o menu aberto tem o item "Tempo jogado"
    And o menu aberto tem o item "Extrato"
    And o menu aberto tem o item "NDSCoin"
    And o menu aberto não tem o item "Dígito 0"
    And o menu aberto tem a chave "admin_icons.page.prev"
    And o menu aberto não tem a chave "admin_icons.page.next"
    And o menu aberto tem a chave "icon.admin.icons"
    And o menu aberto tem a chave "icon.voice.leave"
    And o menu aberto tem a chave "icon.main.voice"
    When o jogador "PedroDkk" clica no item "Página anterior"
    Then o menu aberto tem a chave "icon.digit.0"
    And o menu aberto tem a chave "admin_icons.page.next"

  # ------------------------------------------------------- a trilha (audit)

  Scenario: a lore de um ícone trocado mostra quem aplicou
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta é ok
    # O redraw do clique já vem da trilha: "por PedroDkk em <data>".
    And o lore do ícone "back" do editor menciona "PedroDkk"
    And o lore do ícone "back" do editor menciona "personalizado"
    # E a trilha sobrevive a uma nova abertura, não só ao redraw.
    When o jogador "PedroDkk" abre o menu "admin_icons"
    And o lore do ícone "back" do editor menciona "PedroDkk"

  Scenario: a trilha não marca ícone que nunca saiu do padrão
    When o jogador "PedroDkk" abre o menu "admin_icons"
    And o lore do ícone "close" do editor menciona "padrão do servidor"
    And o lore do ícone "close" do editor não menciona "personalizado"

  # ---------------------------------------------------------- restaurar tudo

  Scenario: Restaurar tudo devolve TODOS os ícones ao padrão
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    And o admin "PedroDkk" segura um "EMERALD"
    And o admin "PedroDkk" clica no ícone "close"
    Then a resposta é ok
    When o jogador "PedroDkk" clica no item "Restaurar tudo"
    Then a resposta é ok
    And a resposta toca o som "entity.item.break"
    And a mensagem menciona "padrão"
    And o ícone "back" do editor usa o material "BLACK_BANNER" e não brilha
    And o ícone "close" do editor usa o material "BLACK_BANNER" e não brilha
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 usa o material "BLACK_BANNER"
    And o item do slot 53 usa o material "BLACK_BANNER"

  Scenario: jogador comum não restaura tudo
    When o jogador "Alex" tenta clicar na chave "admin_icons.reset_all" do menu "admin_icons"
    Then a resposta não é ok
    And a mensagem menciona "permissão"

  # ------------------------------------------------- a navegação é intocável

  # O que um override troca é a CARA do botão. O botão EM SI (nome, lore,
  # posição, clique) vem do seed e não pode sair da tela: nem por material
  # vazio, nem por AIR — que renderiam um slot vazio, com o clique vivo embaixo.

  Scenario: um material que apaga item é recusado na porta
    When o admin "PedroDkk" segura um "AIR"
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta não é ok
    And a mensagem menciona "ícone"
    When a API responde "GET" em "/v1/icons"
    Then a rota não entrega o override "back"
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa o material "BLACK_BANNER"

  Scenario: override sem material escrito direto no banco não apaga o botão
    # A segunda barreira: nem uma linha inserida por fora do editor consegue
    # sumir com um controle — o kernel ignora o override que renderia vazio.
    Given existe um override "back" com o material "" no banco
    And existe um override "close" com o material "AIR" no banco
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa o material "BLACK_BANNER"
    And o item do slot 45 tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    When o jogador "Alex" abre o menu "profile"
    Then o item do slot 53 é "Fechar"
    And o item do slot 53 usa o material "BLACK_BANNER"
    When a API responde "GET" em "/v1/icons"
    Then a rota não entrega o override "back"
    And a rota não entrega o override "close"

  Scenario: mão vazia reseta ao padrão
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    And o admin "PedroDkk" tem a mão vazia
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta é ok
    And a resposta toca o som "entity.item.break"
    And o ícone "back" do editor usa o material "BLACK_BANNER" e não brilha
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 usa o material "BLACK_BANNER"
    And o item do slot 45 tem os padrões "rhombus:white,half_vertical_right:black,border:black"
