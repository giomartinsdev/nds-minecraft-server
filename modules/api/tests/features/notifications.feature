Feature: Notificações ao vivo

  A caixa de entrada guarda o histórico; a notificação é o AVISO que chega sem
  abrir o `/nds`. O plugin pergunta à API, a cada 3 segundos, o que aconteceu
  para cada jogador online desde o último aviso. A resposta é DERIVADA das
  mesmas tabelas da caixa (venda, compra, Pix, missão, diária, boas-vindas,
  enquete encerrada), mais os avisos que o admin manda pela central e os
  convites de guilda.

  O jogador não configura mais o que recebe: a tela "Notificações" abre já
  mostrando as notificações recentes (vendas, compras, Pix, missões, diárias,
  boas-vindas, enquetes encerradas, ordens, avisos e guildas), mais recentes
  primeiro, só para leitura. Os avisos chegam ao jogo pela Action Bar.

  O `desde` viaja no pedido do plugin, não numa tabela de cursor: o API é uma
  leitura pura, e a marca de "até aqui eu já avisei" mora na memória de quem
  avisa. Reiniciar o plugin não perde a caixa; no máximo repete um aviso.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a home leva à tela de notificações
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Notificações"
    When o jogador "Alex" clica no item "Notificações"
    Then o menu aberto é "notifications"
    And o menu aberto tem o item "Notificações"

  Scenario: a tela abre direto com as notificações recentes
    Given a caixa de "Alex" foi lida há "10" minutos
    And "Bia" fez um Pix de 30 NDSC para "Alex"
    And a venda de "Alex" para "Bia" aconteceu há "0" dias
    When o jogador "Alex" abre o menu "notifications"
    Then o menu aberto tem o item "Pix recebido"
    And o lore do item "Pix recebido" menciona "Bia te enviou 30 NDSC"
    And o menu aberto tem o item "Diamond"
    And o menu aberto não tem o item "Ligar tudo"
    And o menu aberto não tem o item "Vendas"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: a tela vazia diz que está tudo em dia
    When o jogador "Alex" abre o menu "notifications"
    Then o menu aberto tem o item "Tudo em dia"
    And o menu aberto tem o item "Caixa de entrada"

  Scenario: o feed entrega a venda, a compra e o Pix recentes
    Given a caixa de "Alex" foi lida há "10" minutos
    And a venda de "Alex" para "Bia" aconteceu há "0" dias
    And "Bia" fez um Pix de 30 NDSC para "Alex"
    Then o feed de notificações de "Alex" tem um evento do tipo "sale"
    And o feed de notificações de "Alex" tem um evento do tipo "pix_in"

  Scenario: o feed respeita o "desde" que o plugin manda
    # O aviso de hoje já foi dado: a venda de três dias atrás não volta.
    Given a venda de "Alex" para "Bia" aconteceu há "3" dias
    And o último aviso de "Alex" foi há "1" minuto
    Then o feed de notificações de "Alex" tem "0" eventos

  Scenario: sem aviso antigo o feed também não despeja a caixa inteira
    Given a venda de "Alex" para "Bia" aconteceu há "3" dias
    Then o feed de notificações de "Alex" tem um evento do tipo "sale"
    When o último aviso de "Alex" foi há "1" minuto
    Then o feed de notificações de "Alex" tem "0" eventos

  Scenario: o primeiro poll do dia já registra a linha de base
    # O jogador não precisa abrir a NDSCoin para as missões começarem a contar:
    # o primeiro retrato online do dia grava a linha de base (dia e semana).
    Given a caixa de "Alex" foi lida há "10" minutos
    And o feed de "Alex" carrega o retrato zerado
    And o feed de notificações de "Alex" tem "0" eventos
    And o feed de "Alex" carrega a missão 1 cumprida
    Then o feed de notificações de "Alex" tem um evento da missão "1"
    And a carteira de "Alex" recebeu a recompensa da missão 1

  Scenario: a missão cumprida paga e avisa automaticamente
    # A missão vira notícia no INSTANTE em que fica completa: o plugin manda o
    # retrato da missão em cada poll, o NDSCoin paga sozinho e a caixa deriva o
    # aviso da linha de claim. Ninguém precisa clicar em resgatar.
    Given a caixa de "Alex" foi lida há "10" minutos
    And as missões de "Alex" começam a contar agora
    And o feed de "Alex" carrega a missão 1 cumprida
    Then o feed de notificações de "Alex" tem um evento do tipo "mission"
    And o feed de notificações de "Alex" tem um evento da missão "1"
    And a carteira de "Alex" recebeu a recompensa da missão 1
    When o saldo de "Alex" é anotado
    And o feed de "Alex" carrega a missão 1 cumprida
    Then a missão 1 de "Alex" não foi paga duas vezes
    And o saldo de "Alex" continua igual

  Scenario: sem o retrato da missão o feed não inventa missão completa
    Given a caixa de "Alex" foi lida há "10" minutos
    And as missões de "Alex" começam a contar agora
    Then o feed de notificações de "Alex" tem "0" eventos

  Scenario: o pedido atendido avisa para resgatar direto na mochila
    Given a caixa de "Alex" foi lida há "10" minutos
    And o jogador "Alex" tem 1000 NDSCoins
    And o jogador "Alex" tem um pedido aberto de 10 "DIAMOND" a 25 NDSCoins cada
    When o jogador "Bia" atende o pedido de "Alex" pelo baú com 10 "DIAMOND"
    Then a resposta é ok
    And o feed de notificações de "Alex" tem um evento do tipo "order"
    And o feed de notificações de "Bia" não tem um evento do tipo "order"
    When o jogador "Alex" abre o menu "notifications"
    Then o menu aberto tem o item "Pedido atendido"
    And o lore do item "Pedido atendido" menciona "resgate"

  Scenario: o aviso do admin também chega ao feed sem preferências
    Given a caixa de "Alex" foi lida há "10" minutos
    When o admin "PedroDkk" manda o aviso "Servidor reinicia às 20h" para todos
    Then o feed de notificações de "Alex" tem o aviso "Servidor reinicia às 20h"

  Scenario: o admin manda um aviso para todos
    Given a caixa de "Alex" foi lida há "10" minutos
    When o admin "PedroDkk" manda o aviso "Servidor reinicia às 20h" para todos
    Then a resposta é ok
    And o feed de notificações de "Alex" tem o aviso "Servidor reinicia às 20h"
    And o feed de notificações de "Bia" tem o aviso "Servidor reinicia às 20h"

  Scenario: o aviso do admin também entra na caixa de entrada
    Given a caixa de "Alex" foi lida há "10" minutos
    When o admin "PedroDkk" manda o aviso "Evento de sábado" para todos
    And o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Aviso do servidor"
    And o lore do item "Aviso do servidor" menciona "Evento de sábado"

  Scenario: o aviso pode ser para um jogador só
    Given o jogador "Bia" tem 0 NDSCoins
    When o admin "PedroDkk" manda o aviso "Você ganhou um prêmio" para "Bia"
    Then o feed de notificações de "Bia" tem o aviso "Você ganhou um prêmio"
    And o feed de notificações de "Alex" não tem o aviso "Você ganhou um prêmio"

  Scenario: o aviso para um jogador é escolhido pela cabeça
    # Escolher uma pessoa é um clique de CABEÇA, como no Pix: o admin não
    # precisa saber o nome de quem está online.
    Given estão online os jogadores "Bia"
    When o admin "PedroDkk" abre o menu "admin_notices"
    And o admin "PedroDkk" clica no item "Avisar jogador"
    Then o menu aberto começa com "notice_pick"
    And o menu aberto tem o item "Bia"
    And o item "Bia" tem a cabeça de "Bia"
    When o admin "PedroDkk" clica no item "Bia"
    Then a resposta pede um texto no chat
    When o admin "PedroDkk" responde o texto "Você ganhou um prêmio"
    Then a resposta é ok
    And o feed de notificações de "Bia" tem o aviso "Você ganhou um prêmio"

  Scenario: o seletor de aviso mostra quem está online, sem o próprio admin
    Given estão online os jogadores "PedroDkk, Bia"
    When o admin "PedroDkk" abre o menu "admin_notices"
    And o admin "PedroDkk" clica no item "Avisar jogador"
    Then o menu aberto tem o item "Bia"
    And o menu aberto não tem o item "PedroDkk"

  Scenario: sem ninguém online o seletor de aviso avisa e guarda o nome digitado
    When o admin "PedroDkk" abre o menu "admin_notices"
    And o admin "PedroDkk" clica no item "Avisar jogador"
    Then o menu aberto começa com "notice_pick"
    And o menu aberto tem o item "Ninguém online"
    And o menu aberto tem o item "Digitar nome"
    When o admin "PedroDkk" clica no item "Digitar nome"
    Then a resposta pede um texto no chat

  Scenario: avisar um jogador que não existe falha com frase
    When o admin "PedroDkk" manda o aviso "Oi" para "Fantasma"
    Then a resposta não é ok
    And a mensagem menciona "não encontrei"

  Scenario: a tela de avisos é do admin
    When o jogador "Alex" abre o menu "admin_notices"
    Then a resposta é 403
    When o admin "PedroDkk" abre o menu "ndsa"
    Then o menu aberto tem o item "Avisos"
    When o admin "PedroDkk" clica no item "Avisos"
    Then o menu aberto é "admin_notices"
    And o menu aberto tem o item "Avisar todos"
    And o menu aberto tem o item "Avisar jogador"

  Scenario: o convite de guilda chega como notificação
    Given a guilda "Lobos" com a tag "LOB" do dono "Caio"
    And um convite da guilda "Lobos" para "Alex"
    Then o feed de notificações de "Alex" tem um evento do tipo "guild"
    And o lore do evento de guilda menciona "Lobos"

  Scenario: a home tem um sino só — a caixa de entrada mora dentro
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Notificações"
    And o menu aberto não tem o item "Caixa de entrada"

  Scenario: a caixa de entrada é uma linha da tela de notificações
    When o jogador "Alex" abre o menu "notifications"
    Then o menu aberto tem o item "Caixa de entrada"
    When o jogador "Alex" clica no item "Caixa de entrada"
    Then o menu aberto é "inbox"
    When o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é "notifications"

  Scenario: desligar o módulo inteiro cala o feed
    Given o módulo "notifications" está desligado
    And a caixa de "Alex" foi lida há "10" minutos
    And a venda de "Alex" para "Bia" aconteceu há "0" dias
    Then o feed de notificações de "Alex" tem "0" eventos
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem o item "Notificações"
