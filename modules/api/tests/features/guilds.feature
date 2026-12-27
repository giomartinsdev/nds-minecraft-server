# language: pt
Funcionalidade: Guildas (clãs) do Nascer do Sol

  Uma guilda é um grupo de jogadores com nome e tag próprios. O jogador pode
  estar em MAIS DE UMA guilda, e isso não é mostrado para os outros: a tela só
  lista as guildas de quem está olhando. A tag escolhida no perfil é a única
  parte pública, e mesmo assim só quando o jogador quiser.

  O chat é o grupo da guilda: mensagem de um membro chega a todos os membros,
  fica no histórico e o admin consegue ler para moderar.

  Contexto:
    Dado um servidor de teste com o seed aplicado

  Cenario: o hub das guildas oferece criar e tags
    Quando o jogador "Alex" abre o menu "nds"
    Então o menu aberto não tem o item "Guildas"
    Quando o jogador "Alex" abre o menu "guilds"
    Então o menu aberto é "guilds"
    E o menu aberto tem o item "Criar guilda"
    E o menu aberto tem o item "Tags"
    E o menu aberto tem o item "Voltar"
    E o menu aberto tem o item "Fechar"

  Cenario: criar uma guilda com nome e tag
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Criar guilda"
    Então a resposta pede um texto no chat
    Quando o jogador "Alex" digita "Lobos" na pergunta "guild_name"
    Então a resposta pede um texto no chat
    Quando o jogador "Alex" digita "LOB" na pergunta "guild_tag"
    Então a resposta é ok
    E o menu aberto é "guilds"
    E o menu aberto tem o item "Lobos"
    E o lore do item "Lobos" menciona "[LOB]"

  Cenario: tag fora do formato é recusada
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Criar guilda"
    E o jogador "Alex" digita "Lobos" na pergunta "guild_name"
    E o jogador "Alex" digita "lobos" na pergunta "guild_tag"
    Então a resposta não é ok
    E a mensagem menciona "tag"

  Cenario: tag já usada é recusada
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Criar guilda"
    E o jogador "Bia" digita "Corvos" na pergunta "guild_name"
    E o jogador "Bia" digita "LOB" na pergunta "guild_tag"
    Então a resposta não é ok
    E a mensagem menciona "tag"

  Cenario: convidar e aceitar coloca o jogador na guilda
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E estão online os jogadores "Bia"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Convidar"
    Então o menu aberto começa com "guild_invite_pick:"
    E o menu aberto tem o item "Bia"
    E o item "Bia" tem a cabeça de "Bia"
    Quando o jogador "Alex" clica no item "Bia"
    Então a resposta é ok
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Convites"
    Então a resposta é ok
    Quando o jogador "Bia" clica no item "Lobos"
    E o jogador "Bia" clica no item "Membros"
    Então o menu aberto tem o item "Bia"
    E o item "Bia" tem a cabeça de "Bia"

  Cenario: o dono expulsa um membro
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Membros"
    E o jogador "Alex" clica no item "Bia"
    Então o menu aberto começa com "guild_kick_confirm:"
    E o menu aberto tem o item "Cancelar"
    Quando o jogador "Alex" clica no item "Expulsar"
    Então a resposta é ok
    E o menu aberto não tem o item "Bia"

  Cenario: cancelar a expulsão deixa o membro na guilda
    # A confirmação é um clique na CABEÇA; o "Cancelar" volta sem tocar em nada.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Membros"
    E o jogador "Alex" clica no item "Bia"
    E o jogador "Alex" clica no item "Cancelar"
    Então a resposta é ok
    E o menu aberto começa com "guild_members:"
    E o menu aberto tem o item "Bia"

  Cenario: o seletor de convite não oferece quem já está na guilda nem o próprio dono
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E estão online os jogadores "Alex, Bia, Caio"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Convidar"
    Então o menu aberto começa com "guild_invite_pick:"
    E o menu aberto tem o item "Caio"
    E o menu aberto não tem o item "Bia"
    E o menu aberto não tem o item "Alex"

  Cenario: sem ninguém online o seletor de convite avisa
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Convidar"
    Então o menu aberto começa com "guild_invite_pick:"
    E o menu aberto tem o item "Ninguém para convidar"

  Cenario: membro comum não expulsa ninguém
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    E o jogador "Bia" clica no item "Membros"
    E o jogador "Bia" clica no item "Alex"
    Então a resposta não é ok

  Cenario: o dono promove um membro a co-líder e ele passa a convidar
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E estão online os jogadores "Caio"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Co-líder"
    Então o menu aberto começa com "guild_coleader_pick:"
    E o menu aberto tem o item "Bia"
    Quando o jogador "Alex" clica no item "Bia"
    Então a resposta é ok
    E a mensagem menciona "co-líder"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    Então o menu aberto tem o item "Convidar"
    Quando o jogador "Bia" clica no item "Convidar"
    Então o menu aberto começa com "guild_invite_pick:"
    E o menu aberto tem o item "Caio"
    Quando o jogador "Bia" clica no item "Caio"
    Então a resposta é ok
    Quando o jogador "Caio" abre o menu "guilds"
    E o jogador "Caio" clica no item "Convites"
    E o jogador "Caio" clica no item "Lobos"
    E o jogador "Caio" clica no item "Membros"
    Então o menu aberto tem o item "Caio"

  Cenario: o co-líder convida, mas não renomeia, retaga nem inativa
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é co-líder da guilda "Lobos"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    Então o menu aberto tem o item "Convidar"
    E o menu aberto não tem o item "Renomear"
    E o menu aberto não tem o item "Trocar tag"
    E o menu aberto não tem o item "Inativar guilda"
    E o menu aberto não tem o item "Co-líder"

  Cenario: o co-líder expulsa um membro comum
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é co-líder da guilda "Lobos"
    E "Caio" é membro da guilda "Lobos"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    E o jogador "Bia" clica no item "Membros"
    E o jogador "Bia" clica no item "Caio"
    Então o menu aberto começa com "guild_kick_confirm:"
    Quando o jogador "Bia" clica no item "Expulsar"
    Então a resposta é ok
    E o menu aberto não tem o item "Caio"

  Cenario: o co-líder não expulsa outro co-líder nem o dono
    # A hierarquia existe para o co-líder não esvaziar a guilda um clique por vez.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é co-líder da guilda "Lobos"
    E "Caio" é co-líder da guilda "Lobos"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    E o jogador "Bia" clica no item "Membros"
    E o jogador "Bia" clica no item "Caio"
    Então a resposta não é ok
    Quando o jogador "Bia" clica no item "Alex"
    Então a resposta não é ok

  Cenario: o dono rebaixa o co-líder
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é co-líder da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Co-líder"
    Então o menu aberto começa com "guild_coleader_pick:"
    Quando o jogador "Alex" clica no item "Bia"
    Então a resposta é ok
    E a mensagem menciona "membro"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    Então o menu aberto não tem o item "Convidar"

  Cenario: membro comum não escolhe co-líder
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Caio" é membro da guilda "Lobos"
    Quando o jogador "Caio" abre o menu "guilds"
    E o jogador "Caio" clica no item "Lobos"
    Então o menu aberto não tem o item "Co-líder"

  Cenario: o Voltar dos membros volta para a MESMA guilda
    # O "Voltar" do seed abre `guild` sem id, e uma guilda sem slug é um baú
    # vazio. O id tem que vir da tela de membros que o jogador está vendo.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Membros"
    E o jogador "Alex" clica no item "Voltar"
    Então o menu aberto começa com "guild:"
    E o menu aberto tem o item "Lobos"
    E o menu aberto tem o item "Membros"

  Cenario: inativar some com a guilda das listas e do placar
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Alex" registrou 3 mortes no placar
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Inativar guilda"
    E o jogador "Alex" digita "INATIVAR" na pergunta "guild_deactivate"
    Então a resposta é ok
    E o menu aberto é "guilds"
    E o menu aberto não tem o item "Lobos"
    Quando o jogador "Alex" abre o menu "rank_guild_deaths"
    Então o menu aberto não tem o item "Lobos"

  Cenario: a pessoa pode estar em duas guildas e cada uma só vê a sua
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" é membro da guilda "Corvos"
    Quando o jogador "Bia" abre o menu "guilds"
    Então o menu aberto tem o item "Lobos"
    E o menu aberto tem o item "Corvos"
    Quando o jogador "Alex" abre o menu "guilds"
    Então o menu aberto tem o item "Lobos"
    E o menu aberto não tem o item "Corvos"

  Cenario: o chat da guilda chega a todos os membros e fica no histórico
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Chat"
    E o jogador "Alex" digita "oi time" na pergunta "guild_say"
    Então a resposta é ok
    E o lore do item "Chat" menciona "oi time"
    Quando o jogador "Bia" abre o menu "guilds"
    E o jogador "Bia" clica no item "Lobos"
    E o jogador "Bia" clica no item "Chat"
    Então o lore do item "Chat" menciona "oi time"

  Cenario: a mensagem da guilda chega no chat dos membros, e não volta para quem escreveu
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Chat"
    E o jogador "Alex" digita "oi time" na pergunta "guild_say"
    Então o feed de notificações de "Bia" tem a mensagem da guilda "oi time" de "Alex"
    E o feed de notificações de "Alex" não tem um evento do tipo "guild_chat"
    E o feed de notificações de "Caio" não tem um evento do tipo "guild_chat"

  Cenario: a mensagem da guilda aparece na tela de notificações de quem recebeu
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E a caixa de "Bia" foi lida há "10" minutos
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Chat"
    E o jogador "Alex" digita "oi time" na pergunta "guild_say"
    E o jogador "Bia" abre o menu "notifications"
    Então o feed de notificações de "Bia" tem a mensagem da guilda "oi time" de "Alex"
    E o menu aberto tem o item "[LOB] Alex"
    E o menu aberto não tem o item "Chat da guilda"

  Cenario: /guild manda a mensagem pelo tag, sem abrir menu
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" manda "oi time" para a guilda "LOB"
    Então a resposta é ok
    E o feed de notificações de "Bia" tem a mensagem da guilda "oi time" de "Alex"
    E o feed de notificações de "Alex" não tem um evento do tipo "guild_chat"

  Cenario: /guild vai só para a guilda do tag, mesmo com o jogador em duas
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" é membro da guilda "Corvos"
    Quando o jogador "Bia" manda "só lobos" para a guilda "LOB"
    Então a resposta é ok
    E o feed de notificações de "Alex" tem a mensagem da guilda "só lobos" de "Bia"
    E o feed de notificações de "Caio" não tem um evento do tipo "guild_chat"

  Cenario: /guild recusa quem não é membro
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Caio" manda "oi" para a guilda "LOB"
    Então a resposta não é ok
    E a mensagem menciona "membro"
    E o feed de notificações de "Alex" não tem um evento do tipo "guild_chat"

  Cenario: /guild recusa tag que não existe
    Quando o jogador "Alex" manda "oi" para a guilda "XXX"
    Então a resposta não é ok
    E a mensagem menciona "guilda"

  Cenario: /guild recusa mensagem vazia
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Alex" manda "" para a guilda "LOB"
    Então a resposta não é ok
    E a mensagem menciona "mensagem"

  Cenario: /guild recusa mensagem longa demais
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Alex" manda uma mensagem de 200 letras para a guilda "LOB"
    Então a resposta não é ok
    E a mensagem menciona "longa"

  Cenario: a tag exibida é escolhida no perfil entre guildas e tags de admin
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    E "Bia" recebeu a tag de admin "VIP"
    Quando o jogador "Bia" abre o menu "profile"
    E o jogador "Bia" clica no item "Tags"
    Então o menu aberto é "tags"
    E o menu aberto tem o item "[LOB]"
    E o menu aberto tem o item "[VIP]"
    E o lore do item "[LOB]" não menciona "em uso"
    Quando o jogador "Bia" clica no item "[LOB]"
    Então a resposta é ok
    E o lore do item "[LOB]" menciona "em uso"
    Quando o jogador "Bia" clica no item "Sem tag"
    Então a resposta é ok
    E o lore do item "[LOB]" não menciona "em uso"

  Cenario: a tela de admin é só do admin e mostra guildas, membros e chat
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "Alex" abre o menu "guilds"
    E o jogador "Alex" clica no item "Lobos"
    E o jogador "Alex" clica no item "Chat"
    E o jogador "Alex" digita "segredo do time" na pergunta "guild_say"
    Quando o jogador "Bia" abre o menu "admin_guilds"
    Então a resposta é 403
    Quando o jogador "PedroDkk" abre o menu "admin_guilds"
    Então o menu aberto tem o item "Lobos"
    Quando o jogador "PedroDkk" clica no item "Lobos"
    Então o menu aberto começa com "admin_guild:"
    E o menu aberto tem o item "Inativar guilda"
    E o lore do item "Lobos" menciona "segredo do time"
    Quando o jogador "PedroDkk" clica no item "Inativar guilda"
    E o jogador "PedroDkk" digita "INATIVAR" na pergunta "guild_deactivate"
    Então a resposta é ok
    E o menu aberto tem o item "Reativar guilda"

  Cenario: o admin expulsa membro e volta para a lista do admin
    # A MESMA lista de membros serve o jogador e o staff; a confirmação guarda
    # a ORIGEM no slug para o "Voltar" (e o fim da expulsão) parar no painel do
    # admin, não na tela do jogador.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "PedroDkk" abre o menu "admin_guilds"
    E o jogador "PedroDkk" clica no item "Lobos"
    E o jogador "PedroDkk" clica no item "Membros"
    E o jogador "PedroDkk" clica no item "Bia"
    Então o menu aberto começa com "guild_kick_confirm:"
    Quando o jogador "PedroDkk" clica no item "Expulsar"
    Então a resposta é ok
    E o menu aberto começa com "admin_guild_members:"
    E o menu aberto não tem o item "Bia"

  Cenario: o Voltar dos membros do admin volta para o painel do admin
    # A lista de membros é a MESMA tela nos dois mundos; o prefixo
    # `admin_guild_members:` é o que faz o "Voltar" do staff parar no painel
    # do admin, e não na tela do jogador.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E "Bia" é membro da guilda "Lobos"
    Quando o jogador "PedroDkk" abre o menu "admin_guilds"
    E o jogador "PedroDkk" clica no item "Lobos"
    E o jogador "PedroDkk" clica no item "Membros"
    Então o menu aberto começa com "admin_guild_members:"
    E o menu aberto tem o item "Bia"
    Quando o jogador "PedroDkk" clica no item "Voltar"
    Então o menu aberto começa com "admin_guild:"
    E o menu aberto tem o item "Membros"

  Cenario: o placar por guilda soma os membros e deixa ver por pessoa
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    E "Bia" é membro da guilda "Lobos"
    E "Alex" registrou 3 mortes no placar
    E "Bia" registrou 2 mortes no placar
    E "Caio" registrou 10 mortes no placar
    Quando o jogador "Alex" abre o menu "ranks"
    E o jogador "Alex" clica no item "Por guilda"
    Então o menu aberto é "rank_guilds"
    E o menu aberto tem o item "Mortes"
    Quando o jogador "Alex" clica no item "Mortes"
    Então o menu aberto é "rank_guild_deaths"
    E o item do slot 10 é "Corvos"
    E o item do slot 11 é "Lobos"
    E o lore do item "Lobos" menciona "5"
    Quando o jogador "Alex" clica no item "Lobos"
    Então o menu aberto começa com "rank_guild_deaths:"
    E o menu aberto tem o item "Bia"
    Quando o jogador "Alex" clica no item "Voltar"
    Então o menu aberto é "rank_guild_deaths"

  Cenario: o placar por guilda soma carteira e corações
    # Dinheiro e corações não são retrato de perfil: têm tabela própria, então
    # até quem nunca abriu o perfil entra na soma.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    E "Bia" é membro da guilda "Lobos"
    E a carteira de "Alex" tem 100 coins
    E a carteira de "Bia" tem 50 coins
    E a carteira de "Caio" tem 400 coins
    E o coração "forca" é do jogador "Alex"
    E o coração "voo" é do jogador "Alex"
    E o módulo "hearts" está ligado
    Quando o jogador "Alex" abre o menu "ranks"
    E o jogador "Alex" clica no item "Por guilda"
    Então o menu aberto é "rank_guilds"
    E o menu aberto tem o item "Ranking de NDSCoins"
    E o menu aberto tem o item "Corações"
    Quando o jogador "Alex" clica no item "Ranking de NDSCoins"
    Então o menu aberto é "rank_guild_forbes"
    E o item do slot 10 é "Corvos"
    E o item do slot 11 é "Lobos"
    E o lore do item "Lobos" menciona "150"
    E o lore do item "Lobos" menciona "NDSC"
    Quando o jogador "Alex" clica no item "Voltar"
    E o jogador "Alex" clica no item "Corações"
    Então o menu aberto é "rank_guild_hearts"
    E o item do slot 10 é "Lobos"
    E o item do slot 11 é "Corvos"
    E o lore do item "Lobos" menciona "2"

  Cenario: o carisma de profissão também soma por guilda
    # O nível NÃO mora no banco: ele viaja no clique, no retrato do plugin. O
    # cenário manda o ranking como o plugin manda, e a tela soma por membro.
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    E a guilda "Corvos" com a tag "COR" do dono "Caio"
    E "Bia" é membro da guilda "Lobos"
    E o ranking de profissões tem "Alex" no nível 10
    E o ranking de profissões tem "Bia" no nível 6
    E o ranking de profissões tem "Caio" no nível 3
    Quando o jogador "Alex" abre o menu "ranks"
    E o jogador "Alex" clica no item "Por guilda"
    E o jogador "Alex" clica no item "Carisma de profissão" com o ranking de profissões
    Então o menu aberto é "rank_guild_professions"
    E o item do slot 10 é "Lobos"
    E o item do slot 11 é "Corvos"
    E o lore do item "Lobos" menciona "16"
    E o lore do item "Lobos" menciona "2 de 2"
    Quando o jogador "Alex" clica no item "Lobos" com o ranking de profissões
    Então o menu aberto começa com "rank_guild_professions:"
    E o menu aberto tem o item "Bia"
    E o lore do item "Bia" menciona "Nível: 6"

  Cenario: o carisma por guilda sem o retrato do plugin pede para clicar de novo
    Dado a guilda "Lobos" com a tag "LOB" do dono "Alex"
    Quando o jogador "Alex" abre o menu "ranks"
    E o jogador "Alex" clica no item "Por guilda"
    E o jogador "Alex" clica no item "Carisma de profissão"
    Então o menu aberto é "rank_guild_professions"
    E o menu aberto tem o item "Sem retrato de profissões"

  Cenario: sem guilda o hub explica em vez de abrir uma lista vazia
    Quando o jogador "Alex" abre o menu "guilds"
    Então o menu aberto tem o item "Nenhuma guilda ainda"
    E a resposta não é ok
