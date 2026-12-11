# language: pt
Funcionalidade: Persistência do NDSHearts pela API

  O NDSHearts continua sendo o dono da regra: ele decide posse, progresso e
  recarga. A API é um espelho BURRO dessas três coisas, para o servidor de jogo
  que roda fora do cluster e não alcança o Postgres. Quem lê o retrato da coleção
  continua sendo o menu, com o payload que o plugin manda — estas rotas nunca
  viram uma segunda fonte de verdade.

  Cenário: a posse gravada volta na lista de donos
    Quando o plugin grava que o coração "zombie" é do jogador "Alex"
    E a API devolve os donos dos corações
    Então a resposta é 200
    E a lista contém o coração "zombie" do jogador "Alex"

  Cenário: gravar a mesma posse duas vezes não duplica
    Quando o plugin grava que o coração "zombie" é do jogador "Alex"
    E o plugin grava de novo que o coração "zombie" é do jogador "Alex"
    E a API devolve os donos dos corações
    Então a lista tem 1 coração

  Cenário: tirar um coração de quem não é dono não apaga nada
    Dado o coração "zombie" é do jogador "Alex"
    Quando o plugin tenta tirar o coração "zombie" do jogador "Bia"
    Então a API não apagou nada
    E a lista contém o coração "zombie" do jogador "Alex"

  Cenário: apagar todos os corações de um jogador remove só os dele
    Dado o coração "zombie" é do jogador "Alex"
    E o coração "blaze" é do jogador "Bia"
    Quando o plugin apaga todos os corações do jogador "Alex"
    Então a API apagou 1 coração
    E a lista contém o coração "blaze" do jogador "Bia"
    E a lista não contém o coração "zombie"

  Cenário: o contador de trocas sobrevive ao coração voltar ao pool
    Dado o coração "zombie" é do jogador "Alex" com 5 trocas
    Quando o plugin tenta tirar o coração "zombie" do jogador "Alex"
    E o plugin grava que o coração "zombie" é do jogador "Bia"
    E a API devolve os donos dos corações
    Então a lista mostra o coração "zombie" do jogador "Bia" com 5 trocas

  Cenário: o progresso é um upsert por jogador e kind
    Quando o plugin grava o progresso 7 do jogador "Alex" no coração "zombie"
    E o plugin grava o progresso 9 do jogador "Alex" no coração "zombie"
    E a API devolve o progresso do jogador "Alex"
    Então a resposta é 200
    E o progresso do coração "zombie" é 9

  Cenário: progresso negativo é recusado
    Quando o plugin tenta gravar o progresso -1 do jogador "Alex" no coração "zombie"
    Então a resposta é 400

  Cenário: a recarga volta e é atualizada
    Quando o plugin grava a recarga 1000 do jogador "Alex" na habilidade "burst"
    E o plugin grava a recarga 2000 do jogador "Alex" na habilidade "burst"
    E a API devolve a recarga do jogador "Alex" na habilidade "burst"
    Então a resposta é 200
    E a recarga é 2000

  Cenário: o join carrega todas as recargas do jogador
    Quando o plugin grava a recarga 1000 do jogador "Alex" na habilidade "burst"
    E o plugin grava a recarga 2000 do jogador "Alex" na habilidade "echo"
    E a API devolve todas as recargas do jogador "Alex"
    Então a resposta é 200
    E a recarga da habilidade "burst" é 1000
    E a recarga da habilidade "echo" é 2000

  Cenário: uuid inválido é recusado
    Quando o plugin grava que o coração "zombie" é do uuid "nao-e-uuid"
    Então a resposta é 400

  Cenário: sem a chave a rota responde 401
    Quando a API recebe um pedido de donos sem a chave
    Então a resposta é 401
