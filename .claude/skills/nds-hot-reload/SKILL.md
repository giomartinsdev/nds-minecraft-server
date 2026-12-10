---
name: nds-hot-reload
description: Use BEFORE changing anything on the NDS Minecraft server (menu, rules, plugin code, config, restart). Decides which of the three layers a change belongs to — API/Postgres, hot reload of our three plugin jars, or a real restart — and walks the safe path with backup, verification and rollback. Load it when the user asks to change the game without kicking players, to hot reload a plugin, to edit heart/profession config, to deploy a jar, or to restart the panel server.
---

# Skill: mudar o NDS sem derrubar

Runbook completo: `docs/minecraft/minecraft-hot-reload.md`. Regras de produção:
`docs/minecraft/minecraft-ops-painel.md` e `AGENTS.md`. Este arquivo é o
resumo que decide **onde** a mudança entra.

## Regra zero

Servidor do painel (produção, `server f0431aea`) **não reinicia e não recebe
jar sem ordem explícita do dono na conversa atual**. Hot reload de plugin é
uma exceção documentada, mas também pede ordem explícita. Falhou? O servidor
fica como está e você reporta.

## Decida a camada antes de escrever código

| A mudança é… | Camada | Caminho |
|---|---|---|
| texto, ícone, slot, ordem, lore, tela, botão, toggle, enquete, notificação, guilda, seed | **1 — API** | SQL/seed no repo `modules/api`, teste, deploy `dev → main` |
| `config.yml` do NascerDoSol | **2a — config** | editar o YAML e `/ndsa recarregar` (sidebar/anti-kick ligados no boot: reload do jar) |
| catálogo/vida/passivos/preços/selos do NDSHearts | **2a — config** | editar o YAML e `/ndsa coracoes recarregar` |
| HUD/taxas do NDSProfessions | **2a — config** | editar o YAML e `/ndsa profissao recarregar` |
| código de `NascerDoSol` / `NDSHearts` / `NDSProfessions` | **2b — jar** | build + `tools/ndshot/nds-hotdeploy.sh` |
| Paper, Geyser, Floodgate, ViaVersion, datapack, mundo | **3 — restart** | janela de ~2 min ou proxy (fase futura) |

Dúvida entre 1 e 2b? Se dá para descrever como dado (número, texto, lista,
regra), é camada 1. Se precisa de um evento do jogo (dano, bloco, baú, som,
sidebar, voz), é 2b.

## Camada 1 — checklist

1. Alteração em `modules/api/internal/postgres/seed.sql` e/ou domínio.
2. **Teste primeiro** (skill `feature-first-tdd`): cenário em
   `modules/api/tests/features/*.feature` + step, incluindo banco já semeado.
3. `go test ./tests/ -count=1` verde duas vezes.
4. Commit em `dev`, CI publica a imagem, ArgoCD faz rollout do pod da API.
5. Nada de restart de jogo; o menu lê do Postgres a cada abertura.

## Camada 2a — config sem jar

```text
/ndsa recarregar              # NascerDoSol
/ndsa coracoes recarregar     # NDSHearts (reaplica vida/passivos nos online)
/ndsa profissao recarregar    # NDSProfessions
/geyser reload                # só config do Geyser
/tab reload                   # config do TAB
```

`normalizeHearts()` (selar excedente do teto) e reagendamento de varreduras
**não** rodam no reload, de propósito — nem no `/ndsa coracoes recarregar`, nem
no `/plugman reload` (uma system property marca "já bootou nesta JVM"). Mexeu
em `pvp.max-hearts`? É restart.

## Camada 2b — jar sem restart

```bash
tools/ndshot/nds-hotdeploy.sh --dev nascerdosol
tools/ndshot/nds-hotdeploy.sh --dev ndshearts --loop 20     # teste de vazamento
tools/ndshot/nds-hotdeploy.sh --panel nascerdosol --sim-eu-sei   # produção
```

O script: builda → confere jar → guarda o anterior → sobe → confere
sha/cmp → `plugman reload` → espera a linha `ready` no log → rollback
automático se falhar. Antes de produção, o `--loop 20` tem que passar no dev.

O jar **precisa** ser reload-safe. Ao mexer em lifecycle:

- `onDisable`: flush, `Scheduler.cancelTasks(this)`, fechar só seus
  inventários, desregistrar PAPI/ServicesManager, remover receitas.
- `persist=true` no PAPI não sai sozinho: guarde a expansão e `unregister()`.
- Nada de `static` mutável sem limpeza no disable.
- Ponte entre jars é por reflection + tipos do JDK/Bukkit (nunca um tipo do
  outro jar); resolver o objeto a cada chamada, não guardar a instância.

## Nunca

- `/reload confirm` do Paper — recarrega tudo no mesmo classloader e deixa
  servidor zumbi.
- Trocar jar de Paper/Geyser/Floodgate achando que reload resolve.
- `files/write` com JSON no corpo (é corpo cru: `--data-binary` +
  `application/octet-stream`).
- Imprimir token/chave em stdout; ler de arquivo.
- Rodar produção fora da janela/ordem do dono.

## Falhou?

1. Leia o log (`/logs/latest.log` no painel, `/data/logs/latest.log` no dev).
2. O script restaura o jar anterior sozinho; se não restaurou, faça o rollback
   com o `.bak-<data>` e recarregue.
3. Corrija no dev, rode de novo, e só depois repita produção.
4. Reporte o que aconteceu — não invente um restart para "voltar logo".
