Feature: A ponte do Discord está instalada no servidor de jogo

  O menu Voice Mobile é um PROXY: ele devolve `/dvc start`, `/dvc stop` e
  `/dvc group leave`, e quem executa é o plugin `voicechat-discord` (o DVC). O
  código sempre soube falar com o DVC — o que nunca houve foi o DVC no servidor.

  O sintoma era exatamente o que o jogador descreveu: "o voice mobile não está
  reconhecendo o mod e não está funcionando". Sem o plugin, a tela cai no ramo
  "a ponte do Discord não está instalada" e nenhum comando de voz existe.

  Os cenários abaixo fixam o CONTRATO entre o manifesto e o código, que é o que
  se quebrou sem ninguém notar:

  1. o jar do DVC chega ao volume — o initContainer o copia e o nome do arquivo
     é o que o Paper varre em `plugins/`;
  2. o `config.yml` do DVC nasce do template, com os marcadores trocados;
  3. o token NUNCA está no git: ele vem do Secret, e o pod sobe sem ele.

  Background:
    Given os manifestos do servidor de jogo

  # ------------------------------------------------- o jar chega ao volume

  Scenario: o initContainer entrega o jar do DVC no plugins do volume
    Then o initContainer copia o DVC para "/data/plugins/voicechat-discord.jar"
    And a imagem do plugin traz o DVC em "/voicechat-discord.jar"

  Scenario: sem o DVC na imagem o jogo sobe do mesmo jeito
    Then o initContainer avisa em vez de falhar quando falta o DVC

  # ------------------------------------------------------- o config do DVC

  Scenario: o config.yml do DVC é escrito a cada boot, a partir do template
    Then o initContainer escreve o config do DVC em "/data/plugins/voicechat-discord/config.yml"
    And o template do DVC tem o marcador "__DVC_BOT_TOKEN__"
    And o template do DVC tem o marcador "__DVC_VOICE_CHANNEL__"

  # ------------------------------------------------ o segredo não vai ao git

  Scenario: o token do bot vem do Secret e não do manifesto
    Then o manifesto lê "DVC_BOT_TOKEN" do Secret "nds-minecraft"
    And o manifesto lê "DVC_VOICE_CHANNEL" do Secret "nds-minecraft"
    And nenhum manifesto contém um token de bot do Discord

  Scenario: o pod sobe mesmo sem o token preenchido
    Then a chave "DVC_BOT_TOKEN" do Secret é opcional no manifesto

  # -------------------------------------------- dois servidores de voz não

  Scenario: o initContainer tira o PlasmoVoice do volume
    Then o initContainer remove os jars do PlasmoVoice
    And o initContainer remove o addon "pv-addon-groups"
