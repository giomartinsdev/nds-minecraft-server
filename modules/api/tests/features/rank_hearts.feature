# language: pt
Funcionalidade: Placar de corações

  A posse dos corações vive no Postgres (`nds_hearts_owners`): o plugin espelha
  cada mudança, então o Placar ranqueia quem está offline também. O que só o
  mundo sabe — quais estão ATIVOS, quais estão SELADOS e o bônus de vida — chega
  no retrato do plugin e aparece na linha de quem está online.

  ## Por que este eixo não é um `rank_*` do módulo de estatísticas

  Os outros eixos leem o cache `player_stats`, que só conhece quem abriu o
  perfil. A posse de corações já é uma tabela de verdade, escrita pelo plugin a
  cada mudança: o ranking dela não é um retrato do último perfil, é a posse
  atual. Por isso a linha de um jogador offline continua certa.

  Contexto:
    Dado um servidor de teste com o seed aplicado
    E o módulo "hearts" está ligado

  Cenário: o placar abre o ranking de corações
    Quando o jogador "Alex" abre o menu "ranks"
    Então o menu aberto tem o item "Corações"
    Quando o jogador "Alex" clica no item "Corações"
    Então o menu aberto é "rank_hearts"
    E o menu aberto tem o item "Voltar"

  Cenário: o ranking conta os corações e ordena do maior para o menor
    Dado que "Bia" tem os corações "zombie, blaze, creeper"
    E que "Alex" tem os corações "skeleton"
    E que "PedroDkk" não tem coração nenhum
    Quando o jogador "Alex" abre o menu "rank_hearts"
    Então o item do slot 10 é "Bia"
    E o lore do item "Bia" menciona "Corações: 3"
    E o item do slot 16 é "Alex"
    E o lore do item "Alex" menciona "Corações: 1"
    E o lore do item "Alex" menciona "Este é você."
    E o menu aberto não tem o item "PedroDkk"

  Cenário: o retrato acrescenta ativos, selados e bônus de vida
    Dado que "Bia" tem os corações "zombie, blaze, creeper"
    Quando o jogador "Alex" abre o menu "rank_hearts" com o retrato
    Então o lore do item "Bia" menciona "Corações: 3"
    E o lore do item "Bia" menciona "Ativos: 1"
    E o lore do item "Bia" menciona "Selados: 2"
    E o lore do item "Bia" menciona "Bônus: +2 HP"

  Cenário: um placar sem coração nenhum é um aviso
    Quando o jogador "Alex" abre o menu "rank_hearts"
    Então o menu aberto tem o item "Ninguém ainda"
    E o lore do item "Ninguém ainda" menciona "Nenhum coração saiu"

  Cenário: o placar de corações pagina e volta
    Dado "40" jogadores têm corações
    Quando o jogador "Alex" abre o menu "rank_hearts"
    Então o menu aberto tem "28" jogadores no placar de corações
    E o item do slot 52 é "Próxima página"
    E o item do slot 52 usa um banner de controle
    Quando o jogador "Alex" clica no item "Próxima página"
    Então o menu aberto é "rank_hearts:2"
    E o menu aberto tem "12" jogadores no placar de corações
    E o menu aberto não tem o item "Próxima página"
    E o item do slot 51 é "Página anterior"
    E o item do slot 51 usa um banner de controle
    Quando o jogador "Alex" clica no item "Página anterior"
    Então o menu aberto é "rank_hearts"
    E o menu aberto tem "28" jogadores no placar de corações
