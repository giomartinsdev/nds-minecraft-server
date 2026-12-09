# A taxa de imposto é o pedaço de cada venda que sai de circulação. Ela nasceu
# fixa em 5% (constante no código) e agora é um ajuste do admin: a central
# (`ndsa`) mostra a taxa em vigor e pede a nova em chat, como o cap das
# profissões.
#
# ## Por que a taxa não reescreve o passado
#
# O imposto é gravado POR VENDA (`sales.tax`). Mudar a taxa muda a próxima
# venda, nunca o extrato de uma venda que já aconteceu — quem pagou 10% pagou
# 10%, e o estorno devolve o valor exato que saiu.
#
# ## Por que o padrão mora no código e não no seed
#
# A linha é do ADMIN, como o interruptor de módulos: banco sem linha = 5%, e o
# seed nunca a sobrescreve. Assim um deploy não desfaz o ajuste.

Feature: Taxa de imposto configurável pelo admin

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: sem ajuste, a taxa é os 5% de sempre
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    When o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    Then a carteira de "Alex" tem 0 NDSCoins
    And a carteira de "Bia" tem 95 NDSCoins
    And o total de NDSCoins no servidor é 95

  Scenario: a central mostra a taxa em vigor
    When o admin "PedroDkk" abre o menu "ndsa"
    Then a resposta é 200
    And o menu aberto tem o item "Taxa de imposto"
    And o lore do item "Taxa de imposto" menciona "5%"

  Scenario: o admin muda a taxa e a venda seguinte já usa a nova
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    When o admin "PedroDkk" abre o menu "ndsa"
    And o admin "PedroDkk" clica no item "Taxa de imposto"
    Then a resposta pede um texto no chat
    And a pergunta espera o texto "5"
    When o admin "PedroDkk" responde o texto "10"
    Then a resposta é ok
    And a mensagem menciona "10%"
    # A central redesenha com o valor novo, sem sair do lugar.
    And o menu aberto é "ndsa"
    And o lore do item "Taxa de imposto" menciona "10%"
    # "Quem mudou o imposto?" é pergunta que a trilha responde.
    And o diário registra uma alteração em "server_settings"
    When o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    Then a carteira de "Alex" tem 0 NDSCoins
    And a carteira de "Bia" tem 90 NDSCoins
    And o total de NDSCoins no servidor é 90
    When o jogador "Bia" abre o menu "ledger"
    Then o lore do item "Imposto da venda" menciona "10 NDSC"

  Scenario: taxa zero isenta a venda, e o admin pode voltar atrás
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    When o admin "PedroDkk" abre o menu "ndsa"
    And o admin "PedroDkk" clica no item "Taxa de imposto"
    And o admin "PedroDkk" responde o texto "0"
    Then a resposta é ok
    And a mensagem menciona "isenta"
    When o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    Then a carteira de "Bia" tem 100 NDSCoins
    And o total de NDSCoins no servidor é 100
    # Voltar para 5% volta a cobrar: o ajuste não é de uma vez só.
    When o admin "PedroDkk" abre o menu "ndsa"
    And o admin "PedroDkk" clica no item "Taxa de imposto"
    And o admin "PedroDkk" responde o texto "5"
    Then a resposta é ok
    And o lore do item "Taxa de imposto" menciona "5%"

  Scenario: uma venda antiga guarda o imposto que pagou
    Given o jogador "Alex" tem 200 NDSCoins
    And o jogador "Bia" anunciou 1 unidades de "gunpowder" a 100 NDSCoins cada
    When o admin "PedroDkk" abre o menu "ndsa"
    And o admin "PedroDkk" clica no item "Taxa de imposto"
    And o admin "PedroDkk" responde o texto "10"
    And o jogador "Alex" compra 1 unidades de "gunpowder" de "Bia"
    # A taxa cai para zero DEPOIS da venda: o extrato não pode reescrever
    # o imposto que já saiu de circulação.
    When o admin "PedroDkk" abre o menu "ndsa"
    And o admin "PedroDkk" clica no item "Taxa de imposto"
    And o admin "PedroDkk" responde o texto "0"
    And o jogador "Bia" abre o menu "ledger"
    Then o lore do item "Imposto da venda" menciona "10 NDSC"
    And o lore do item "gunpowder" menciona "90 NDSC"

  Scenario Outline: um valor inválido é recusado sem mudar a taxa
    When o admin "PedroDkk" abre o menu "ndsa"
    And o admin "PedroDkk" clica no item "Taxa de imposto"
    And o admin "PedroDkk" responde o texto "<valor>"
    Then a resposta não é ok
    And a mensagem menciona "entre 0 e 100"
    # O ajuste continua o de antes: nada foi gravado.
    And a taxa de imposto configurada é "5"
    And o lore do item "Taxa de imposto" menciona "5%"

    Examples:
      | valor |
      | -1    |
      | 101   |
      | abc   |
      | 10,5  |
      | 5%    |

  Scenario: jogador comum não vê nem muda a taxa
    When o jogador "Alex" abre o menu "ndsa"
    Then a resposta é 403
    When o jogador "Alex" tenta clicar na chave "shop.admin.tax" do menu "ndsa"
    Then a resposta não é ok
    And a mensagem menciona "permissão"
