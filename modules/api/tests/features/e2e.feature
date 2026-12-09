Feature: A jornada completa do servidor de ponta a ponta
  As outras features provam UM sistema por vez, isolado. Esta aqui percorre
  tudo em SEQUÊNCIA, como um jogador real vive o servidor: abre o menu,
  vê o perfil, vota, gerencia a própria enquete, recebe o bônus de entrada,
  anuncia um item, compra de outro jogador, usa o baú virtual e a voz — e depois o
  admin entra, cria a enquete dele e troca os ícones do servidor inteiro.
  Se alguma costura entre os sistemas rasgar, este é o cenário que pega.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a jornada de um jogador — perfil, enquete, bônus, anúncio, venda e baú
    # ---------------------------------------------------------- a navegação
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o menu aberto tem um item chamado "Meu perfil"
    And o menu aberto não tem dois itens no mesmo slot
    When o jogador "Alex" abre o menu "profile"
    Then a resposta é 200
    And o menu aberto tem o item "Mobs mortos"
    And o item do slot 45 é "Voltar"
    # O Voltar devolve exatamente de onde o jogador veio.
    When o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "nds"

    # ------------------------------------------------------------- a enquete
    # A fixture cria "mayor" com Alex de DONO: é ele quem vê os controles.
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica na opção "Zumbi"
    Then a resposta é ok
    And a resposta toca o som "entity.arrow.hit_player"
    And a opção de "Zumbi" tem 1 voto
    # Trocar de ideia move o voto — e continua soando como voto.
    When o jogador "Alex" vota em "Esqueleto"
    Then a opção de "Zumbi" tem 0 votos
    And a opção de "Esqueleto" tem 1 voto

    # O dono gerencia: estende o prazo e esconde a contagem.
    When o jogador "Alex" clica no item "Prazo: +1 dia"
    Then a resposta é ok
    And a mensagem menciona "Prazo estendido"
    When o jogador "Alex" clica no item "Contagem visível"
    Then a resposta é ok
    And o resultado da enquete "mayor" está escondido no banco

    # ----------------------------------------------- o bônus e a loja
    When o jogador "Alex" entra no servidor pela primeira vez
    Then o bônus de "Alex" foi concedido
    And a carteira de "Alex" tem 100 NDSCoins
    # O item anunciado sai da mão e entra em custódia.
    Given o jogador "Alex" está com 64 unidades de "gunpowder" na mão
    When o jogador "Alex" anuncia o item da mão por "5"
    Then a resposta é ok
    And o anúncio de "Alex" tem 64 unidades

    # Bia vive o mesmo caminho: bônus de entrada e depois compra de Alex.
    When o jogador "Bia" entra no servidor pela primeira vez
    Then a carteira de "Bia" tem 100 NDSCoins
    # 2 x 5 NDSC: 10 do comprador, 0 de imposto (o piso de 5% é zero).
    When o jogador "Bia" compra 2 unidades de "gunpowder" de "Alex"
    Then a resposta é ok
    And a resposta toca o som "entity.experience_orb.pickup"
    And a carteira de "Bia" tem 90 NDSCoins
    And a carteira de "Alex" tem 110 NDSCoins
    And o anúncio de "Alex" tem 62 unidades

    # -------------------------------------------------------------- o baú
    When o jogador "Alex" deposita as "4" unidades de "gunpowder" no baú
    Then a resposta é ok
    And o baú de "Alex" tem 4 unidades de "gunpowder"
    When o jogador "Alex" retira o slot "0" do baú
    Then a resposta é ok
    And o baú de "Alex" está vazio

    # ---------------------------------------------------------------- a voz
    # A ponte é externa, mas a TELA é nossa: com sessão ativa, os três
    # controles existem e o resto da navegação continua intacta.
    When o jogador "Alex" abre a tela de voz com sessão ativa
    Then o menu aberto tem o item "Parar voice"
    And o menu aberto tem o item "Juntar a um grupo"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a jornada do Pix — da NDSCoin ao extrato dos dois lados
    # O Pix é a outra metade do dinheiro: a compra na loja queima imposto, o
    # Pix move NDSCoins de um jogador para outro sem imposto nenhum. O caminho
    # é o do jogador de verdade: entra, recebe o bônus, abre a NDSCoin, escolhe
    # quem recebe e digita o valor.
    When o jogador "Alex" entra no servidor pela primeira vez
    And o jogador "Bia" entra no servidor pela primeira vez
    Then a carteira de "Alex" tem 100 NDSCoins
    And a carteira de "Bia" tem 100 NDSCoins
    # A porta única do Pix fica no centro da NDSCoin, não na home.
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "NDSCoin"
    Then o menu aberto é "ndscoin"
    And o item do slot 22 é "Enviar Pix"
    When o jogador "Alex" abre o pix
    Then o menu aberto é "pix"
    And o menu aberto tem o item "Bia"
    And o menu aberto não tem o item "Alex"
    When o jogador "Alex" escolhe "Bia" no pix
    Then o pix pede o valor para "Bia"
    When o jogador "Alex" responde o texto "40"
    Then a resposta é ok
    And a mensagem menciona "Pix enviado"
    And a carteira de "Alex" no banco tem 60 coins
    And a carteira de "Bia" no banco tem 140 coins
    And o banco registrou 1 pix
    # Os dois lados do extrato contam a mesma história.
    When o jogador "Alex" abre o menu "ledger"
    Then o menu aberto tem o item "Pix enviado"
    And o lore do item "Pix enviado" menciona "Para: Bia"
    When o jogador "Bia" abre o menu "ledger"
    Then o menu aberto tem o item "Pix recebido"
    And o lore do item "Pix recebido" menciona "De: Alex"

  Scenario: a jornada do admin — central, enquete própria, ícones de ponta a ponta
    When o admin "PedroDkk" abre o menu "admin"
    Then a resposta é 200
    And o menu aberto tem o item "Enquetes"
    And o menu aberto tem o item "Ícones"
    When o jogador "PedroDkk" clica no item "Enquetes"
    Then a resposta é ok
    And o menu aberto é "admin_polls"

    # -------------------------------------------------- a enquete do admin
    When o admin "PedroDkk" cria a enquete "&e&lMelhor bloco"
    Then a resposta é ok
    And a resposta toca o som "block.note_block.chime"
    And o menu aberto tem o item "Adicionar opção"
    When o jogador "PedroDkk" clica no item "Adicionar opção"
    Then a resposta pede um texto no chat
    When o jogador "PedroDkk" digita "Bloco de esmeralda" na pergunta "poll_option"
    Then a resposta é ok
    And a mensagem menciona "adicionada"
    When o jogador "PedroDkk" vota em "Bloco de esmeralda"
    Then a resposta é ok
    And a opção de "Bloco de esmeralda" tem 1 voto
    When o jogador "PedroDkk" clica no item "Prazo: +1 dia"
    Then a resposta é ok

    # --------------------------------------------------- os ícones, ida e volta
    # O admin troca o Voltar do servidor INTEIRO...
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 é "Voltar"
    And o item do slot 45 usa o material "GOLD_INGOT"
    # ...o baú nativo recebe o override pela rota...
    When a API responde "GET" em "/v1/icons"
    Then a resposta é 200
    And a rota entrega o override "back" com material "GOLD_INGOT"
    # ...a trilha guarda quem aplicou...
    When o admin "PedroDkk" abre o menu "admin_icons"
    And o lore do ícone "back" do editor menciona "PedroDkk"
    # ...e "Restaurar tudo" devolve o padrão de uma vez.
    When o jogador "PedroDkk" clica no item "Restaurar tudo"
    Then a resposta é ok
    And o ícone "back" do editor usa o material "BLACK_BANNER" e não brilha
    When o jogador "Alex" abre o menu "polls"
    Then o item do slot 45 usa o material "BLACK_BANNER"

    # A navegação fecha a jornada: Fechar no 53 de uma tela do admin.
    When o jogador "PedroDkk" clica no item "Fechar"
    Then a resposta fecha o menu
