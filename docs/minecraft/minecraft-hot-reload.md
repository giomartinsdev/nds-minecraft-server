# Alterar o servidor sem derrubar: API, reload e restart

Este é o runbook de "mudar coisa no NDS sem tirar 20–30 jogadores do ar".
Escrito depois de fechar o caminho de hot reload (2026-12-10), com o
`NascerDoSol`, `NDSHearts`, `NDSProfessions` e `NDSCommon` reload-safe.

Quando a mudança **não** pode ficar no ar nem por 3 s (rollout de schema grande,
importação, correção de dados), o caminho é parar o NDS inteiro com um clique e
depois religar: [`minecraft-parada.md`](minecraft-parada.md).

## As três camadas

| Camada | Exemplos | Como entra | Derruba? |
|---|---|---|---|
| **1. Conteúdo e estado** | telas, slots, textos, ícones, toggles, enquetes, guildas, notificações, regras que a API renderiza | deploy da API (`dev` → `main`); seed roda no boot do pod | **não** — no máximo 2–3 s de erro para quem abrir o menu durante o rollout |
| **2. Código dos nossos plugins** | `NascerDoSol.jar`, `NDSHearts.jar`, `NDSProfessions.jar`, `NDSCommon.jar` | build + `/plugman reload <Plugin>` | **não** — fecha o menu de quem estiver com ele aberto, nada de kick |
| **3. Plataforma** | Paper, Geyser, Floodgate, ViaVersion, mundo, datapack | restart (~2 min) ou proxy | **sim** (ou zero com proxy) |

A regra que mantém isso saudável: **a API é dona dos dados e das regras; o
plugin é dono da execução**. Ouvir dano para tirar coração, contar bloco para
XP, abrir baú, desenhar sidebar e falar com o Simple Voice Chat precisam rodar
dentro do servidor — isso não vira HTTP no meio do tick.

## Camada 1 — o que já é zero downtime

Tudo que o `/nds` desenha é lido do Postgres a cada abertura. Mudar:

- texto, ícone, slot, ordem, lore de um botão;
- ligar/desligar módulo (`module_flags`);
- tela nova, enquete, notificação, tag de guilda;
- seed de menu, inclusive correção de banco já semeado;

é **UPDATE/INSERT + deploy da API**, sem tocar no jogo. O deploy da API é o
fluxo normal do repo (`dev` → PR → `main`), e o ArgoCD faz o rollout do pod; o
banco continua de pé.

## Camada 2 — hot reload dos nossos jars

### Matriz de comandos

| O que mudou | Comando | Escopo |
|---|---|---|
| código do NascerDoSol | `/plugman reload NascerDoSol` | jar inteiro |
| código do NDSHearts | `/plugman reload NDSHearts` | jar inteiro |
| código do NDSProfessions | `/plugman reload NDSProfessions` | jar inteiro |
| código do NDSCommon (montarias, selas, doma) | `/plugman reload NDSCommon` | jar inteiro |
| `config.yml` do NascerDoSol | `/ndsa recarregar` | settings do menu; módulos ligados no boot (sidebar, anti-kick, hide-armor) pedem reload do jar |
| `config.yml` do NDSHearts (catálogo, vida, passivos, preços, selos) | `/ndsa coracoes recarregar` | estado reaplicado nos online |
| `config.yml` do NDSProfessions | `/ndsa profissao recarregar` | HUD e mensagens (taxas são do banco, via `/ndsa profissao xp`) |
| chances/selas/fôlego das montarias | `/ndsa` → Montarias (sem comando) | o plugin relê a cada 10 s; `/ndscommon recarregar` força na hora |
| config do Geyser | `/geyser reload` | **só config**; versão do jar exige restart |
| config do TAB | `/tab reload` | grupos, header, scoreboard |
| expansões do PlaceholderAPI | `/papi reload` | recarrega expansions de disco |
| datapack | restart (ou `/minecraft:reload`, com cuidado — ver abaixo) | receitas/loot tables |
| plugin **novo** (jar que ainda não existia, ex. CoreProtect) | restart (`nds-coreprotect-install.sh`) | jar + pasta de dados; não é hot reload |

`api-url`/credenciais de banco do NDSHearts e o caminho do `professions.db` só
são abertos no boot: mudar conexão é restart, não reload. Catálogo, preços e
regras são reload; infraestrutura não.

