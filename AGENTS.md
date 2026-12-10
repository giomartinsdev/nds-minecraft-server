# Regras para agentes neste repositório

Leia antes de qualquer operação em servidor de verdade.

1. **Servidor do painel (produção) não reinicia sem ordem explícita do dono na
   conversa atual.** Nem "restart rápido", nem "religar para conferir". Falhou
   um passo? O servidor fica parado e você reporta.
2. **`/plugins/<Plugin>/`, mundos e `.db`/`.json` são dado de jogador.** Não
   apague, mova nem "limpe" achando que é sobra de tentativa anterior. Só jar
   pode ser trocado, e com cópia do que saiu.
3. **Jar só com servidor `offline`, e só liga depois de baixar de volta e
   comparar `sha256`.** A exceção é o hot reload documentado
   (`tools/ndshot/nds-hotdeploy.sh`): servidor online, backup do jar anterior,
   jar conferido por sha256/cmp **dentro do servidor**, `/plugman reload` e
   rollback automático. Fora desse fluxo, jar continua exigindo servidor
   offline.
4. **`files/write` é corpo cru** (`--data-binary`, `application/octet-stream`);
   JSON no corpo grava o JSON dentro do arquivo. Sempre baixe e compare com
   `cmp`.
5. **Backup só vale com `is_successful: true`** e iniciado antes do incidente.
6. **Segredo não vai para stdout** — leia de arquivo, compare por hash.
7. **Não commite/push sem pedido**, e não faça deploy de API fora do fluxo
   `dev` → `main`.

Runbook completo, fluxos de upload/download e o pós-incidente de 2026-12-10:
[`docs/minecraft/minecraft-ops-painel.md`](docs/minecraft/minecraft-ops-painel.md).

## Alterar sem derrubar (leia antes de mexer em plugin/menu)

O NDS é API-first: menu, telas, textos e regras são deploy da API, sem restart.
Código dos três jars (`NascerDoSol`, `NDSHearts`, `NDSProfessions`) entra por
hot reload (`/plugman reload`, ~1 s, sem kick). Paper/Geyser/Floodgate só com
restart de janela.

- Runbook: [`docs/minecraft/minecraft-hot-reload.md`](docs/minecraft/minecraft-hot-reload.md)
- Skill para agentes: [`.claude/skills/nds-hot-reload/SKILL.md`](.claude/skills/nds-hot-reload/SKILL.md)
- Ferramenta: `tools/ndshot/nds-hotdeploy.sh` (`--dev`, `--panel`, `--loop N`)

Nunca use `/reload confirm` do Paper.
