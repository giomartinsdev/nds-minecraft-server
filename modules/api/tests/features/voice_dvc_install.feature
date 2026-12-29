Feature: The Discord bridge is installed on the game server

  The Voice Mobile menu is a PROXY: it returns `/dvc start`, `/dvc stop` and
  `/dvc group leave`, and whoever executes is the `voicechat-discord` plugin (DVC). The
  code always knew how to talk to DVC — what never existed was DVC on the server.

  The symptom was exactly what the player described: "o voice mobile não está
  reconhecendo o mod e não está funcionando". Without the plugin, the screen falls into the branch
  "a ponte do Discord não está instalada" and no voice command exists.

  The scenarios below pin down the CONTRACT between the manifest and the code, which is what
  broke without anyone noticing:

  1. the DVC jar reaches the volume — the initContainer copies it and the file name
     is what Paper scans in `plugins/`;
  2. DVC's `config.yml` is born from the template, with the markers replaced;
  3. the token is NEVER in git: it comes from the Secret, and the pod starts without it.

  Background:
    Given the game server manifests

  # ------------------------------------------------- the jar reaches the volume

  Scenario: the initContainer delivers the DVC jar into the volume's plugins
    Then the initContainer copies the DVC to "/data/plugins/voicechat-discord.jar"
    And the plugin image brings the DVC at "/voicechat-discord.jar"

  Scenario: without DVC in the image the game starts anyway
    Then the initContainer warns instead of failing when the DVC is missing

  # ------------------------------------------------------- DVC's config

  Scenario: DVC's config.yml is written on every boot, from the template
    Then the initContainer writes the DVC config to "/data/plugins/voicechat-discord/config.yml"
    And the DVC template has the marker "__DVC_BOT_TOKEN__"
    And the DVC template has the marker "__DVC_VOICE_CHANNEL__"

  # ------------------------------------------------ the secret does not go to git

  Scenario: the bot token comes from the Secret and not from the manifest
    Then the manifest reads "DVC_BOT_TOKEN" from the Secret "nds-minecraft"
    And the manifest reads "DVC_VOICE_CHANNEL" from the Secret "nds-minecraft"
    And no manifest contains a Discord bot token

  Scenario: the pod starts even without the token filled in
    Then the Secret key "DVC_BOT_TOKEN" is optional in the manifest

  # -------------------------------------------- two voice servers cannot coexist

  Scenario: the initContainer removes PlasmoVoice from the volume
    Then the initContainer removes the PlasmoVoice jars
    And the initContainer removes the addon "pv-addon-groups"
