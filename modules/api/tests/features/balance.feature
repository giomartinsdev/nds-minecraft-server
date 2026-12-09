# language: pt
Funcionalidade: Saldo das carteiras para o placar lateral

  O placar lateral do servidor mostra, a cada segundo, a coin de quem está
  online. Um placar desenha uma vez por segundo (ou mais), para cada jogador
  online — e o número precisa ser o mesmo para todos que olham naquele instante.

  ## Por que o agregado, e não uma rota por jogador

  A pergunta que o placar faz é sempre a mesma: "quanto tem cada um?". Uma rota
  que recebe uma lista de UUIDs devolve exatamente o que o placar precisa desenhar
  e nada mais. A alternativa — N chamadas de uma rota por jogador — multiplica o
  RTT pelo número de online e faz o placar mostrar instantes diferentes para cada
  linha.

  ## Por que o resultado é cacheado

  O número muda quando ALGUÉM ganha ou gasta uma coin, não quando o relógio anda.
  Consultar o Postgres a cada segundo para responder o mesmo é desperdício puro.
  O cache do Redis guarda o agregado por poucos segundos e é invalidado no
  instante em que uma carteira muda — o placar nunca mostra um saldo velho depois
  de uma compra.

  ## Por que o cache é opcional

  Sem Redis configurado a rota continua respondendo, lendo direto do Postgres. Um
  placar que cai porque o cache caiu seria pior do que o placar sem cache: o cache
  é uma otimização, nunca uma dependência de disponibilidade.

  Cenário: o placar lê o saldo de todos os jogadores pedidos
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 1234 coins
    E a carteira de "Bia" tem 56 coins
    Quando o plugin pede o saldo das carteiras de "Alex" e "Bia"
    Então a resposta é 200
    E o saldo de "Alex" na resposta é 1234
    E o saldo de "Bia" na resposta é 56

  Cenário: jogador sem carteira aparece com zero
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 10 coins
    Quando o plugin pede o saldo das carteiras de "Alex" e "Caio"
    Então a resposta é 200
    E o saldo de "Caio" na resposta é 0
    E a resposta tem 2 carteiras

  Cenário: lista vazia responde vazio, não erro
    Dado um servidor de teste com o seed aplicado
    Quando o plugin pede o saldo das carteiras de ninguém
    Então a resposta é 200
    E a resposta tem 0 carteiras

  Cenário: sem a chave da API a rota é recusada
    Dado um servidor de teste com o seed aplicado
    Quando o plugin pede o saldo das carteiras sem a chave
    Então a resposta é 401

  Cenário: UUID inválido é recusado
    Dado um servidor de teste com o seed aplicado
    Quando o plugin pede o saldo da carteira do UUID "nao-e-um-uuid"
    Então a resposta é 400
    E a mensagem menciona "uuid"

  Cenário: uuid repetido não aparece duas vezes
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 77 coins
    Quando o plugin pede o saldo das carteiras de "Alex" e "Alex"
    Então a resposta é 200
    E a resposta tem 1 carteira

  Cenário: o resultado fica em cache entre leituras
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 500 coins
    Quando o plugin pede o saldo das carteiras de "Alex"
    Então a resposta é 200
    E o saldo de "Alex" na resposta é 500
    Quando o plugin pede o saldo das carteiras de "Alex" de novo
    Então a resposta é 200
    E o saldo de "Alex" na resposta é 500
    E a segunda leitura não foi ao banco

  Cenário: uma compra invalida o cache na hora
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 500 coins
    Quando o plugin pede o saldo das carteiras de "Alex"
    Então o saldo de "Alex" na resposta é 500
    Quando a carteira de "Alex" passa a ter 400 coins
    E o plugin pede o saldo das carteiras de "Alex" de novo
    Então o saldo de "Alex" na resposta é 400

  Cenário: sem Redis a rota continua respondendo
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 321 coins
    Quando o plugin pede o saldo das carteiras de "Alex" sem cache
    Então a resposta é 200
    E o saldo de "Alex" na resposta é 321
