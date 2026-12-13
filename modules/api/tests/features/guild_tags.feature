# language: pt
Funcionalidade: A tag de guilda no TAB

  Tudo sobre guildas mora nas telas do /nds: criar, convidar, conversar, escolher
  a tag, o painel do admin e o ranking. A única coisa que um baú não desenha é a
  linha do TAB — o PlaceholderAPI pergunta por UUID, e a API responde com o mapa
  de tags.

  Só a tag que o jogador decidiu mostrar sai por aqui: sem guilda, sem cargo,
  sem membros, sem conversa.

  Contexto:
    Dado um servidor de teste com o seed aplicado

  Cenario: o mapa traz só quem escolheu mostrar
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" recebeu a tag de admin "VIP"
    E "Bia" escolheu a tag "VIP"
    Quando o plugin busca as tags de guilda
    Então as tags de guilda trazem "Bia" com "VIP"
    E as tags de guilda não trazem "Alex"

  Cenario: quem removeu a tag some do mapa
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" recebeu a tag de admin "VIP"
    E "Bia" escolheu a tag "VIP"
    E "Bia" escolheu a tag ""
    Quando o plugin busca as tags de guilda
    Então as tags de guilda não trazem "Bia"

  Cenario: o mapa não expõe guilda nem membros
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" recebeu a tag de admin "VIP"
    E "Bia" escolheu a tag "VIP"
    Quando o plugin busca as tags de guilda
    Então as tags de guilda não mencionam "Lobos"

  Cenario: o /guild completa com as tags das guildas ativas
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    Quando o plugin busca as tags de guilda
    Então o autocompletar de "/guild" traz "LOB"
    E o autocompletar de "/guild" traz "COR"

  Cenario: guilda inativa sai do autocompletar
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Inativar guilda"
    E o jogador "Alex" digita "INATIVAR" na pergunta "guild_deactivate"
    E o plugin busca as tags de guilda
    Então o autocompletar de "/guild" não traz "LOB"

  # A cor da tag é da GUILDA, não do jogador: quem pinta é o dono (ou um
  # co-líder), e todo membro que mostra a tag vê a mesma cor. A cor viaja no mapa
  # do TAB só quando o plugin PEDE (`colors=1`) — um plugin antigo continua
  # recebendo a tag crua, em vez de desenhar "&c" na lista.
  Cenario: o dono pinta a tag e todos os membros veem a mesma cor
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Alex" escolheu a tag "LOB"
    E "Bia" escolheu a tag "LOB"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    E o jogador "Alex" clica no item "Cor da tag"
    Então o menu aberto é "tag_colors"
    E o menu aberto tem o item "Vermelho"
    Quando o jogador "Alex" clica no item "Vermelho"
    Então a resposta é ok
    E a mensagem menciona "da guilda"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    Então o lore do item "Cor da tag" menciona "Vermelho"
    Quando o jogador "Alex" clica no item "Cor da tag"
    Então o lore do item "Vermelho" menciona "em uso"
    Quando o plugin busca as tags de guilda coloridas
    Então as tags de guilda trazem "Alex" com "&cLOB"
    E as tags de guilda trazem "Bia" com "&cLOB"

  Cenario: o co-líder pinta a tag da guilda
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é co-líder da guilda "Lobos"
    E "Bia" escolheu a tag "LOB"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Tags"
    E o jogador "Bia" clica no item "Cor da tag"
    E o jogador "Bia" clica no item "Dourado"
    Então a resposta é ok
    Quando o plugin busca as tags de guilda coloridas
    Então as tags de guilda trazem "Bia" com "&6LOB"

  Cenario: membro comum não pinta a tag da guilda
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" escolheu a tag "LOB"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Tags"
    E o jogador "Bia" clica no item "Cor da tag"
    Então o menu aberto tem o item "Sem permissão"
    E o lore do item "Sem permissão" menciona "co-líder"
    Quando o jogador "Bia" tenta clicar na chave "tags.color.red" do menu "tag_colors"
    Então a resposta não é ok
    E a mensagem menciona "co-líder"

  # A cor antiga, por jogador, não manda mais: o mapa pinta a tag de admin de
  # branco mesmo que a linha histórica do jogador diga "red".
  Cenario: tag de admin é sempre branca
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Alex" escolheu a tag "LOB"
    E "Alex" pintou a tag de "red"
    E "Alex" recebeu a tag de admin "VIP"
    E "Alex" escolheu a tag "VIP"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    E o jogador "Alex" clica no item "Cor da tag"
    Então o menu aberto tem o item "Tag de admin"
    E o lore do item "Tag de admin" menciona "sempre branca"
    Quando o jogador "Alex" tenta clicar na chave "tags.color.red" do menu "tag_colors"
    Então a resposta não é ok
    E a guilda "Lobos" tem a cor ""
    Quando o plugin busca as tags de guilda coloridas
    Então as tags de guilda trazem "Alex" com "&fVIP"

  Cenario: o plugin antigo continua recebendo a tag crua
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Alex" escolheu a tag "LOB"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    E o jogador "Alex" clica no item "Cor da tag"
    E o jogador "Alex" clica no item "Vermelho"
    Quando o plugin busca as tags de guilda
    Então as tags de guilda trazem "Alex" com "LOB"

  Cenario: sem tag escolhida o botão de cor explica em vez de pintar
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    E o jogador "Alex" clica no item "Cor da tag"
    Então o menu aberto tem o item "Nenhuma tag escolhida"

  Cenario: trocar de tag mostra a cor da guilda da tag nova
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    E "Alex" é membro da guilda "Corvos"
    E "Alex" escolheu a tag "LOB"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    E o jogador "Alex" clica no item "Cor da tag"
    E o jogador "Alex" clica no item "Vermelho"
    Então a resposta é ok
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Tags"
    E o jogador "Alex" clica no item "[COR]"
    Então a resposta é ok
    Quando o plugin busca as tags de guilda coloridas
    Então as tags de guilda trazem "Alex" com "&fCOR"

  # A cor por jogador fica no banco como histórico: no boot, a guilda sem cor
  # herda a cor MAIS USADA pelos membros ativos que mostram a tag dela. Quem já
  # tem cor nunca é sobrescrito.
  Cenario: a cor antiga por jogador migra para a guilda
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Caio" é membro da guilda "Lobos"
    E "Alex" escolheu a tag "LOB"
    E "Bia" escolheu a tag "LOB"
    E "Caio" escolheu a tag "LOB"
    E "Alex" pintou a tag de "gold"
    E "Bia" pintou a tag de "red"
    E "Caio" pintou a tag de "red"
    Quando o schema do banco é aplicado de novo
    Então a guilda "Lobos" tem a cor "red"

  Cenario: o backfill não sobrescreve a guilda que já tem cor
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" escolheu a tag "LOB"
    E "Bia" pintou a tag de "red"
    E a guilda "Lobos" é pintada de "blue"
    Quando o schema do banco é aplicado de novo
    Então a guilda "Lobos" tem a cor "blue"
