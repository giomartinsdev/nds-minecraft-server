# language: pt
Funcionalidade: Estatísticas de todos os jogadores, enviadas em lote pelo CronJob

  O placar lê o cache `player_stats`, e hoje esse cache só aprende sobre um
  jogador quando ELE abre o próprio perfil. Quem nunca abre o perfil fica fora do
  ranking para sempre — o placar mostra três nomes de um servidor com cinquenta.

  O `stats-sweep` (um CronJob) resolve isso sem tocar no servidor de jogo: ele lê
  os arquivos que o Paper JÁ grava em `world/players/stats/*.json`, no mesmo PVC,
  montado read-only. Não há RCON, não há plugin, não há thread do servidor
  envolvida — se o CronJob morrer, o jogo não sente.

  ## Por que em lote, e não uma requisição por jogador

  Cinquenta jogadores são cinquenta round trips a cada 15 minutos, e cinquenta
  transações para gravar o que é um único retrato. Um lote é uma transação: ou o
  retrato inteiro entra, ou nada entra e a próxima execução tenta de novo.

  ## Por que só o que mudou

  A maioria dos arquivos não muda entre duas execuções (quem não jogou continua
  igual). O job manda o retrato inteiro — decidir "mudou" no job exigiria baixar
  o estado atual da API primeiro, o que dobra a conversa para economizar uma
  escrita que o Postgres já resolve com `WHERE ... IS DISTINCT FROM`.

  Cenário: o lote grava o retrato de todo mundo
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia o retrato de "Alex" com 3600 segundos jogados
    E o CronJob envia o retrato de "Bia" com 7200 segundos jogados
    Então a resposta é 200
    E o retrato gravado de "Alex" tem 3600 segundos jogados
    E o retrato gravado de "Bia" tem 7200 segundos jogados

  Cenário: o ranking passa a incluir quem nunca abriu o perfil
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia o retrato de "Alex" com 100 segundos jogados
    E o CronJob envia o retrato de "Bia" com 900 segundos jogados
    Então o ranking de tempo jogado começa com "Bia"

  Cenário: um retrato novo substitui o antigo, não soma
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia o retrato de "Alex" com 500 segundos jogados
    E o CronJob envia o retrato de "Alex" com 900 segundos jogados
    Então o retrato gravado de "Alex" tem 900 segundos jogados

  Cenário: um número que não muda não vira escrita nova
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia o retrato de "Alex" com 500 segundos jogados
    Então o retrato foi atualizado
    Quando o CronJob envia o MESMO retrato de "Alex"
    Então o retrato não foi atualizado

  Cenário: lote vazio responde 200, não erro
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia um lote sem jogador
    Então a resposta é 200
    E a resposta tem 0 jogadores

  Cenário: lote sem a chave da API é recusado
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia um lote sem a chave
    Então a resposta é 401

  Cenário: UUID inválido derruba o lote inteiro
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia um lote com o UUID "nao-e-um-uuid"
    Então a resposta é 400
    E a mensagem menciona "uuid"

  Cenário: jogador sem nome é recusado
    Dado um servidor de teste com o seed aplicado
    Quando o CronJob envia um lote com um jogador sem nome
    Então a resposta é 400
    E a mensagem menciona "nome"
