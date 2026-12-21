# Profissões: escolher, trocar (perdendo tudo), a trilha de habilidades e o carisma.
#
# A verdade mora no plugin NDSProfessions (carisma, nível, catálogo, trilha, SQLite).
# A API é renderer: recebe o retrato no pedido e desenha. Estes cenários provam o
# que um retrato mal tratado esconderia:
#
#   1. escolha/troca respondem com o COMANDO que o plugin executa — a API não
#      escreve nada, então o único jeito de a escolha acontecer é o comando sair;
#   2. trocar PERDE tudo, e por isso pede confirmação digitada: o clique não pode
#      ser a única barreira entre um menu e o nível 30 de alguém;
#   3. o nível abre HABILIDADE, não bônus abstrato: a trilha é a tela em que o
#      jogador lê o que cada marco dá, e ela é por profissão;
#   4. catálogo ausente (plugin velho, servidor sem o jar) não vira tela quebrada.
#
# A subprofissão e a loja da prefeitura saíram: a sub existia para dar metade do
# carisma a uma loja que não vende mais nada, e os `bonuses` eram números que
# ninguém sentia no jogo.

Feature: Profissões no menu

  Background:
    Given um servidor de teste com o seed aplicado

  # --- a porta de entrada ---------------------------------------------------

  Scenario: a cara nova abre as profissões
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Profissões"
    And o item chamado "Profissões" usa o modelo "icons/profissoes"
    When o jogador "Alex" clica no item "Profissões"
    Then o menu aberto é "professions"

  Scenario: quem não escolheu vê o convite, não um troféu vazio
    When o jogador "Alex" abre o menu "professions" sem profissão
    Then o menu aberto tem a chave "profession.card"
    And o menu aberto não tem a chave "profession.change"
    And o lore do item "Alex" menciona "Sem profissão"
    And o lore do item "Alex" menciona "Clique na sua cabeça para escolher"

  Scenario: quem não tem profissão escolhe clicando na própria cabeça
    When o jogador "Alex" abre o menu "professions" sem profissão
    And o jogador "Alex" clica no item "Alex" com a profissão
    Then o menu aberto é "professions_choose"

  Scenario: quem já tem profissão vê nível, barra e a trilha na mesma tela
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    Then o menu aberto tem a chave "profession.card"
    And o menu aberto tem o item "Mineração Rápida"
    And o lore do item "Minerador" menciona "Nível: 12"
    # A barra é o que o jogador lê de relance: 1.500 de 4.472 não é óbvio.
    And o lore do item "Minerador" menciona "|"
    And o lore do item "Minerador" menciona "Habilidades: 1 de 3"
    And o lore do item "Minerador" menciona "Veio Mine"
    And o lore do item "Minerador" menciona "Clique na sua cabeça para trocar"

  Scenario: trocar de profissão começa clicando na própria cabeça
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    And o jogador "Alex" clica no item "Minerador" com a profissão
    Then o menu aberto é "professions_change"

  # O plugin manda esta chave depois de aplicar a escolha: o render que veio
  # junto do comando foi feito ANTES dele, então a tela precisa ser pedida de
  # novo — é o que mostra a profissão já salva.
  Scenario: a chave de refresh reabre o hub com a ficha nova
    When o jogador "Alex" tenta clicar na chave "profession.refresh" do menu "professions"
    Then o menu aberto é "professions"

  # --- escolher -------------------------------------------------------------

  Scenario: a tela de escolha lista as quinze, com o ícone do jogo
    When o jogador "Alex" abre o menu "professions_choose" sem profissão
    Then o menu aberto tem a chave "profession.pick.minerador"
    And o menu aberto tem a chave "profession.pick.alquimista"
    And o menu aberto não tem a chave "profession.pick.joalheiro"
    And o item "Lenhador" tem o material "IRON_AXE"

  # O carisma é o XP dentro do nível, e o RITMO vem da ação: sem a taxa, o
  # jogador escolhe a profissão no escuro ("qual rende mais?").
  Scenario: o catálogo mostra quanto cada profissão rende por ação
    When o jogador "Alex" abre o menu "professions_choose" sem profissão
    Then o lore do item "Minerador" menciona "2 XP por pedra ou deepslate"
    And o lore do item "Lenhador" menciona "2 XP por tronco"
    And o lore do item "Pescador" menciona "2 XP por peixe"

  Scenario: a ficha do hub mostra o ritmo da profissão que o jogador tem
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    Then o lore do item "Minerador" menciona "2 XP por pedra ou deepslate"

  Scenario: escolher manda o comando que o plugin executa
    When o jogador "Alex" abre o menu "professions_choose" sem profissão
    And o jogador "Alex" clica no item "Agricultor" com a profissão
    Then a resposta é ok
    And a resposta executa o comando "prof escolher agricultor"

  # O catálogo é do PLUGIN: um id que ele não mandou não pode virar comando. Se a
  # API inventasse a lista, este cenário passaria — e um id morto iria para o chat.
  Scenario: um id fora do catálogo não vira comando
    When o jogador "Alex" abre o menu "professions_choose" sem profissão
    Then o menu aberto não tem a chave "profession.pick.dentista"

  # --- trocar (perde tudo) --------------------------------------------------

  Scenario: trocar avisa que perde tudo e espera uma confirmação no chat
    When o jogador "Alex" abre o menu "professions_change" como minerador nível 30
    And o jogador "Alex" clica no item "Caçador" com a profissão
    Then a resposta é ok
    And a resposta pede um texto no chat
    And a mensagem não menciona "prof trocar"

  Scenario: a confirmação digitada é o que troca
    When o jogador "Alex" abre o menu "professions_change" como minerador nível 30
    And o jogador "Alex" clica no item "Caçador" com a profissão
    And o jogador "Alex" responde o texto "confirmar"
    Then a resposta é ok
    And a resposta executa o comando "prof trocar cacador confirmar"

  # O campo do anvil abre com o valor que a API espera: sem isso o jogador lia
  # "Digite aqui", digitava por cima e o texto virava outra coisa (que cancela).
  Scenario: a confirmação já vem escrita com o valor esperado
    When o jogador "Alex" abre o menu "professions_change" como minerador nível 30
    And o jogador "Alex" clica no item "Caçador" com a profissão
    Then a resposta pede um texto no chat
    And a pergunta espera o texto "confirmar"

  Scenario: qualquer outra palavra cancela e nada é perdido
    When o jogador "Alex" abre o menu "professions_change" como minerador nível 30
    And o jogador "Alex" clica no item "Caçador" com a profissão
    And o jogador "Alex" responde o texto "sim"
    Then a resposta não executa nenhum comando
    And a mensagem menciona "Cancelado"

  # --- a trilha -------------------------------------------------------------

  # A trilha é a resposta a "o que eu ganho no nível 15?". Quem está no 12 vê o nó
  # de nível 15 como o PRÓXIMO (amarelo, "a próxima") e o de 10 como aberto.
  #
  # Os três nós moram no HUB, junto da ficha: clicar num nó não abre uma
  # segunda tela com a mesma informação — ele é leitura, não botão.
  Scenario: a trilha do minerador mora no hub, sem segunda tela
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    Then o menu aberto tem o item "Mineração Rápida"
    And o lore do item "Mineração Rápida" menciona "aberta"
    And o lore do item "Veio Mine" menciona "a próxima"
    When o jogador "Alex" clica no item "Mineração Rápida" com a profissão
    Then a resposta não abre menu

  # A mesma regra na trilha de uma profissão: os nós são leitura. Sem isso o
  # clique redesenhava a própria tela — um "refresh" que não mudava nada.
  Scenario: os nós da trilha são leitura, não botões
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    And o jogador "Alex" abre a trilha "minerador"
    And o jogador "Alex" clica no item "Mineração Rápida" com a profissão
    Then a resposta não abre menu

  # Ler a trilha de OUTRA profissão é permitido, e é justamente o que evita trocar
  # no escuro. Mas o nível do visitante não conta: nenhum nó aparece aberto.
  Scenario: a trilha de outra profissão aparece toda bloqueada
    When o jogador "Alex" abre o menu "professions" como minerador nível 25
    And o jogador "Alex" abre a trilha "pescador"
    Then o lore do item "Águas Raras" menciona "bloqueada"

  # Os quinze nós do terceiro nível (25) têm arte própria no pack. O modelo é o que o
  # cliente Java desenha no lugar do material; no Bedrock o mesmo nome vira
  # `textures/items/hab_<kind>` no pack de ícones. Se um dos três arquivos do
  # pack sumir, o jogador vê o cubo roxo — por isso o teste confere o disco.
  Scenario: a habilidade de nível 25 usa o ícone próprio no hub e na trilha
    When o jogador "Alex" abre o menu "professions" como minerador nível 25
    Then o item chamado "Visão de Minério" usa o modelo "icons/hab_ore_vision"
    When o jogador "Alex" abre a trilha "lenhador"
    Then o item chamado "Viveiro de Diamante" usa o modelo "icons/hab_diamond_nursery"
    And o modelo "icons/hab_ore_vision" existe no resource pack
    And o modelo "icons/hab_diamond_nursery" existe no resource pack

  Scenario: os quinze ícones do terceiro nível existem no resource pack
    Then o modelo "icons/hab_diamond_furnace" existe no resource pack
    And o modelo "icons/hab_diamond_greenhouse" existe no resource pack
    And o modelo "icons/hab_tide_trap" existe no resource pack
    And o modelo "icons/hab_ore_vision" existe no resource pack
    And o modelo "icons/hab_extraction_altar" existe no resource pack
    And o modelo "icons/hab_knife" existe no resource pack
    And o modelo "icons/hab_diamond_stable" existe no resource pack
    And o modelo "icons/hab_mix_cauldron" existe no resource pack
    And o modelo "icons/hab_plating_table" existe no resource pack
    And o modelo "icons/hab_tool_bench" existe no resource pack
    And o modelo "icons/hab_forge_table" existe no resource pack
    And o modelo "icons/hab_watch_tower" existe no resource pack
    And o modelo "icons/hab_diamond_nursery" existe no resource pack
    And o modelo "icons/hab_eat_flower" existe no resource pack
    And o modelo "icons/hab_hunt_altar" existe no resource pack

  # Um id que o plugin não conhece não abre uma grade vazia, que parece defeito.
  Scenario: trilha desconhecida diz que é desconhecida
    When o jogador "Alex" abre a trilha "dentista"
    Then o menu aberto tem o item "Trilha desconhecida"

  # --- a trilha de QUALQUER jogador ----------------------------------------

  # O ranking já viaja no pedido com nível e carisma de cada um, então a trilha
  # de outro jogador é a mesma tela — sem segunda consulta e sem estado.
  Scenario: a trilha de outro jogador mostra nível, o que falta e as habilidades
    When o jogador "Alex" abre a trilha do jogador "TaldoJovis"
    Then o menu aberto é "professions_trail:TaldoJovis"
    And o menu aberto tem o item "Trilha de TaldoJovis"
    And o lore do item "Trilha de TaldoJovis" menciona "Nível: 6"
    And o lore do item "Trilha de TaldoJovis" menciona "Faltam"
    And o lore do item "Trilha de TaldoJovis" menciona "0 de 3"
    And o lore do item "Colheita Farta" menciona "a próxima"
    And o lore do item "Replantio" menciona "bloqueada"

  Scenario: da trilha de outro jogador dá para comparar as duas fichas
    When o jogador "Alex" abre a trilha do jogador "TaldoJovis"
    And o jogador "Alex" clica no item "Comparar comigo" com a profissão
    Then o menu aberto é "professions_compare:Alex:TaldoJovis"
    And o lore do item "TaldoJovis" menciona "Profissão: Agricultor"

  Scenario: um nome que não está no ranking diz que não achou
    When o jogador "Alex" abre a trilha do jogador "ZéNinguém"
    Then o menu aberto tem o item "Jogador não encontrado"

  # --- carisma --------------------------------------------------------------

  # O nome do eixo no jogo é CARISMA. "XP" é vocabulário de plugin e não do
  # jogador; um número que ele não sabe nomear não serve de progresso.
  Scenario: o retrato fala em carisma, não em XP
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    Then o lore do item "Minerador" menciona "Carisma"

  Scenario: o hub é só a trilha; o carisma mora no Placar
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    Then o menu aberto não tem o item "Carisma"
    And o menu aberto tem a chave "profession.card"

  # --- comparar -------------------------------------------------------------

  # O ranking viaja no pedido, então a comparação são duas linhas dele lado a
  # lado — não uma segunda consulta.
  Scenario: comparar dois jogadores põe as duas fichas lado a lado
    When o jogador "Alex" abre o comparador de "Alex" com "TaldoJovis"
    Then o menu aberto tem o item "Alex"
    And o menu aberto tem o item "TaldoJovis"
    And o lore do item "TaldoJovis" menciona "Profissão: Agricultor"
    And o lore do item "TaldoJovis" menciona "Habilidades: 0 de 3"

  Scenario: comparar com quem não está no ranking diz isso
    When o jogador "Alex" abre o comparador de "Alex" com "ZéNinguém"
    Then o menu aberto tem o item "Jogador não encontrado"

  # A ficha do hub é a cabeça de QUEM ABRIU: sem nome e UUID, todo jogador
  # veria a skin padrão no próprio retrato.
  Scenario: a ficha do hub mostra a skin de quem abriu
    When o jogador "Alex" abre o menu "professions" com três jogadores
    Then o item "Minerador" tem a cabeça de "Alex"

  # --- o plugin ausente -----------------------------------------------------

  # Servidor sem o jar, ou plugin velho: o pedido chega sem catálogo. A tela tem
  # que DIZER isso. Uma grade vazia parece defeito; uma frase não.
  Scenario: sem catálogo a tela de escolha explica, em vez de ficar vazia
    When o jogador "Alex" abre o menu "professions_choose" sem catálogo
    Then o menu aberto tem o item "Catálogo indisponível"

  # --- módulo desligado -----------------------------------------------------

  Scenario: o admin desliga profissões e a tela fecha sem deploy
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Profissões"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "professions" como minerador nível 12
    Then o menu aberto tem o item "Módulo desligado"
    And o menu aberto não tem a chave "profession.card"

  # --- admin: dar/tirar XP e o cap global -----------------------------------

  # O cap é a trava do rush: acima dele ninguém ganha carisma até o staff
  # liberar. É uma decisão de servidor, então vive na porta de admin.
  Scenario: a central do admin abre o painel de profissões
    When o jogador "PedroDkk" abre o menu "ndsa"
    And o jogador "PedroDkk" clica no item "Profissões"
    Then o menu aberto é "admin_professions"

  Scenario: o painel de profissões é só para admin
    When o jogador "Alex" abre o menu "admin_professions" sem profissão
    Then o menu aberto tem o item "Só para admins"

  Scenario: o admin vê o cap atual e as três portas
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    Then o lore do item "Cap em vigor" menciona "Nível 20"
    And o menu aberto tem a chave "profession.admin.give"
    And o menu aberto tem a chave "profession.admin.take"
    And o menu aberto tem a chave "profession.admin.cap"

  Scenario: dar XP escolhe a cabeça e depois pergunta só a quantidade
    # Escolher a pessoa é um clique de CABEÇA (como no Pix). O chat fica só
    # com o número, que é o único dado que um clique não carrega.
    Given estão online os jogadores "TaldoJovis"
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Dar XP" com a profissão
    Then o menu aberto começa com "admin_professions_pick:give"
    And o menu aberto tem o item "TaldoJovis"
    And o item "TaldoJovis" tem a cabeça de "TaldoJovis"
    When o admin "PedroDkk" clica no item "TaldoJovis" com a profissão
    Then a resposta pede um texto no chat
    When o admin "PedroDkk" responde o texto "500"
    Then a resposta executa o comando "prof admin darxp TaldoJovis 500"

  Scenario: tirar XP usa o mesmo seletor, com o verbo no slug
    Given estão online os jogadores "TaldoJovis"
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Tirar XP" com a profissão
    Then o menu aberto começa com "admin_professions_pick:take"
    When o admin "PedroDkk" clica no item "TaldoJovis" com a profissão
    Then a resposta pede um texto no chat
    When o admin "PedroDkk" responde o texto "250"
    Then a resposta executa o comando "prof admin tirarxp TaldoJovis 250"

  Scenario: quantidade fora do número não vira comando
    Given estão online os jogadores "TaldoJovis"
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Dar XP" com a profissão
    And o admin "PedroDkk" clica no item "TaldoJovis" com a profissão
    When o admin "PedroDkk" responde o texto "muito"
    Then a resposta não executa nenhum comando
    And a mensagem menciona "quantidade"

  Scenario: quem está offline continua pelo botão Digitar nome
    # A cabeça só existe para quem está online; o alvo offline segue pelo
    # formato antigo "jogador quantidade".
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Dar XP" com a profissão
    Then o menu aberto começa com "admin_professions_pick:give"
    And o menu aberto tem o item "Ninguém online"
    When o admin "PedroDkk" clica no item "Digitar nome" com a profissão
    Then a resposta pede um texto no chat
    When o admin "PedroDkk" responde o texto "TaldoJovis 500"
    Then a resposta executa o comando "prof admin darxp TaldoJovis 500"

  Scenario: o seletor de XP não oferece o próprio admin
    Given estão online os jogadores "PedroDkk, TaldoJovis"
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Dar XP" com a profissão
    Then o menu aberto tem o item "TaldoJovis"
    And o menu aberto não tem o item "PedroDkk"

  # O campo já vem com o limite em vigor: pegar o item sem editar mantém o
  # cap (não desliga nada), e editar é o caso raro.
  Scenario: o campo do cap já vem com o limite em vigor
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Limite de nível" com a profissão
    Then a pergunta espera o texto "20"

  Scenario: o cap aceita um nível
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Limite de nível" com a profissão
    When o admin "PedroDkk" responde o texto "20"
    Then a resposta executa o comando "prof admin cap 20"

  Scenario: o cap desliga no zero
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Limite de nível" com a profissão
    When o admin "PedroDkk" responde o texto "0"
    Then a resposta executa o comando "prof admin cap 0"

  Scenario: um cap fora da faixa não vira comando
    When o admin "PedroDkk" abre o painel de profissões com cap 20
    And o admin "PedroDkk" clica no item "Limite de nível" com a profissão
    When o admin "PedroDkk" responde o texto "-3"
    Then a resposta não executa nenhum comando
    And a mensagem menciona "0 e 30"
