Feature: Detalhamento das estatísticas do perfil

  O perfil mostra o total de mobs mortos, blocos minerados e itens usados, mas
  um total sozinho não conta história: "2.216 mobs" não diz se o jogador caça
  enderman ou vaca. Clicar na categoria abre a LISTA, do maior para o menor — o
  mesmo número, agora com nome.

  De onde vem a lista: do mesmo lugar de onde vêm os totais. Quem sabe a
  contagem por mob é o Paper, então o PLUGIN monta o ranking e manda junto do
  clique, no objeto `stats` que já leva os totais. É o clique (e não a query do
  GET) que carrega a lista, porque uma lista de nomes não cabe numa URL sem
  inventar um formato novo.

  Consequência de desenho: abrir a tela de detalhe DIRETO pela URL funciona,
  mas abre sem os nomes — a API não tem de onde tirá-los. Ela mostra um aviso em
  vez de fingir que o jogador não matou nada.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------ a lista de mobs

  Scenario: clicar em "Mobs mortos" abre o detalhamento
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then a resposta é ok
    And o menu aberto é "profile_mobs"

  Scenario: a lista de mobs vem do maior para o menor
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then o menu aberto é "profile_mobs"
    And o item "Enderman" aparece antes de "Zombie"
    And o item "Zombie" aparece antes de "Vaca"

  Scenario: a lista de mobs mostra a contagem de cada um
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then o lore do item "Enderman" menciona "1.794"

  Scenario: o detalhamento mantém o total visível
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then o lore do item "Mobs mortos" menciona "2.216"

  # ----------------------------------------------------------- blocos e itens

  Scenario: clicar em "Blocos minerados" abre o detalhamento de blocos
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Blocos minerados" com as estatísticas
    Then a resposta é ok
    And o menu aberto é "profile_blocks"
    And o item "Stone" aparece antes de "Dirt"

  Scenario: clicar em "Itens usados" abre o detalhamento de itens
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Itens usados" com as estatísticas
    Then a resposta é ok
    And o menu aberto é "profile_items"
    And o item "Bread" aparece antes de "Bucket"

  Scenario: a lista de blocos não mistura com a de mobs
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Blocos minerados" com as estatísticas
    Then o menu aberto não tem o item "Enderman"

  # ------------------------------------------------------------------- bordas

  Scenario: jogador sem nenhum mob morto vê um aviso, não uma tela vazia
    When o jogador "Bia" abre o menu "profile" com estatística zerada
    And o jogador "Bia" clica no item "Mobs mortos" com estatística zerada
    Then o menu aberto é "profile_mobs"
    And o menu aberto tem o item "Nada registrado"

  Scenario: abrir o detalhamento direto pela URL não quebra
    When o jogador "TaldoJovis" abre o menu "profile_mobs"
    Then a resposta é 200
    And o menu aberto é "profile_mobs"
    And o menu aberto tem o item "Nada registrado"

  Scenario: uma lista maior que a tela é cortada, não estoura
    When o jogador "TaldoJovis" abre o menu "profile" com uma lista de 50 mobs
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com uma lista de 50 mobs
    Then o menu aberto é "profile_mobs"
    And o menu aberto não tem dois itens no mesmo slot
    And o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"

  Scenario: a lista de um jogador não vaza para o outro
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    And o jogador "Bia" abre o menu "profile_mobs"
    Then o menu aberto não tem o item "Enderman"

  # --------------------------------------------------------------- os ícones

  # A lista usava cabeça de jogador com o nome do mob — por isso parecia
  # estranha: a cabeça de Steve ao lado de "Enderman". O jogo não tem cabeça
  # para todo mob (só zombie, creeper, esqueleto, piglin e dragão), então a
  # escolha é o OVO de invocação, que tem a cara do mob e existe para todos.

  Scenario: cada mob da lista aparece com o próprio ovo de invocação
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then o item "Enderman" tem o material "ENDERMAN_SPAWN_EGG"
    And o item "Zombie" tem o material "ZOMBIE_SPAWN_EGG"
    And o item "Vaca" tem o material "COW_SPAWN_EGG"

  Scenario: a lista de mobs não usa mais cabeça de jogador
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    Then nenhum item da lista tem cabeça

  Scenario: a lista de blocos usa o bloco do jogo
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Blocos minerados" com as estatísticas
    Then o item "Stone" tem o material "STONE"
    And o item "Dirt" tem o material "DIRT"

  Scenario: a lista de itens usa o próprio item
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Itens usados" com as estatísticas
    Then o item "Bread" tem o material "BREAD"
    And o item "Bucket" tem o material "BUCKET"

  # Bloco e item cujo nome não bate com nenhum material do jogo (mob/versão
  # nova, nome traduzido à mão no banco) precisa de ícone neutro: BARRIER é
  # visível e o plugin já degrada desconhecido para ele.

  Scenario: material impossível não derruba a lista
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com uma lista de 1 mob
    Then o menu aberto é "profile_mobs"
    And o item "Coisa Inexistente" tem o material "BARRIER"

  # ----------------------------------------------------------------- PVP

  # "Morrer" e "matar jogador" são coisas diferentes: Mortes já existia e conta
  # as SUAS mortes. O PVP conta quantos JOGADORES você derrubou.

  # Limite do jogo, e por isso não há tela de detalhe aqui: o Paper grava
  # `player_kills` como TOTAL, mas não registra QUEM foi morto. Mobs, blocos e
  # itens têm granularidade (`killed` por tipo); PVP não tem. Inventar uma lista
  # exigiria o plugin contar daqui pra frente — e aí o número histórico ficaria
  # de fora.

  Scenario: o perfil tem a categoria de jogadores mortos
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o menu aberto tem o item "Jogadores mortos"

  Scenario: sem PVP a categoria mostra zero, não um buraco
    When o jogador "Bia" abre o menu "profile" com estatística zerada
    Then o lore do item "Jogadores mortos" menciona "0"

  Scenario: o PVP não se confunde com as próprias mortes
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o lore do item "Jogadores mortos" menciona "7"
    And o lore do item "Mortes" menciona "2"

  Scenario: a categoria de PVP não promete uma lista que o jogo não tem
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o lore do item "Jogadores mortos" não menciona "lista"

  Scenario: clicar em PVP não abre tela vazia
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Jogadores mortos" com as estatísticas
    Then a resposta é ok
    And o menu aberto não é "profile_pvp"

  # ---------------------------------------------------------------- navegação

  Scenario: o detalhamento volta para o perfil, não para a home
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Voltar"
    Then o menu aberto é "profile"

  Scenario: o detalhamento tem botão de fechar
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Fechar"
    Then a resposta fecha o menu

  Scenario: clicar numa linha do ranking não diz "Slot vazio"
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Mobs mortos" com as estatísticas
    And o jogador "TaldoJovis" clica no item "Enderman"
    Then a resposta é ok
    And a mensagem não menciona "vazio"