### O contrato de disable que faz o reload funcionar

Um reload é `onDisable()` → classloader velho sai → jar novo → `onEnable()`.
O Bukkit **não** cancela tasks nem remove tudo sozinho, então cada jar agora
faz, no disable:

- **flush** do que é estado: playtime, baú pendente, `professions.db`,
  `prices.yml`, `sealed.yml`;
- **cancela as próprias tasks** (`Scheduler.cancelTasks(this)`) — feeds,
  sidebar, varreduras, anti-kick, hide-armor, passivas;
- **fecha executores próprios** (o `Store` do NDSHearts tem duas threads,
  `writer`/`loader`): `shutdown` + `awaitTermination`, senão cada reload
  deixaria duas threads segurando o classloader antigo;
- **fecha só os inventários que ele abriu** (holders do próprio plugin);
- **desregistra o que sobrevive ao disable**:
  - expansão `%ndsguilds_tag%` e `%ndshearts_count%` do PlaceholderAPI
    (`persist=true` não sai sozinha — sem isso a velha responde do
    classloader morto);
  - `HeartsApi` / `ProfessionService` do `ServicesManager`;
  - receitas de coração (`removeRecipe`); no reload, kinds removidos do
    `config.yml` também são apagados, não só reinscritos;
- **não** roda operação destrutiva de boot: `normalizeHearts()` (selar/devolver
  excedente do teto) continua sendo só de restart. Baixar `pvp.max-hearts` em
  produção pede restart, de propósito. A separação é uma system property
  (`nds.hearts.booted`) que sobrevive ao classloader: o primeiro `onEnable` da
  JVM normaliza, qualquer `/plugman reload` depois só recarrega estado. Na
  PRIMEIRA troca de jar para esta versão a marca ainda não existe (o código
  antigo não a escrevia), então esse reload roda a normalização uma vez — é a
  transição. Depois dela, nunca mais.

O que o reload **não** conserta: estado estático novo. Evite `static` mutável
nos jars; se precisar, limpe no disable. Cada reload deixa um pouco de classe
velha na JVM (Metaspace). 20–50 reloads não doem; centenas sim — por isso o
restart semanal (ou o proxy) continua recomendado.

### Dev: testar o reload

Pré-requisito: `paper:plugmanx:j22EUw2Y` (3.2.1) no
`configmap-addons.yaml` deste repo. O ArgoCD aplica no próximo boot do
`minecraft-nds-dev`.

```bash
# builda, sobe, confere sha256 DENTRO do pod, recarrega e espera o "ready"
tools/ndshot/nds-hotdeploy.sh --dev nascerdosol

# o mesmo, 20 vezes — é o teste de estado estático/vazamento
tools/ndshot/nds-hotdeploy.sh --dev ndshearts --loop 20
```

Sem kubeconfig do cluster na máquina do operador, aponte o binário (o script
usa o mesmo wrapper `kube` do `minecraft-restore.sh`, então `sh -c` e
redirecionamentos atravessam o ssh inteiros):

```bash
KUBECTL="ssh ubuntu@168.138.135.6 sudo -n k3s kubectl" \
  tools/ndshot/nds-hotdeploy.sh --dev nascerdosol
```

O script usa `kubectl exec` no `deploy/minecraft-nds-dev` e `rcon-cli` com a
senha lida de `/data/server.properties` **dentro do pod** (nunca passa pelo
stdout local). Jogadores do dev não são expulsos.

O jar trocado no dev é **efêmero**: os initContainers do manifesto reescrevem
`/data/plugins/*.jar` a partir da imagem a cada boot do pod. Isso é de
propósito — o digest versionado continua sendo a verdade, e um restart do dev
volta para o build do CI. Se o teste precisa sobreviver a um roll, faça o
caminho normal (commit em `dev` → CI → ArgoCD).

Smoke test manual, com um jogador online:

```text
/nds                 → abre e fecha o menu
/ndsa                → painel staff
/ndsa teste          → selftest do menu
/ndsa coracoes recarregar
/plugman list        → os quatro plugins verdes
```

E no log: `NascerDoSol ready`, `NDSHearts pronto`, `NDSProfessions ready`,
`NDSCommon ready`, sem
`Exception` depois da linha do reload.

### Produção (painel EnxadaHost)

