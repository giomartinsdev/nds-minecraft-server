Feature: Voice Mobile (DVC)

  A voz do servidor é um comando que ninguém acerta: `/dvc start`, `/dvc stop`,
  `/dvc group join <id> <senha>`. Quem joga no celular não tem o Simple Voice
  Chat no cliente, e erra o comando com mais frequência ainda — é justamente
  quem depende da ponte do Discord.

  Esta aba é um proxy: o menu mostra um item por ação e devolve o comando certo.
  O estado de verdade (sessão aberta, grupos, senha, membros) mora no plugin do
  voice chat e no DVC, não no banco: o plugin lê pela API do Simple Voice Chat e
  manda um retrato junto da requisição, do mesmo jeito que o perfil manda as
  estatísticas do Paper. O banco só guarda o esqueleto da tela.

  Duas consequências que os cenários abaixo fixam:

  1. O LIMITE DE SESSÕES não aparece na tela. Ele é o número de bots no
     `config.yml` do DVC, e muda sem código. Cravar "3" seria mentir no dia
     seguinte; quem recusa é o DVC, com a mensagem dele.
  2. O menu não inventa estado: sem sessão, mostra "Iniciar"; com sessão, mostra
     "Parar" e os grupos. Quem sabe se a sessão está aberta é o plugin.

  Background:
    Given um servidor de teste com o seed aplicado

  # -------------------------------------------------------- o item na home

  Scenario: a home tem o atalho do Voice Mobile
    When o jogador "Alex" abre o menu "nds"
    Then a resposta é 200
    And o menu aberto tem o item "Voice Mobile"
    And o menu aberto tem a chave "main.voice"
    And o menu aberto não tem o item "Ranking de jogadores"

  Scenario: clicar no Voice Mobile abre a tela de voz
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Voice Mobile"
    Then a resposta é ok
    And o menu aberto é "voice"

  Scenario: desligar o módulo de voz esconde a porta da home
    Given o módulo "voice" está desligado
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem o item "Voice Mobile"
    And o menu aberto não tem a chave "main.voice"

  Scenario: a home canary tem o atalho do VoiceMobile
    When o jogador "Alex" abre o menu "nds_canary"
    Then a resposta é 200
    And o menu aberto tem o item "VoiceMobile"
    And o menu aberto tem a chave "main.voice"
    And o menu aberto não tem o item "Ranking de jogadores"

  Scenario: clicar no VoiceMobile abre a tela de voz
    When o jogador "Alex" abre o menu "nds_canary"
    And o jogador "Alex" clica no item "VoiceMobile"
    Then a resposta é ok
    And o menu aberto é "voice"

  Scenario: desligar o módulo de voz esconde a porta da home canary
    Given o módulo "voice" está desligado
    When o jogador "Alex" abre o menu "nds_canary"
    Then o menu aberto não tem o item "VoiceMobile"
    And o menu aberto não tem a chave "main.voice"

  # ------------------------------------------------------- a tela de voz

  Scenario: sem sessão, só existe "iniciar"
    When o jogador "Alex" abre a tela de voz sem sessão ativa
    Then a resposta é 200
    And o menu aberto é "voice"
    And o menu aberto tem o item "Iniciar voice"
    And o menu aberto não tem o item "Parar voice"
    And o menu aberto não tem o item "Juntar a um grupo"

  Scenario: com sessão, o item vira "parar" e os grupos aparecem
    When o jogador "Alex" abre a tela de voz com sessão ativa
    Then o menu aberto tem o item "Parar voice"
    And o menu aberto não tem o item "Iniciar voice"
    And o menu aberto tem o item "Juntar a um grupo"

  Scenario: o limite de bots não é exibido na tela
    When o jogador "Alex" abre a tela de voz com sessão ativa
    Then nenhum item do menu fala de limite de sessões

  Scenario: quem já está num grupo vê como sair
    When o jogador "Alex" abre a tela de voz com sessão ativa em um grupo
    Then o menu aberto tem o item "Sair do grupo"

  Scenario: sem o plugin de voz, a tela avisa em vez de prometer
    When o jogador "Alex" abre a tela de voz com a voz indisponível
    Then a resposta é 200
    And o menu aberto tem o item "Voice indisponível"
    And o menu aberto não tem o item "Iniciar voice"

  Scenario: sem o DVC, o item de iniciar continua honesto
    When o jogador "Alex" abre a tela de voz sem a ponte do Discord
    Then o lore do item "Iniciar voice" menciona "não está instalada"

  # --------------------------------------------- o mod no cliente do jogador

  # O Simple Voice Chat sabe DUAS coisas sobre o cliente de cada jogador, e a
  # tela nunca perguntava nenhuma delas: `isInstalled()` diz se o mod está no
  # cliente, `isConnected()` se ele já falou com o servidor de voz. Sem esse
  # retrato, quem tem o mod instalado via exatamente a mesma tela de quem não
  # tem — e a conclusão era "o menu não reconhece o mod".

  Scenario: o jogador com o mod conectado é reconhecido
    When o jogador "Alex" abre a tela de voz com o mod conectado
    Then a resposta é 200
    And o menu aberto tem o item "Mod detectado"
    And o menu aberto não tem o item "Iniciar voice"

  Scenario: com o mod conectado não há nada para iniciar na ponte
    When o jogador "Alex" abre a tela de voz com o mod conectado
    And o jogador "Alex" clica no item "Mod detectado"
    Then a resposta é ok
    And a resposta não executa nenhum comando

  Scenario: com o mod conectado, entra no grupo sem iniciar a ponte
    When o jogador "Alex" abre a tela de voz com o mod conectado
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then o menu aberto é "voice_groups"
    And o jogador "Alex" clica no item "Sala do café"
    And o jogador "Alex" clica no item "Juntar-se"
    Then a resposta é ok
    And a resposta executa o comando "voicechat join aaaaaaaa-0000-0000-0000-000000000001"

  Scenario: o mod instalado mas ainda desconectado pede para conectar
    When o jogador "Alex" abre a tela de voz com o mod instalado mas desconectado
    Then o menu aberto tem o item "Mod detectado"
    And o lore do item "Mod detectado" menciona "conectar"

  Scenario: o jogador sem o mod continua vendo a ponte como caminho
    When o jogador "Alex" abre a tela de voz sem o mod no cliente
    Then o menu aberto tem o item "Iniciar voice"
    And o menu aberto não tem o item "Mod detectado"

  Scenario: a tela de voz tem voltar e fechar, e um item por slot
    When o jogador "Alex" abre a tela de voz com sessão ativa
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Fechar"
    And o menu aberto não tem dois itens no mesmo slot

  # ------------------------------------------------ proxy dos comandos

  Scenario: "iniciar voice" manda o comando de iniciar do DVC
    When o jogador "Alex" abre a tela de voz sem sessão ativa
    And o jogador "Alex" clica no item "Iniciar voice"
    Then a resposta é ok
    And a resposta executa o comando "dvc start"

  Scenario: "parar voice" manda o comando de parar
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Parar voice"
    Then a resposta é ok
    And a resposta executa o comando "dvc stop"

  Scenario: "sair do grupo" manda sair
    When o jogador "Alex" abre a tela de voz com sessão ativa em um grupo
    And o jogador "Alex" clica no item "Sair do grupo"
    Then a resposta é ok
    And a resposta executa o comando "dvc group leave"

  # ------------------------------------------------------- a lista de grupos

  Scenario: "juntar a um grupo" lista os grupos abertos
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then a resposta é ok
    And o menu aberto é "voice_groups"
    And o menu aberto tem o item "Sala do café"
    And o menu aberto tem o item "Sala trancada"

  Scenario: o grupo com senha avisa que tem senha
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then o lore do item "Sala trancada" menciona "senha"

  Scenario: o grupo sem senha avisa que é livre
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then o lore do item "Sala do café" menciona "sem senha"

  Scenario: sem nenhum grupo aberto, a tela diz isso
    When o jogador "Alex" abre a tela de voz com sessão ativa e sem grupos
    And o jogador "Alex" clica no item "Juntar a um grupo"
    Then o menu aberto é "voice_groups"
    And o menu aberto tem o item "Nenhum grupo aberto"

  # ---------------------------------------------------- o detalhe do grupo

  Scenario: clicar num grupo mostra quem está nele
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala do café"
    Then a resposta é ok
    And o menu aberto é "voice_group:aaaaaaaa-0000-0000-0000-000000000001"
    And o menu de voz mostra o membro "Bia"

  Scenario: clicar num membro do grupo responde quem é, não "Slot vazio"
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala do café"
    And o jogador "Alex" clica no item "Bia"
    Then a resposta é ok
    And a mensagem menciona "Bia"
    And a mensagem não menciona "Slot vazio"

  # O /voicechat join recusa quem não tem o mod no cliente (isCompatible). Quem
  # joga no celular pelo DVC só entra pelo comando do DVC, com o ID amigável que
  # o plugin manda no retrato.
  Scenario: juntar-se a um grupo sem senha não pede nada
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala do café"
    And o jogador "Alex" clica no item "Juntar-se"
    Then a resposta é ok
    And a resposta executa o comando "dvc group join 1"

  Scenario: grupo sem ID do DVC não devolve comando que não funciona
    When o jogador "Alex" abre a tela de voz com sessão ativa sem ID do DVC para o grupo "aaaaaaaa-0000-0000-0000-000000000001"
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala do café"
    And o jogador "Alex" clica no item "Juntar-se"
    Then a resposta não é ok
    And a mensagem menciona "DVC"
    And a resposta não executa nenhum comando

  Scenario: grupo com senha pede a senha antes de entrar
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala trancada"
    And o jogador "Alex" clica no item "Juntar-se"
    Then a resposta é ok
    And a resposta pede um texto no chat
    And a pergunta menciona "senha"
    And a resposta não junta o jogador a nenhum grupo

  Scenario: com a senha digitada, o jogador entra no grupo
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala trancada"
    And o jogador "Alex" clica no item "Juntar-se"
    And o jogador "Alex" responde a senha "abacaxi"
    Then a resposta é ok
    And a resposta executa o comando "dvc group join 2 abacaxi"

  Scenario: cancelar a senha não entra em nada
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala trancada"
    And o jogador "Alex" clica no item "Juntar-se"
    And o jogador "Alex" responde a senha "cancelar"
    Then a resposta é ok
    And a resposta não junta o jogador a nenhum grupo
    And a mensagem menciona "cancel"

  # ------------------------------------------------------------- bordas

  Scenario: juntar-se sem sessão de voz é recusado
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" clica no item "Juntar a um grupo"
    And o jogador "Alex" clica no item "Sala do café"
    And o jogador "Alex" tenta juntar-se ao grupo sem sessão de voz
    Then a resposta não é ok
    And a mensagem menciona "ative"

  # ------------------------------------------------- os comandos crus do DVC

  Scenario: listar grupos no DVC manda o comando do DVC
    When o jogador "Alex" abre a tela de voz sem sessão ativa
    And o jogador "Alex" clica no item "Listar grupos no DVC"
    Then a resposta é ok
    And a resposta executa o comando "dvc group list"

  Scenario: sem a ponte do Discord não oferece os comandos crus
    When o jogador "Alex" abre a tela de voz sem a ponte do Discord
    Then o menu aberto não tem o item "Listar grupos no DVC"
    And o menu aberto não tem a chave "voice.dvc_list"

  Scenario: info do grupo só aparece para quem está num grupo
    When o jogador "Alex" abre a tela de voz com sessão ativa
    Then o menu aberto não tem o item "Info do grupo"
    When o jogador "Alex" abre a tela de voz com sessão ativa em um grupo
    And o jogador "Alex" clica no item "Info do grupo"
    Then a resposta é ok
    And a resposta executa o comando "dvc group info"

  Scenario: a chave de refresh reabre a tela de voz com retrato novo
    When o jogador "Alex" abre a tela de voz com sessão ativa
    And o jogador "Alex" tenta clicar na chave "voice.refresh" do menu "voice"
    Then a resposta é ok
    And o menu aberto é "voice"
    And o menu aberto tem o item "Parar voice"

  Scenario: um grupo que fechou entre o clique e a abertura dá 404
    When o jogador "Alex" abre a tela do grupo "aaaaaaaa-0000-0000-0000-000000000099" sem esse grupo
    Then a resposta é 404

  Scenario: um plugin antigo que não manda estado de voz não derruba a tela
    When o jogador "Alex" abre o menu "voice"
    Then a resposta é 200
    And o menu aberto é "voice"
    And o menu aberto tem o item "Voice indisponível"
