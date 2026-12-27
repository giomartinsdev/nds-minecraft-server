Feature: Uma grade só em todas as telas

  O jogador não deveria precisar reaprender onde ficam os botões. Antes disto o
  servidor tinha duas grades: as telas novas (loja, baú, prateleira, tela de preço,
  Forbes, admin, perfil detalhado) com 54 slots, e as antigas (home, enquetes,
  perfil, voz) com 27. "Voltar" e "Fechar" mudavam de lugar de uma tela para a
  outra, e o mesmo menu abria mais alto ou mais baixo conforme a aba.

  A regra agora é uma só, e vale para TODA tela:

    - a tela tem 54 slots (6 linhas de 9), o formato de um baú grande;
    - o conteúdo mora nas linhas do meio, uma faixa contínua começando no slot 9;
    - "Voltar" fica no slot 45, "Fechar" no slot 53, iguais em todas as telas;
    - "Menu principal" fica no slot 49 — só onde o "Voltar" não vai já para a
      home (do detalhe do perfil e do Forbes); na enquete aberta o atalho saiu:
      "Voltar" já cobre o caminho em dois cliques (enquete → lista → home);
    - as listas longas paginam: "‹" no slot 51 e "›" no slot 52, e fora delas
      esses slots são vidro; as setas usam o mesmo banner do Voltar (espelhado
      para a próxima página) em TODA lista, inclusive na loja;
    - nenhum slot é desenhado duas vezes (o plugin desenha um mapa por slot: o
      segundo item apagaria o primeiro em silêncio).

  As telas de 27 slots não foram "migradas por estética": elas são o menu que o
  jogador mais abre, e eram justamente onde o "Fechar" da home (slot 26) não
  ficava onde o "Fechar" da loja (slot 53) fica.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------------- a home

  Scenario: a home usa a grade de 54 slots
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem 54 slots
    And o menu aberto tem o título "&6☀ &e&lNascer do Sol &8› &fMenu"

  Scenario: na home, Fechar está no canto de sempre
    When o jogador "Alex" abre o menu "nds"
    Then o item do slot 53 é "Fechar"
    And o item do slot 53 usa um banner de controle
    And a home não tem "Voltar", porque não há para onde voltar

  Scenario: os controles de navegação usam materiais de banner
    When o jogador "Alex" abre o menu "profile"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa um banner de controle
    And o item do slot 45 tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    And o item do slot 53 é "Fechar"
    And o item do slot 53 usa um banner de controle
    And o item do slot 53 tem os padrões "cross:red,border:black"

  Scenario: o seed retoma os controles de um banco velho
    # Um banco semeado antes dos banners guarda Voltar = ARROW e Fechar =
    # BARRIER nos MESMOS slots e chaves de hoje. O ON CONFLICT DO NOTHING não
    # substitui uma linha que já existe: sem o resgate do seed, a flecha e a
    # barreira sobrevivem a todo restart (foi o que apareceu no dev).
    Given um banco antigo com Voltar de "ARROW" e Fechar de "BARRIER" nos slots de sempre
    When o servidor sobe e aplica o seed de novo
    And o jogador "Alex" abre o menu "profile"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa o material "BLACK_BANNER"
    And o item do slot 45 tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa o material "BLACK_BANNER"
    When o jogador "Alex" abre o menu "shop"
    Then o item do slot 53 é "Fechar"
    And o item do slot 53 usa o material "BLACK_BANNER"
    And o item do slot 53 tem os padrões "cross:red,border:black"

  Scenario: o seed devolve a caixa de entrada de um banco velho
    # Num banco JÁ semeado as telas `notifications` e `admin_notices` existiam
    # quando o preenchimento genérico de vidro rodou: o vidro ocupou os slots
    # livres ANTES do INSERT das linhas fixas, e o `ON CONFLICT DO NOTHING`
    # descartou a linha de verdade em silêncio. Num banco novo as telas só
    # nascem depois do vidro — por isso a suíte passava e a produção perdeu a
    # caixa de entrada (slot 8) e o Voltar/Fechar das notificações.
    Given um banco antigo só com o vidro das notificações
    When o servidor sobe e aplica o seed de novo
    And o jogador "Alex" abre o menu "notifications"
    Then o item do slot 4 é "Notificações"
    And o item do slot 8 é "Caixa de entrada"
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"

  Scenario: o controle sem padrão continua compatível
    When o jogador "Alex" abre o menu "nds"
    Then o item chamado "Enquetes" tem os padrões vazios

  Scenario: a tela de preço usa os mesmos cantos e banners de controle
    # Não há mais teclado numérico: a tela de preço escolhe o modo e o valor
    # vem do prompt. Os controles continuam nos cantos de sempre.
    When o jogador "Alex" deposita as "1" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    Then o menu aberto é a tela "shop_price"
    And o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"
    And o menu aberto não tem o item "Confirmar preço"
    And o menu aberto não tem o item "1"
    And o item do slot 45 é "Voltar"
    And o item do slot 45 usa um banner de controle
    And o item do slot 45 tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    And o item do slot 47 é "Tirar da prateleira"
    And o item do slot 53 é "Fechar"
    And o item do slot 53 usa um banner de controle
    And o item do slot 53 tem os padrões "cross:red,border:black"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a home não perde nenhum botão na grade maior
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Meu perfil"
    And o menu aberto tem o item "Enquetes"
    And o menu aberto tem o item "Voice Mobile"
    # O admin também saiu: ele mora em /ndsa, não na home do jogador.
    And o menu aberto não tem o item "Painel do admin"
    And o menu aberto tem o item "Loja"
    And o menu aberto tem o item "Baú virtual"
    And o menu aberto não tem o item "Profissões"
    And o menu aberto não tem o item "Guildas"
    And o menu aberto tem o item "Pets"
    And o menu aberto tem o item "Placar"
    And o menu aberto tem o item "Notificações"
    # "Minha loja" saiu da home: a prateleira própria fica dentro da Loja.
    And o menu aberto não tem o item "Minha loja"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a home fica nas fileiras 3 e 4, com o Voice Mobile centralizado abaixo
    # Duas fileiras de ícones, ambas centradas na coluna do meio: em cima a
    # conta (perfil, placar, corações) nos slots 21,22,23; embaixo o servidor
    # (enquetes, loja, NDSCoin, baú, notificações) nos slots 29..33. Guildas e
    # profissões moram nas cabanas, fora do /nds. A caixa de entrada mora
    # DENTRO das notificações: um sino só. O Voice Mobile ocupa o slot 40 e
    # Pets fica ao lado, no 41, como porta de gerenciamento (a loja fica no
    # aldeão do spawn). As colunas 1, 2, 8, 9 e as fileiras 1 e 2 ficam em
    # branco para o menu respirar como uma página.
    Given o módulo "hearts" está ligado
    When o jogador "Alex" abre o menu "nds"
    Then o slot 20 está vazio
    And o item do slot 21 é "Meu Perfil"
    And o item do slot 22 é "Placar"
    And o item do slot 23 é "Corações"
    And o slot 24 está vazio
    And o item do slot 29 é "Enquetes"
    And o item do slot 30 é "Loja"
    And o item do slot 31 é "NDSCoin"
    And o item do slot 32 é "Baú Virtual"
    And o item do slot 33 é "Notificações"
    And o item do slot 40 é "Voice Mobile"
    And o item do slot 41 é "Pets"
    And o slot 25 está vazio
    And o slot 18 está vazio
    And o slot 19 está vazio
    And o slot 26 está vazio

  Scenario: a porta de Pets num banco antigo é reescrita para o álbum do /nds
    Given um banco antigo com a porta de Pets no slot 41
    When o servidor sobe e aplica o seed de novo
    And o jogador "Alex" abre o menu "nds"
    Then o item do slot 41 é "Pets"
    When o jogador "Alex" clica no item "Pets"
    Then o menu aberto é "pets:@nds"

  Scenario: um banco antigo com a home espalhada adota a grade nova
    # O dev já estava semeado com as nove portas no layout antigo. O seed roda
    # em todo boot: o DELETE por chave/slot errado move as linhas sem apagar
    # quem já está na coluna certa.
    Given o módulo "hearts" está ligado
    And um banco antigo com a home espalhada e o atalho "Minha loja"
    When o servidor sobe e aplica o seed de novo
    And o jogador "Alex" abre o menu "nds"
    Then o item do slot 21 é "Meu Perfil"
    And o item do slot 22 é "Placar"
    And o item do slot 23 é "Corações"
    And o item do slot 33 é "Notificações"
    And o item do slot 30 é "Loja"
    And o item do slot 31 é "NDSCoin"
    And o slot 25 está vazio
    And o menu aberto não tem o item "Minha loja"
    And o menu aberto não tem o item "Caixa de entrada"
    And o menu aberto não tem dois itens no mesmo slot

  # ------------------------------------------------------------ home canary

  Scenario: a home canary usa a grade 3x3 de cards
    Given o módulo "hearts" está ligado
    When o jogador "Alex" abre o menu "nds_canary"
    Then o menu aberto tem 54 slots
    And o menu aberto tem o título "&6☀ &e&lNascer do Sol &8› &fMenu"
    And o item do slot 1 é "Perfil"
    And o item do slot 4 é "Placar"
    And o item do slot 7 é "Corações"
    And o item do slot 19 é "Loja"
    And o item do slot 22 é "Coins"
    And o item do slot 25 é "Baú Virtual"
    And o item do slot 37 é "Notificações"
    And o item do slot 40 é "VoiceMobile"
    And o item do slot 43 é "Pets"
    And o slot 0 está vazio
    And o slot 20 está vazio
    And o slot 53 está vazio
    And a home não tem "Voltar", porque não há para onde voltar
    And a home não tem "Fechar"
    # Guildas, Profissões, Enquetes e Fechar não estão na imagem da home.
    And o menu aberto não tem o item "Guildas"
    And o menu aberto não tem o item "Profissões"
    And o menu aberto não tem o item "Enquetes"
    And o menu aberto não tem o item "Fechar"
    And o menu aberto não tem o item "Painel do admin"
    And o menu aberto não tem o item "Minha loja"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: os ícones novos da home canary existem no resource pack
    When o jogador "Alex" abre o menu "nds_canary"
    Then o item chamado "Perfil" usa o modelo "icons/perfil"
    And o item chamado "Baú Virtual" usa o modelo "icons/bau_virtual"
    And o item chamado "Notificações" usa o modelo "icons/notificacoes"
    And o item chamado "VoiceMobile" usa o modelo "icons/voice"
    And o item chamado "Pets" usa o modelo "icons/pets"
    And o modelo "icons/perfil" existe no resource pack
    And o modelo "icons/bau_virtual" existe no resource pack
    And o modelo "icons/notificacoes" existe no resource pack
    And o modelo "icons/voice" existe no resource pack
    And o modelo "icons/pets" existe no resource pack

  Scenario: a home oficial não mudou enquanto o canary é testado
    When o jogador "Alex" abre o menu "nds"
    Then o item do slot 21 é "Meu Perfil"
    And o item do slot 31 é "NDSCoin"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem o item "VoiceMobile"

  # ---------------------------------------------------------------- enquetes

  Scenario: a lista de enquetes usa a grade de 54 slots
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem 54 slots
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a lista de enquetes continua listando as enquetes do banco
    Given uma enquete "prefeito" chamada "Melhor bloco do servidor"
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Melhor bloco do servidor"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a enquete aberta usa a grade de 54 slots
    Given a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o menu aberto tem 54 slots
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    # A Nether Star do "Menu principal" saiu: Voltar já cobre o caminho
    # (enquete -> lista -> home). O slot 49, que sobrava vidro, é agora o
    # "Apagar enquete" — a fileira do dono vai de 46 a 50.
    And o slot 49 não tem "Menu principal"
    And o item do slot 49 não é vidro
    And o menu aberto não tem dois itens no mesmo slot

  # ----------------------------------------------------------------- perfil

  Scenario: o perfil usa a grade de 54 slots
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o menu aberto tem 54 slots
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: o perfil continua mostrando as seis categorias, sem cabeça
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o menu aberto tem o item "Tempo jogado"
    And o menu aberto tem o item "Mobs mortos"
    And o menu aberto tem o item "Blocos minerados"
    And o menu aberto tem o item "Itens usados"
    And o menu aberto tem o item "Mortes"
    And o menu aberto tem o item "Distância andada"
    And o menu aberto tem o item "Extrato"
    And o perfil não tem cabeça

  Scenario: o detalhe do perfil volta ao perfil e tem atalho para a home
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos"
    Then o item do slot 45 é "Voltar"
    And o item do slot 49 é "Menu principal"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot
    When o jogador "TaldoJovis" clica no item "Menu principal"
    Then o menu aberto é "nds"

  # -------------------------------------------------------------------- voz

  Scenario: a tela de voz usa a grade de 54 slots
    When o jogador "Alex" abre a tela de voz com sessão ativa
    Then o menu aberto tem 54 slots
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a lista de grupos de voz usa a grade de 54 slots
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then o menu aberto tem 54 slots
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a lista de grupos continua listando os grupos abertos
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then o menu aberto tem o item "Sala do café"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: o detalhe de um grupo usa a grade de 54 slots
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala do café"
    Then o menu aberto tem 54 slots
    And o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot
    And o menu aberto tem o item "Juntar-se"

  # ------------------------------------------------------- as telas já grandes

  # As telas que já eram 54 não podem regredir: o cenário existe para que uma
  # mudança no seed não encolha a loja ou o baú sem ninguém notar.

  Scenario: a loja, o baú e o Forbes continuam na grade de 54
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem 54 slots
    When o jogador "Alex" abre o menu "storage"
    Then o menu aberto tem 54 slots
    When o jogador "Alex" abre o menu "forbes"
    Then o menu aberto tem 54 slots

  # ------------------------------------------------------------ breadcrumb

  # O título diz onde o jogador está DENTRO da seção: uma enquete aberta é
  # "Enquete › Enquetes", o Forbes é "Forbes › Placar". Sem isso, dois níveis com
  # o mesmo nome de tela parecem a mesma tela aberta duas vezes.

  Scenario: uma enquete aberta mostra a seção no título
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o menu aberto tem o título "&e&lEnquete &8› &e&lEnquetes"

  Scenario: o Forbes mostra a seção no título
    When o jogador "Alex" abre o menu "forbes"
    Then o menu aberto tem o título "&6&lForbes &8› &6&lPlacar"

  Scenario: o detalhe do perfil mostra a seção no título
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos"
    Then o menu aberto tem o título "&c&lMobs mortos &8› &f&lMeu perfil"

  # ------------------------------------------------- a faixa de sete colunas

  # Nove itens por linha encostam nas duas bordas, e uma lista cujo último item
  # cai sozinho na coluna 1 lê como torta. A faixa é SETE colunas, centrada na
  # linha: colunas 1..7 (slots 10..16 numa tela de 54), com vidro em cada ponta.

  Scenario: uma lista cheia desenha sete colunas por linha
    Given o admin "PedroDkk" cria "28" enquetes
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 9 é vidro
    And o item do slot 10 não é vidro
    And o item do slot 16 não é vidro
    And o item do slot 17 é vidro
    And o menu aberto não tem dois itens no mesmo slot

  # Oito itens viram 4+4, não 7+1: a última linha é centrada na própria linha em
  # vez de começar na coluna 1.
  Scenario: a última linha de uma lista curta é centrada
    When o jogador "Alex" abre o menu "profile"
    Then o item do slot 10 não é vidro
    And o item do slot 16 não é vidro
    And o item do slot 17 é vidro
    And o item do slot 19 não é vidro
    And o item do slot 25 não é vidro
    And o item do slot 26 é vidro
    And o menu aberto não tem dois itens no mesmo slot

  # A prova que faltava: os testes acima conferem CONTAGEM e ORDEM, que passam
  # com o bloco inteiro uma coluna fora do lugar. O vidro da esquerda tem que
  # ser <= o da direita, ou a lista lê torta — foi o que aconteceu com quatro
  # itens (3 vidros à esquerda, 2 à direita).
  Scenario: toda linha de lista fica centrada na linha
    Given o admin "PedroDkk" cria "8" enquetes
    When o jogador "Alex" abre o menu "polls"
    Then a linha 1 da lista está centrada
    And a linha 2 da lista está centrada
    When o jogador "Alex" abre o menu "profile"
    Then a linha 1 da lista está centrada
    And a linha 2 da lista está centrada
    When o jogador "Alex" abre o menu "ranks"
    Then a linha 1 da lista está centrada
    And a linha 2 da lista está centrada
    When o admin "PedroDkk" abre o menu "admin"
    Then a linha 1 da lista está centrada

  # Centrado não basta: quatro itens apertados em 2..5 deixam dois vidros de
  # cada lado e o bloco lê espremido no meio. A faixa tem que ser ocupada — um
  # vidro em cada ponta e os itens espalhados entre eles (1, 3, 5, 7).
  # --------------------------------------------------------------- paginação

  # Uma lista maior que a faixa de conteúdo (36 slots, 9..44) não some: a página
  # 1 mostra os 36 primeiros e "›" leva à página seguinte. Fora da paginação, os
  # slots 51/52 são vidro — seta que não leva a lugar nenhum é mentira.

  Scenario: uma lista dentro da faixa não tem setas de página
    Given uma enquete "prefeito" chamada "Melhor bloco do servidor"
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Melhor bloco do servidor"
    And o menu aberto não tem o item "Próxima página"

  Scenario: uma lista maior que a faixa pagina
    Given o admin "PedroDkk" cria "40" enquetes
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem "28" enquetes
    And o item do slot 52 é "Próxima página"
    And o item do slot 52 usa um banner de controle
    And o item do slot 52 tem os padrões "rhombus:white,half_vertical_left:black,border:black"
    And o item chamado "Próxima página" usa o modelo "icons/avancar"
    And o modelo "icons/avancar" existe no resource pack
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto tem o título "&e&lEnquetes"
    And o menu aberto tem "13" enquetes
    And o menu aberto não tem o item "Próxima página"
    And o item do slot 51 é "Página anterior"
    And o item do slot 51 usa um banner de controle
    And o item do slot 51 tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    And o item chamado "Página anterior" usa o modelo "icons/voltar"
    And o modelo "icons/voltar" existe no resource pack

  Scenario: a página 2 volta para a 1
    Given o admin "PedroDkk" cria "40" enquetes
    When o jogador "Alex" abre o menu "polls:2"
    Then o menu aberto tem "13" enquetes
    When o jogador "Alex" clica no item "Página anterior"
    Then o menu aberto tem "28" enquetes

  Scenario: uma página que não existe cai na última página real
    Given uma enquete "prefeito" chamada "Melhor bloco do servidor"
    When o jogador "Alex" abre o menu "polls:9"
    Then o menu aberto tem "2" enquetes
    And o menu aberto não tem o item "Próxima página"

  Scenario: o Forbes pagina como as enquetes
    Given "40" jogadores têm NDSCoins
    When o jogador "Alex" abre o menu "forbes"
    Then o menu aberto tem "28" carteiras
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto tem "12" carteiras
    And o menu aberto não tem o item "Próxima página"

  # A loja perdeu a fileira de controles do meio: a barra inteira desceu para
  # 45..53, então a faixa da lista é 9..44: 36 itens por página.
  Scenario: o mercado pagina como as enquetes
    Given "40" jogadores têm um anúncio de item diferente cada
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem "36" grupos
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto tem "4" grupos
    And o menu aberto não tem o item "Próxima página"

  Scenario: os anúncios de uma loja pagina
    Given a loja de "Alex" tem "40" anúncios
    When o jogador "Alex" abre a loja de "Alex"
    Then o menu aberto tem "36" anúncios
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto tem "4" anúncios
    And o menu aberto não tem o item "Próxima página"

  # ------------------------------------------- a migração de um banco que já existe

  # O seed roda em TODO boot, contra um banco que já tem dados. Um `ON CONFLICT DO
  # NOTHING` faria o seed "aplicar" e o banco continuar com a geometria velha para
  # sempre: verde no CI, 27 slots no jogo. Este cenário monta o banco de ANTES (home
  # com 27 e "Fechar" no 26) e prova que o seed o move — é o caminho que vai rodar
  # no servidor com os mundos de jogadores de verdade.

  # O vidro escrito à mão do seed ANTIGO cai justamente em 21..24, que é onde as
  # quatro cartas de baixo do perfil foram morar quando a faixa encolheu de nove
  # colunas para sete. Sem apagar o filler, o `DO NOTHING` engole as cartas.
  Scenario: um banco antigo não deixa o vidro velho esconder as cartas do perfil
    Given um banco antigo com a faixa de nove colunas no perfil
    When o servidor sobe e aplica o seed de novo
    And o jogador "Alex" abre o menu "profile"
    Then o item do slot 19 é "Mortes"
    And o item do slot 25 é "Extrato"
    And o item do slot 10 não é vidro

  # O seed move linhas mudando o SLOT, e o guard do DELETE só apaga o que tem
  # (key, slot) fora do layout novo. Uma chave que mudou de coluna precisa estar
  # nomeada no DELETE: sem isso a linha velha sobrevive e o INSERT morre no
  # UNIQUE (screen_id, key) — a API nem sobe. Foi o que aconteceu no dev quando
  # "Minha loja" andou de 14 para 13.
  # O vidro genérico do seed atual leva a chave `glass`, não `filler` — e a
  # limpeza do topo só apagava `%.filler.%`. Num banco já semeado o vidro velho
  # ficou em 11 e 20, que é exatamente onde "Tempo jogado" e "Mortes" passaram a
  # morar, e o `ON CONFLICT DO NOTHING` do perfil pulou as duas linhas: a tela
  # abria com seis das oito cartas (visto no dev).
  Scenario: um banco antigo não perde as cartas que mudaram de coluna no perfil
    Given um banco antigo com o perfil uma coluna à esquerda
    When o servidor sobe e aplica o seed de novo
    And o jogador "Alex" abre o menu "profile"
    Then o item do slot 10 é "Tempo jogado"
    And o item do slot 19 é "Mortes"
    And o item do slot 16 é "Itens usados"
    And o item do slot 25 é "Extrato"
    And o menu aberto não tem dois itens no mesmo slot

  # O painel de enquetes do admin também cumpre os cantos: Voltar no 45,
  # Fechar no 53. A central é raiz, como a home — só Fechar.
  Scenario: o painel de enquetes do admin também usa os cantos de sempre
    When o admin "PedroDkk" abre o menu "admin_polls"
    Then o item do slot 45 é "Voltar"
    And o item do slot 53 é "Fechar"
    And o menu aberto não tem dois itens no mesmo slot
