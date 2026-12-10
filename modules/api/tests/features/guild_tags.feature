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