Produção **não** roda no cluster. O jar novo entra pelo painel; o script faz
backup local do jar atual, escreve o novo em `/plugins/<Jar>`, baixa de volta e
compara byte a byte, troca por rename e só então recarrega:

```bash
PANEL_TOKEN_FILE=~/.config/nds/panel-token \
  tools/ndshot/nds-hotdeploy.sh --panel nascerdosol --sim-eu-sei
```

Regras que continuam valendo (ver `minecraft-ops-painel.md`):

- **sem ordem explícita do dono na conversa atual, não roda**; o `--sim-eu-sei`
  é o aceite, não uma formalidade;
- `files/write` é corpo cru (`--data-binary`, `application/octet-stream`) —
  o script já faz assim;
- o backup do jar anterior fica em `.nds-hotdeploy/` local, e a cópia no
  servidor termina em `.bak-<data>`;
- falhou o reload? o script **restaura o jar anterior e recarrega**; se nem
  isso voltar, o servidor fica como está e você reporta — não reinicia por
  conta própria.

Se o reload devolver exceção, o caminho é: ler o log, corrigir no `dev`,
repetir o script no `dev` até o `--loop 20` passar, e só então produção.

## O que NÃO recarrega (e por quê)

| Peça | Por que não | Saída |
|---|---|---|
| Paper | é o servidor; reload de verdade não existe | restart de ~2 min na janela |
| Geyser (jar) | `/geyser reload` só relê config; classes não saem | restart |
| Floodgate | idem | restart |
| ViaVersion/Backroads | tradução de protocolo no boot | restart |
| datapack | receitas/loot tables entram no boot | restart (ou `/minecraft:reload` com o servidor vazio) |
| mundo | região carregada não é recarregável | restart |

**Nunca** use `/reload confirm` do Paper. Ele recarrega *todos* os plugins no
mesmo classloader, inclusive os que não são reload-safe (Geyser, Floodgate,
Grim, ExecutableItems) e é o caminho clássico para servidor zumbi. Para um
plugin nosso, o comando é `/plugman reload <Plugin>`.

### E o restart de 2 minutos?

Quando a mudança é de plataforma, o restart continua sendo o caminho. Para
reduzir o custo:

1. **restart na janela** (06:15, schedule do painel) — é o que já existe;
2. **restart quando vazio** — dá para disparar pelo painel quando não há
   ninguém; não é zero downtime, é zero jogador afetado;
3. **proxy** (fase 3, opcional): Velocity + Geyser/Floodgate no proxy +
   `VelocityReconnect` (segura o jogador e reconecta) ou NanoLimbo. É o único
   caminho para "restart sem kick" de verdade, e exige uma segunda alocação no
   host. Enquanto não houver, 95% da dor já foi embora com as camadas 1 e 2.

## Diagnóstico rápido

| Sintoma depois do reload | Causa provável | Correção |
|---|---|---|
| `/nds` sumiu, `Unknown command` | jar inválido/sem `plugin.yml` | rollback do script; conferir o build |
| `%ndsguilds_tag%` duplicado ou congelado | expansão velha do PAPI ainda registrada | o disable novo desregistra; se persistir, `/papi reload` |
| receita de coração antiga ainda crafta | kind removido sem `removeRecipe` | reload de novo com o jar novo; restart limpa a tabela |
| XP dobrado | `AdventureProfessions` ou dois jars escutando | conferir `plugins/`, remover o duplicado, reload |
| TPS cai depois de vários reloads | tasks antigas vivas / Metaspace | restart de verdade; abrir issue com o log |
| menu abre vazio | API fora ou `api-key` errada | `/ndsa recarregar`, conferir o pod da API |

## Arquivos relacionados

- `tools/ndshot/nds-hotdeploy.sh` — o script dos dois alvos.
- `deploy/apps/applications-dev/minecraft-nds-dev/configmap-addons.yaml` —
  PlugManX no dev.
- `modules/plugin/.../NascerDoSolPlugin.java`, `HeartsBridge.java`,
  `GuildTagExpansion.java` — lifecycle e ponte.
- `modules/hearts/.../NdsHeartsPlugin.java`, `Recipes.java`,
  `HeartsApi.java` — reload do catálogo e receitas.
- `modules/professions/.../NdsProfessionsPlugin.java` — flush e close.
- `.claude/skills/nds-hot-reload/SKILL.md` — o resumo para agentes.
