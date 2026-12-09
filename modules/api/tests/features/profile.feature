Feature: Meu perfil e as estatísticas do jogador

  O perfil era um item "em breve": abria uma mensagem e o lore do menu principal
  mostrava votos — que é assunto de votação, não de perfil. Quem está na tela
  inicial não está votando, então o número ali é ruído que confunde.

  Agora o perfil é uma TELA. Ela mostra, ao redor do centro, uma categoria de
  estatística por item: tempo jogado, mobs mortos, blocos minerados, blocos
  colocados, mortes e distância andada. Cada item pode
  ter um "destaque" — o mob que mais morreu, o bloco mais minerado — para o
  número grande não ser só um número.

  De onde vêm os números: o PLUGIN é o único que sabe. O Paper guarda as
  estatísticas do jogador, a API não tem como ler o mundo. Então o plugin manda
  as estatísticas junto com o pedido do menu, e a API só desenha o que recebeu.
  Nada é gravado no banco: o número é sempre o do instante do clique, nunca
  fica velho esperando sincronização.

  Background:
    Given um servidor de teste com o seed aplicado

  # ---------------------------------------------------------- o lore do menu

  Scenario: o perfil no menu principal não fala de votação
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o lore do item "Meu perfil" não menciona "Votos"

  Scenario: o perfil no menu principal ainda diz quem é o jogador
    When o jogador "Alex" abre o menu "nds"
    Then o lore do item "Meu perfil" menciona "Jogador"
    And o lore do item "Meu perfil" menciona "Alex"

  Scenario: clicar em "Meu perfil" abre a tela de perfil
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Meu perfil"
    Then a resposta é ok
    And o menu aberto é "profile"

  # ------------------------------------------------------- a tela sem números

  Scenario: a tela de perfil abre mesmo sem o plugin mandar estatística
    When o jogador "Alex" abre o menu "profile"
    Then a resposta é 200
    And o menu aberto é "profile"
    And o menu aberto tem o item "Tempo jogado"

  Scenario: sem estatística o perfil mostra zero, não um buraco
    When o jogador "Alex" abre o menu "profile"
    Then o lore do item "Tempo jogado" menciona "0"
    And o lore do item "Mobs mortos" menciona "0"
    And o lore do item "Blocos minerados" menciona "0"

  Scenario: o perfil mostra todas as categorias combinadas
    When o jogador "Alex" abre o menu "profile"
    Then o menu aberto tem o item "Tempo jogado"
    And o menu aberto tem o item "Mobs mortos"
    And o menu aberto tem o item "Blocos minerados"
    And o menu aberto tem o item "Itens usados"
    And o menu aberto tem o item "Mortes"
    And o menu aberto tem o item "Distância andada"

  # ------------------------------------------------------- a tela com números

  Scenario: as estatísticas enviadas pelo plugin aparecem formatadas
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o lore do item "Tempo jogado" menciona "18h 2m"
    And o lore do item "Mobs mortos" menciona "2.216"
    And o lore do item "Blocos minerados" menciona "10.750"
    And o lore do item "Mortes" menciona "2"
    And o lore do item "Itens usados" menciona "16.966"

  Scenario: o número grande é legível, com separador de milhar
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o lore do item "Mobs mortos" não menciona "2216"
    And o lore do item "Mobs mortos" menciona "1.794"

  Scenario: o perfil mostra o destaque, não só o total
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o lore do item "Mobs mortos" menciona "Enderman"
    And o lore do item "Blocos minerados" menciona "Stone"
    And o lore do item "Blocos minerados" menciona "3.647"

  Scenario: distância é convertida de centímetros para uma unidade legível
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o lore do item "Distância andada" menciona "km"

  Scenario: o perfil não desenha a cabeça
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    Then o perfil não tem cabeça

  # ------------------------------------------------------------------ bordas

  Scenario: número zero não vira destaque inventado
    When o jogador "Bia" abre o menu "profile" com estatística zerada
    Then o lore do item "Mobs mortos" menciona "0"
    And o lore do item "Mobs mortos" não menciona "mais morto"

  Scenario: um segundo a mais não vira uma hora a mais
    When o jogador "Bia" abre o menu "profile" com 3599 segundos jogados
    Then o lore do item "Tempo jogado" menciona "59m"

  Scenario: as estatísticas de um jogador não vazam para o outro
    When o jogador "TaldoJovis" abre o menu "profile" com as estatísticas
    And o jogador "Bia" abre o menu "profile"
    Then o lore do item "Mobs mortos" menciona "0"
