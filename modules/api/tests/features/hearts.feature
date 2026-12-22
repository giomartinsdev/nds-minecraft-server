# language: pt
Funcionalidade: Corações desenhados pela API

  O catálogo e a posse vivem no NDSHearts, que vê o mob que morre e o jogador que
  leva o golpe. A API não tem como ler nada disso: ela DESENHA o retrato que o
  plugin manda no request. E toda mudança volta como uma LINHA — `hearts ...` —
  que o jar aplica. Um clique que não produz linha não mudou nada no mundo.

  Contexto:
    Dado um servidor de teste com o seed aplicado
    E o módulo "hearts" está ligado

  Cenário: a porta de corações some com o módulo desligado
    Dado o módulo "hearts" está desligado
    Quando o jogador "Alex" abre o menu "nds"
    Então o menu aberto não tem a chave "main.hearts"

  Cenário: a porta de admin some com o módulo desligado
    Dado o módulo "hearts" está desligado
    Quando o admin "PedroDkk" abre o menu "ndsa"
    Então o menu aberto não tem a chave "admin.hearts"

  Cenário: a porta de corações da home usa o mesmo coração do pack
    Quando o jogador "Alex" abre o menu "nds"
    Então o item chamado "Corações" usa o modelo "icons/coracao_central"
    E o modelo "icons/coracao_central" existe no resource pack

  Cenário: a coleção desenha o catálogo e a posse do jogador
    Quando o jogador "Alex" abre a coleção de corações
    Então a resposta é 200
    E o menu aberto é "hearts"
    E o item do slot 4 é "Sua coleção"
    E o item chamado "Sua coleção" usa o modelo "icons/coracao_central"
    E o modelo "icons/coracao_central" existe no resource pack
    E o lore do item "Sua coleção" menciona "Corações: 2"
    E o lore do item "Sua coleção" menciona "+4 HP"
    E o menu aberto tem o item "Coração de Zumbi"
    E o menu aberto tem o item "Coração de Blaze"
    E o item chamado "Coração de Zumbi" usa o material "ROTTEN_FLESH"
    # A textura do pack é o desenho do coração; o material continua sendo o
    # fallback de quem joga sem o pack.
    E o item chamado "Coração de Zumbi" usa o modelo "icons/coracao_zumbi"
    E o modelo "icons/coracao_zumbi" existe no resource pack

  Cenário: um coração sem arte no pack mantém o ícone vanilla
    Quando o jogador "Alex" abre a coleção de corações
    Então o item chamado "Coração de Blaze" usa o material "BLAZE_ROD"
    E o item chamado "Coração de Blaze" não usa modelo

  Cenário: um coração que não é seu mostra como conseguir
    Quando o jogador "Alex" abre a coleção de corações
    Então o item chamado "Coração de Creeper" usa o material "GRAY_STAINED_GLASS_PANE"
    E o lore do item "Coração de Creeper" menciona "Mate 3x Creeper"
    E o lore do item "Coração de Creeper" menciona "Chance: 0,05%"
    E o lore do item "Coração de Creeper" menciona "Passiva:"

  Cenário: a página "quem tem" mostra dono, chance e habilidade
    Quando o jogador "Alex" abre a lista "quem tem cada coração"
    Então o item do slot 4 é "Quem tem cada coração"
    E o menu aberto tem o item "Coração de Zumbi"
    E o lore do item "Coração de Zumbi" menciona "Dono: Alex"
    E o lore do item "Coração de Zumbi" menciona "0,25%"
    E o lore do item "Coração de Zumbi" menciona "Como: Mate 10x Zumbi"
    E o lore do item "Coração de Zumbi" menciona "Passiva: Resistência I"
    # Sem dono: o coração está no mundo esperando alguém encontrar.
    E o lore do item "Coração de Creeper" menciona "ninguém"
    E o lore do item "Coração de Creeper" menciona "0,05%"
    E o lore do item "Coração de Creeper" menciona "1 em 2.000"
    E o lore do item "Coração de Creeper" menciona "Passiva: Queda lenta"

  Cenário: o cabeçalho da coleção explica o gatilho uma vez
    Quando o jogador "Alex" abre a coleção de corações
    Então o menu aberto tem o item "Como usar"
    E o lore do item "Como usar" menciona "tecla F"

  Cenário: o coração selado aparece inerte e o clique devolve "hearts ativar"
    Quando o jogador "Alex" abre a coleção de corações com um coração selado
    Então o lore do item "Sua coleção" menciona "Selados: 1"
    E o lore do item "Sua coleção" menciona "11/12"
    E o lore do item "Coração de Creeper" menciona "Selado"
    E o jogador "Alex" clica no item "Coração de Creeper" na coleção de corações
    Então a resposta é ok
    E a resposta devolve o comando "hearts ativar creeper"

  Cenário: um coração ativo não pode ser "ativado" de novo
    Quando o jogador "Alex" abre a coleção de corações com um coração selado
    E o jogador "Alex" clica na chave "hearts.activate.zombie" com o retrato de corações
    Então a resposta menciona "já está ativo"

  Cenário: clicar num selado sem posse não produz comando
    Quando o jogador "Alex" abre a coleção de corações com um coração selado
    E o jogador "Alex" clica na chave "hearts.activate.skeleton" com o retrato de corações
    Então a resposta menciona "não tem mais"

  Cenário: clicar num coração seu abre a lista de quem pode receber
    Quando o jogador "Alex" abre a coleção de corações
    E o jogador "Alex" clica no item "Coração de Zumbi" na coleção de corações
    Então a resposta é ok
    E o menu aberto é "hearts_transfer:zombie"
    E o menu aberto tem o item "Bia"
    E o menu aberto tem o item "PedroDkk"
    E o menu aberto não tem o item "Alex"

  Cenário: o coração vai para quem for escolhido, por linha de comando
    Quando o jogador "Alex" abre a doação do coração "zombie"
    E o jogador "Alex" clica no item "Bia" na coleção de corações
    Então a resposta é ok
    E a resposta devolve o comando "hearts doar zombie Bia"

  Cenário: o coração pode ser anunciado na loja sem virar item
    Quando o jogador "Alex" abre a doação do coração "zombie"
    Então o menu aberto tem a chave "hearts.sell.zombie"
    E o item chamado "Vender na loja" usa o material "EMERALD"
    E o lore do item "Vender na loja" menciona "POSSE"
    E o lore do item "Vender na loja" não menciona "vale"
    E o lore do item "Coração de Zumbi" menciona "Trocas de dono: 1/5"

  Cenário: vender abre a pergunta do preço no chat
    Quando o jogador "Alex" abre a doação do coração "zombie"
    E o jogador "Alex" clica em vender o coração "zombie" na loja
    Então a resposta é ok
    E a resposta pede a pergunta "hearts_price:zombie"
    E a pergunta menciona "preço"

  Cenário: vender um coração que já não é seu não pergunta o preço
    Quando o jogador "Alex" abre a doação do coração "skeleton"
    E o jogador "Alex" clica na chave "hearts.sell.skeleton" com o retrato de corações
    Então a resposta menciona "não tem mais"
    E a resposta não pede texto no chat

  Cenário: sem o handshake do plugin a venda não aparece
    Quando o jogador "Alex" abre a doação do coração "zombie" sem a venda
    Então o menu aberto não tem a chave "hearts.sell.zombie"

  Cenário: depois de cinco trocas o coração só pode ser devolvido ao mundo
    Quando o jogador "Alex" abre a doação de um coração sem trocas restantes
    Então o menu aberto tem a chave "hearts.release.zombie"
    E o menu aberto não tem a chave "hearts.sell.zombie"
    E o menu aberto não tem a chave "hearts.donate.zombie.Bia"
    E o lore do item "Coração de Zumbi" menciona "limite"

  Cenário: abrir mão devolve o coração ao mundo
    Quando o jogador "Alex" abre a doação de um coração sem trocas restantes
    E o jogador "Alex" clica na chave "hearts.release.zombie" com o retrato de corações
    Então a resposta é ok
    E a resposta devolve o comando "hearts abrirmao zombie"

  Cenário: doar um coração que já não é seu é recusado sem comando
    Quando o jogador "Alex" abre a doação do coração "skeleton"
    Então o menu aberto tem o item "Esse coração não está com você"
    E o menu aberto não tem a chave "hearts.donate.skeleton.Bia"

  Cenário: jogador offline não recebe o coração
    Quando o jogador "Alex" abre a doação do coração "zombie"
    E o jogador "Alex" clica na chave "hearts.donate.zombie.Caio" com o retrato de corações
    Então a resposta menciona "online"

  Cenário: clicar num coração que não é seu não produz comando
    Quando o jogador "Alex" abre a coleção de corações
    E o jogador "Alex" clica na chave "hearts.locked.creeper" com o retrato de corações
    Então a resposta menciona "como conseguir"

  Cenário: a coleção sem catálogo não inventa corações
    Quando o jogador "Alex" abre a coleção de corações sem catálogo
    Então o menu aberto tem o item "Catálogo indisponível"
    E o menu aberto não tem a chave "hearts.heart.zombie"

  Cenário: jogador comum não abre a grade do admin
    Quando o jogador "Alex" abre a grade de corações
    Então o menu aberto tem o item "Só para admins"
    E o menu aberto não tem o item "Coração de Zumbi"

  Cenário: o admin vê o alvo e a posse dele
    Quando o admin "PedroDkk" abre a grade de corações de "Bia"
    Então o item do slot 4 é "Bia"
    E o lore do item "Bia" menciona "Corações: 1"
    E o item chamado "Coração de Esqueleto" usa o material "BONE"

  Cenário: o admin dá um coração que o alvo não tem
    Quando o admin "PedroDkk" abre a grade de corações de "Bia"
    E o admin "PedroDkk" clica no item "Coração de Creeper" na grade de corações
    Então a resposta é ok
    E a resposta devolve o comando "hearts admin dar Bia creeper"

  Cenário: o admin tira um coração que o alvo tem
    Quando o admin "PedroDkk" abre a grade de corações de "Bia"
    E o admin "PedroDkk" clica no item "Coração de Esqueleto" na grade de corações
    Então a resposta é ok
    E a resposta devolve o comando "hearts admin tirar Bia skeleton"

  Cenário: o admin limpa a coleção do alvo de uma vez
    Quando o admin "PedroDkk" abre a grade de corações de "Bia"
    E o admin "PedroDkk" clica no item "Tirar todos" na grade de corações
    Então a resposta é ok
    E a resposta devolve o comando "hearts admin limpar Bia"

  Cenário: um alvo fora do elenco não vira grade inventada
    Quando o admin "PedroDkk" abre a grade de corações de "Caio"
    Então o menu aberto tem o item "Jogador não encontrado"
    E o menu aberto não tem a chave "hearts.admin.toggle.creeper"

  Cenário: o refresh reabre a mesma tela depois da mudança
    Quando o jogador "Alex" abre a coleção de corações
    E o jogador "Alex" clica na chave "hearts.refresh" com o retrato de corações
    Então a resposta é ok
    E o menu aberto é "hearts"

  # O catálogo tem 30 corações e a faixa da lista cabe 28. Sem páginas, os dois
  # últimos ficariam invisíveis — e, na grade do admin, impossíveis de dar.
  Cenário: a coleção pagina o catálogo que não cabe na grade
    Quando o jogador "Alex" abre a coleção de corações com 30 corações
    Então a resposta é 200
    E o menu aberto é "hearts"
    E o menu aberto tem o item "Coração 01"
    E o menu aberto não tem o item "Coração 30"
    E o menu aberto tem a chave "hearts.page.next"
    E o menu aberto não tem a chave "hearts.page.prev"

  Cenário: a segunda página da coleção mostra o resto e volta
    Quando o jogador "Alex" abre a coleção de corações com 30 corações
    E o jogador "Alex" clica na chave "hearts.page.next" com o retrato de corações
    Então a resposta é ok
    E o menu aberto é "hearts:2"
    E o menu aberto tem o item "Coração 30"
    E o menu aberto não tem o item "Coração 01"
    E o menu aberto tem a chave "hearts.page.prev"
    E o menu aberto não tem a chave "hearts.page.next"

  Cenário: uma página fora do fim cai na última, não numa tela vazia
    Quando o jogador "Alex" abre a coleção de corações na página 9 com 30 corações
    Então o menu aberto tem o item "Coração 30"
    E o menu aberto não tem a chave "hearts.page.next"
    E o jogador "Alex" clica na chave "hearts.page.prev" com o retrato de corações
    Então o menu aberto é "hearts:1"

  Cenário: a grade do admin pagina sem perder o alvo
    Quando o admin "PedroDkk" abre a grade de corações de "Bia" com 30 corações
    Então o menu aberto tem o item "Coração 01"
    E o menu aberto não tem o item "Coração 30"
    E o admin "PedroDkk" clica na chave "hearts_admin.page.next" com o retrato de corações
    Então o menu aberto é "hearts_admin:Bia:2"
    E o menu aberto tem o item "Coração 30"
    E o admin "PedroDkk" clica no item "Coração 30" na grade de corações
    E a resposta devolve o comando "hearts admin dar Bia kind30"

  Cenário: a doação pagina um elenco maior que a grade
    Quando o jogador "Alex" abre a doação do coração "zombie" com 30 jogadores
    Então o menu aberto tem o item "Jogador01"
    E o menu aberto não tem o item "Jogador30"
    E o jogador "Alex" clica na chave "hearts_transfer.page.next" com o retrato de corações
    Então o menu aberto é "hearts_transfer:zombie:2"
    E o menu aberto tem o item "Jogador30"
    E o jogador "Alex" clica no item "Jogador30" na coleção de corações
    E a resposta devolve o comando "hearts doar zombie Jogador30"

  Cenário: a lista de jogadores do admin pagina
    Quando o admin "PedroDkk" abre a grade de corações com 30 jogadores
    Então o menu aberto tem o item "Jogador01"
    E o menu aberto não tem o item "Jogador30"
    E o admin "PedroDkk" clica na chave "hearts_admin.page.next" com o retrato de corações
    Então o menu aberto é "hearts_admin:@2"
    E o menu aberto tem o item "Jogador30"
    E o admin "PedroDkk" clica no item "Jogador30" na grade de corações
    E o menu aberto é "hearts_admin:Jogador30"

  Cenário: a lista "quem tem" pagina o catálogo que não cabe na grade
    Quando o jogador "Alex" abre a lista "quem tem cada coração" com 30 corações
    Então o menu aberto é "hearts_catalog"
    E o menu aberto tem o item "Coração 01"
    E o menu aberto não tem o item "Coração 30"
    E o menu aberto tem a chave "hearts_catalog.page.next"
    Quando o jogador "Alex" clica na chave "hearts_catalog.page.next" com o retrato de corações
    Então a resposta é ok
    E o menu aberto é "hearts_catalog:2"
    E o menu aberto tem o item "Coração 30"
    E o menu aberto não tem a chave "hearts_catalog.page.next"
    E o menu aberto tem a chave "hearts_catalog.page.prev"
