Feature: Placar do servidor

  A API não alcança o mundo: os totais vêm do Paper no corpo de cada pedido. O
  placar lê o CACHE (`player_stats`) — a linha de cada jogador é a do último
  perfil que ele abriu, e a lore diz isso em vez de fingir número ao vivo. É o
  preço honesto de não ter o mundo: o placar é um retrato, não um relógio.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a home leva ao placar e o placar a todas as listas
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Placar"
    Then o menu aberto é "ranks"
    And o menu aberto tem o item "Tempo jogado"
    And o menu aberto tem o item "Mobs mortos"
    And o menu aberto tem o item "Blocos minerados"
    And o menu aberto tem o item "Itens usados"
    And o menu aberto tem o item "Mortes"
    And o menu aberto tem o item "Distância andada"
    And o menu aberto tem o item "Jogadores mortos"
    And o menu aberto tem o item "Carisma de profissão"
    And o menu aberto tem o item "Ranking de NDSCoins"
    When o jogador "Alex" clica no item "Tempo jogado"
    Then o menu aberto é "rank_playtime"
    And o menu aberto tem o item "Voltar"
    When o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "ranks"

  # Um eixo sem tela é um botão morto. Cada porta do hub tem que abrir a SUA
  # lista — o mesmo nome em duas telas esconderia uma porta copiada.
  Scenario: cada eixo do placar abre a sua própria tela
    When o jogador "Alex" abre o menu "ranks"
    And o jogador "Alex" clica no item "Mobs mortos"
    Then o menu aberto é "rank_mobs"
    When o jogador "Alex" clica no item "Voltar"
    And o jogador "Alex" clica no item "Blocos minerados"
    Then o menu aberto é "rank_blocks"
    When o jogador "Alex" clica no item "Voltar"
    And o jogador "Alex" clica no item "Itens usados"
    Then o menu aberto é "rank_items"
    When o jogador "Alex" clica no item "Voltar"
    And o jogador "Alex" clica no item "Mortes"
    Then o menu aberto é "rank_deaths"
    When o jogador "Alex" clica no item "Voltar"
    And o jogador "Alex" clica no item "Distância andada"
    Then o menu aberto é "rank_distance"
    When o jogador "Alex" clica no item "Voltar"
    And o jogador "Alex" clica no item "Jogadores mortos"
    Then o menu aberto é "rank_pvp"
    When o jogador "Alex" clica no item "Voltar"
    And o jogador "Alex" clica no item "Carisma de profissão"
    Then o menu aberto é "rank_professions"

  Scenario: o placar abre o ranking de dinheiro, e ele volta para o placar
    When o jogador "Alex" abre o menu "ranks"
    And o jogador "Alex" clica no item "Ranking de NDSCoins"
    Then o menu aberto é "forbes"
    When o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "ranks"

  Scenario: o placar e seus rankings usam o ícone de ranking do pack
    When o jogador "Alex" abre o menu "nds"
    Then o item chamado "Placar" usa o modelo "icons/ranking"
    When o jogador "Alex" abre o menu "ranks"
    Then o item chamado "Ranking de NDSCoins" usa o modelo "icons/ranking"
    And o modelo "icons/ranking" existe no resource pack

  Scenario: o placar vazio é um aviso, não um erro
    When o jogador "Alex" abre o menu "rank_mobs"
    Then o menu aberto tem o item "Placar vazio"
    And o lore do item "Placar vazio" menciona "Ninguém abriu o perfil ainda."
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: as linhas vêm do cache, ordenadas, e a do espectador brilha
    Given a linha de "Bia" no placar tem tempo "3600", mobs "30" e blocos "500"
    And a linha de "Alex" no placar tem tempo "18000", mobs "10" e blocos "90"
    When o jogador "Alex" abre o menu "rank_playtime"
    Then o item do slot 10 é "Alex"
    And o item do slot 16 é "Bia"
    And o lore do item "Alex" menciona "Este é você."
    And o lore do item "Bia" não menciona "Este é você."
    # A skin vem do nome e do UUID: sem eles o Paper desenha Steve para todos.
    And o item "Alex" tem a cabeça de "Alex"
    And o item "Bia" tem a cabeça de "Bia"
    When o jogador "Alex" abre o menu "rank_mobs"
    Then o item do slot 10 é "Bia"
    And o item do slot 16 é "Alex"
    When o jogador "Alex" abre o menu "rank_blocks"
    Then o item do slot 10 é "Bia"
    And o lore do item "Bia" menciona "500"

  # Cada eixo novo ordena pela SUA coluna: uma coluna trocada no SQL faria
  # todo mundo aparecer na ordem do eixo anterior, e o número da lore negaria
  # a posição — o tipo de erro que só um cenário por eixo pega.
  Scenario: os eixos novos ordenam e formatam pela própria coluna
    Given a linha de "Bia" no placar tem itens "40", mortes "2", distância "120000" e pvp "0"
    And a linha de "Alex" no placar tem itens "7", mortes "9", distância "5000" e pvp "3"
    When o jogador "Alex" abre o menu "rank_items"
    Then o item do slot 10 é "Bia"
    And o lore do item "Bia" menciona "40"
    When o jogador "Alex" abre o menu "rank_deaths"
    Then o item do slot 10 é "Alex"
    And o lore do item "Alex" menciona "9"
    When o jogador "Alex" abre o menu "rank_pvp"
    Then o item do slot 10 é "Alex"
    And o lore do item "Alex" menciona "3"
    # Centímetros viram "1.2 km": o número cru seria fiel e ilegível.
    When o jogador "Alex" abre o menu "rank_distance"
    Then o item do slot 10 é "Bia"
    And o lore do item "Bia" menciona "1.2 km"

  Scenario: abrir o perfil atualiza a linha do placar
    When o jogador "Alex" abre o menu "profile" com as estatísticas
    Then o jogador "Alex" abre o menu "rank_playtime"
    And o menu aberto tem o item "Alex"
    And o lore do item "Alex" menciona "Este é você."

  # A seta do placar é a única navegação da tela. O prefixo da linha é `rank.`
  # e o da seta é `rank_deaths.`: tratá-las no mesmo ramo fazia toda seta
  # responder "só leitura" e a lista nunca saía da página 1.
  Scenario: o placar passa de página e volta
    Given o placar tem 30 jogadores com mortes de 1 a 30
    When o jogador "Alex" abre o menu "rank_deaths"
    Then o item do slot 10 é "Jogador30"
    And o menu aberto tem o item "Próxima página"
    And o menu aberto não tem o item "Página anterior"
    When o jogador "Alex" clica no item "Próxima página"
    Then o menu aberto é "rank_deaths:2"
    And o item do slot 10 é "Jogador02"
    And o item do slot 16 é "Jogador01"
    And o menu aberto tem o item "Página anterior"
    And o menu aberto não tem o item "Próxima página"
    When o jogador "Alex" clica no item "Página anterior"
    Then o menu aberto é "rank_deaths"
    And o item do slot 10 é "Jogador30"

  Scenario: clicar numa linha do placar não faz nada além de ler
    Given a linha de "Alex" no placar tem tempo "60", mobs "1" e blocos "2"
    When o jogador "Alex" abre o menu "rank_playtime"
    And o jogador "Alex" clica no item "Alex"
    Then a resposta é ok
    And a mensagem menciona "só leitura"

  # --- o carisma de profissão ----------------------------------------------------

  # A verdade do carisma mora no plugin NDSProfessions, e o ranking chega no corpo do
  # CLIQUE. A tela é do Placar — a profissão de cada jogador só se vê aqui.
  Scenario: o placar ranqueia o carisma de profissão e mostra a profissão de cada um
    When o jogador "Alex" abre o menu "ranks" com três jogadores
    And o jogador "Alex" clica no item "Carisma de profissão" com o ranking de profissões
    Then o menu aberto é "rank_professions"
    # Nível 12 na frente dos nível 6, e o desempate é o carisma: TaldoJovis tem mais
    # carisma que UkesleyJ no MESMO nível, então vem antes.
    And o item "Alex" aparece antes de "TaldoJovis"
    And o item "TaldoJovis" aparece antes de "UkesleyJ"
    And o lore do item "TaldoJovis" menciona "Agricultor"
    And o lore do item "TaldoJovis" menciona "Nível: 6"
    And o lore do item "TaldoJovis" menciona "999"
    And o lore do item "Alex" menciona "Este é você."
    And o item "TaldoJovis" tem a cabeça de "TaldoJovis"

  Scenario: ninguém com profissão é uma lista vazia honesta
    When o jogador "Alex" abre o menu "ranks" sem profissão
    And o jogador "Alex" clica no item "Carisma de profissão" sem ranking de profissões
    Then o menu aberto é "rank_professions"
    And o menu aberto tem o item "Ninguém ainda"

  # Clicar na linha do OUTRO abre a trilha dele: o ranking já traz nível e
  # carisma, e "quem é essa pessoa?" é a pergunta que a linha provoca. A
  # comparação mora DENTRO da trilha ("Comparar comigo"), então continua a um
  # clique e o nome viaja na SCREEN ID — nada de estado escondido.
  Scenario: clicar numa linha do ranking abre a trilha do jogador
    When o jogador "Alex" abre o menu "ranks" com três jogadores
    And o jogador "Alex" clica no item "Carisma de profissão" com o ranking de profissões
    And o jogador "Alex" clica no item "TaldoJovis" com o ranking de profissões
    Then a resposta é ok
    And o menu aberto é "professions_trail:TaldoJovis"
    And o lore do item "Trilha de TaldoJovis" menciona "Nível: 6"
    When o jogador "Alex" clica no item "Comparar comigo" com a profissão
    Then o menu aberto é "professions_compare:Alex:TaldoJovis"
    And o lore do item "TaldoJovis" menciona "Agricultor"
