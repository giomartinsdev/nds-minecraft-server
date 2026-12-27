# language: pt
Funcionalidade: Pix entre jogadores

  O saldo mora no Postgres e a carteira é uma linha só. Um Pix é uma
  transferência atômica: o débito de quem envia e o crédito de quem recebe
  acontecem na MESMA transação. O registro da transferência é também a chave de
  idempotência — responder o mesmo prompt duas vezes não move o dinheiro duas
  vezes.

  ## Por que o destinatário vem da lista de online

  O menu não conhece UUID: quem conhece o mundo é o plugin, e ele manda o elenco
  online no retrato de corações que já viaja no clique da home. Escolher da
  lista evita pedir um nome digitado e transformar "Bia" em "bia" ou em jogador
  nenhum. Mesmo assim, o Pix não exige que o destino continue online: o dinheiro
  cai na carteira e espera por ele.

  ## Por que o valor é um prompt

  Um clique não carrega quantidade. O prompt devolve o texto digitado e a API
  valida antes de abrir a transação: zero, negativo, texto e saldo insuficiente
  são recusados sem tocar em carteira nenhuma.

  Contexto:
    Dado um servidor de teste com o seed aplicado
    E o módulo "pix" está ligado

  Cenário: o Pix tem uma porta só, dentro da NDSCoin
    Quando o jogador "Alex" abre o menu "nds"
    Então o menu aberto não tem a chave "main.pix"
    E o menu aberto não tem o item "Pix"
    Quando o jogador "Alex" abre o menu "ndscoin"
    Então o menu aberto tem a chave "ndscoin.pix"
    E o item do slot 22 é "Enviar Pix"
    E o slot 20 tem uma missão semanal

  Cenário: num banco já semeado, o Pix sai da home e vai para o centro da NDSCoin
    # O dev foi semeado com o Pix na home (slot 22) e a porta da NDSCoin na
    # coluna da esquerda (slot 20). O seed roda em todo boot: o DELETE por
    # chave e o INSERT por slot levam a mudança sem apagar a edição de texto.
    Dado um banco com o Pix na home e a porta da NDSCoin na coluna da esquerda
    Quando o servidor sobe e aplica o seed de novo
    E o jogador "Alex" abre o menu "nds"
    Então o menu aberto não tem a chave "main.pix"
    E o menu aberto não tem o item "Guildas"
    Quando o jogador "Alex" abre o menu "ndscoin"
    Então o item do slot 22 é "Enviar Pix"
    E o slot 20 tem uma missão semanal

  Cenário: o Pix abre a lista de quem está online, sem o próprio jogador
    Dado a carteira de "Alex" tem 500 coins
    Quando o jogador "Alex" abre o pix
    Então a resposta é ok
    E o menu aberto é "pix"
    E o menu aberto tem o item "Bia"
    E o menu aberto tem o item "PedroDkk"
    E o menu aberto não tem o item "Alex"
    E o lore do item "Bia" menciona "Saldo: 0 NDSC"
    E o lore do item "Pix" menciona "Seu saldo: 500 NDSC"

  Cenário: um Pix debita quem envia e credita quem recebe
    Dado a carteira de "Alex" tem 500 coins
    E a carteira de "Bia" tem 50 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    Então o pix pede o valor para "Bia"
    Quando o jogador "Alex" responde o texto "120"
    Então a resposta é ok
    E a mensagem menciona "Pix enviado"
    E a carteira de "Alex" no banco tem 380 coins
    E a carteira de "Bia" no banco tem 170 coins
    E o banco registrou 1 pix

  Cenário: quem recebe fica sabendo do Pix no chat
    # O clique devolve mensagem só para QUEM enviou. Sem aviso, quem recebe vê a
    # carteira engordar sem saber de onde veio o dinheiro. O aviso é PRIVADO: o
    # valor de um Pix é assunto de duas pessoas, não notícia do servidor.
    Dado a carteira de "Alex" tem 500 coins
    E a carteira de "Bia" tem 50 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Alex" responde o texto "120"
    Então a resposta é ok
    E o chat recebe um aviso privado para "Bia"
    E o aviso menciona "120 NDSC"
    E o aviso menciona "Alex"
    E o aviso menciona "170 NDSC"

  Cenário: quem recebe não precisa ter carteira ainda
    Dado a carteira de "Alex" tem 100 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Alex" responde o texto "40"
    Então a resposta é ok
    E a carteira de "Bia" no banco tem 40 coins
    E o banco registrou 1 pix

  Cenário: saldo insuficiente não move dinheiro
    Dado a carteira de "Alex" tem 30 coins
    E a carteira de "Bia" tem 10 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Alex" responde o texto "100"
    Então a resposta não é ok
    E a mensagem menciona "saldo"
    E a carteira de "Alex" no banco tem 30 coins
    E a carteira de "Bia" no banco tem 10 coins
    E o banco registrou 0 pix

  Esquema do Cenário: valores inválidos não movem nada
    Dado a carteira de "Alex" tem 100 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Alex" responde o texto "<valor>"
    Então a resposta não é ok
    E a mensagem menciona "valor"
    E a carteira de "Alex" no banco tem 100 coins
    E o banco registrou 0 pix

    Exemplos:
      | valor |
      | 0     |
      | -3    |
      | abc   |
      | 10.5  |

  Cenário: não dá para mandar para si mesmo
    Dado a carteira de "Alex" tem 100 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" clica na chave "pix.send.11111111-1111-1111-1111-111111111111.Alex" no pix
    Então a resposta não é ok
    E a mensagem menciona "si mesmo"
    E a carteira de "Alex" no banco tem 100 coins

  Cenário: repetir a mesma resposta não paga duas vezes
    Dado a carteira de "Alex" tem 100 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Alex" responde o texto "40" duas vezes
    Então a resposta é ok
    E a mensagem menciona "já"
    # O aviso saiu na PRIMEIRA resposta. Repetir a resposta não paga de novo nem
    # avisa de novo: o destinatário veria o mesmo Pix duas vezes.
    E o chat não recebe aviso para "Bia"
    E a carteira de "Alex" no banco tem 60 coins
    E a carteira de "Bia" no banco tem 40 coins
    E o banco registrou 1 pix

  Cenário: o destinatário que saiu do servidor continua recebendo
    Dado a carteira de "Alex" tem 100 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Bia" sai do servidor
    E o jogador "Alex" responde o texto "25"
    Então a resposta é ok
    E a carteira de "Bia" no banco tem 25 coins
    # O aviso é montado mesmo com ela offline: `execute as` sobre um seletor
    # vazio roda zero vezes e fica quieto, em vez de o Pix falhar por causa do
    # chat.
    E o chat recebe um aviso privado para "Bia"

  Cenário: a porta da NDSCoin não desenha corações, mas a lista não pode ficar vazia
    # O clique que ABRE o Pix sai da NDSCoin — e a NDSCoin não é tela de
    # corações, então o plugin não manda o retrato nesse clique. Sem o retrato a
    # lista viria vazia e o Pix diria "Ninguém online" com o servidor cheio.
    # A API lembra o último retrato que AQUELE jogador mandou (o clique
    # anterior, no menu) e usa na lista.
    Dado a carteira de "Alex" tem 500 coins
    Quando o jogador "Alex" abre o pix pelo menu sem retrato na porta
    Então a resposta é ok
    E o menu aberto é "pix"
    E o menu aberto tem o item "Bia"
    E o menu aberto tem o item "PedroDkk"

  Cenário: ninguém online é um aviso, não uma lista vazia
    Quando o jogador "Alex" abre o pix sem ninguém online
    Então o menu aberto tem o item "Ninguém online"
    E o menu aberto não tem o item "Bia"
    E o menu aberto não tem o item "PedroDkk"

  Cenário: a lista pagina quando há mais jogadores que a grade
    Quando o jogador "Alex" abre o pix com 40 jogadores online
    Então o menu aberto tem a chave "pix.page.next"
    E o menu aberto não tem a chave "pix.page.prev"
    Quando o jogador "Alex" clica no item "Próxima página" no pix
    Então o menu aberto é "pix:2"
    E o menu aberto tem a chave "pix.page.prev"

  Cenário: o Pix volta para a NDSCoin, não para a home
    # O Pix abriu de dentro da NDSCoin: "Voltar" desfaz um passo, não pula para
    # o menu do servidor. Sair do menu é o "Fechar".
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" clica no item "Voltar"
    Então o menu aberto é "ndscoin"

  Cenário: o módulo desligado some da NDSCoin
    Dado o módulo "pix" está desligado
    Quando o jogador "Alex" abre o menu "ndscoin"
    Então o menu aberto não tem a chave "ndscoin.pix"
    E o item do slot 22 é vidro
    Quando o jogador "Alex" abre o menu "pix"
    Então o menu aberto tem o item "Módulo desligado"

  Cenário: o extrato mostra os dois lados do Pix
    Dado a carteira de "Alex" tem 100 coins
    Quando o jogador "Alex" abre o pix
    E o jogador "Alex" escolhe "Bia" no pix
    E o jogador "Alex" responde o texto "40"
    Então a resposta é ok
    Quando o jogador "Alex" abre o menu "ledger"
    Então o menu aberto tem o item "Pix enviado"
    E o lore do item "Pix enviado" menciona "Para: Bia"
    Quando o jogador "Bia" abre o menu "ledger"
    Então o menu aberto tem o item "Pix recebido"
    E o lore do item "Pix recebido" menciona "De: Alex"
