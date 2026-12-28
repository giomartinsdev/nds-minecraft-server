# Dimensões — ingressos pagos para Nether e The End

O `NDSDimensions` vende passes temporários para Nether e The End pelo NPC
**Guardião das Dimensões**. A API é dona das regras e do estado; o plugin Java
só executa NPC, GUI, bloqueio de portais, teleporte e contagem.

## Onde muda cada coisa

| O que | Onde | Como muda |
|---|---|---|
| preço e duração dos ingressos | `server_settings`, chaves `ndsdimensions.*` | `/ndsa` → **Dimensões** → clique no valor → digite o número; o plugin relê a cada `sync-seconds` (10 s por padrão) |
| catálogo do painel (nome, ícone, faixa, padrão) | `modules/api/internal/domain/dimensions/admin.go` | deploy da API (`main`) |
| textos, título da GUI e spawns | `server_settings` / config.yml / `/ndsdim setspawn` | API + reload/sync do plugin |
| código Java (NPC, portal, sessões) | `modules/dimensions/` | release do jar + hot reload documentado |

O painel grava em `server_settings` e a rota pública
`GET /v1/nds-dimensions/config` devolve a configuração resolvida que o plugin
aplica. A compra (`POST /v1/nds-dimensions/purchase`) lê o preço/duração do
banco na mesma transação do débito, então uma alteração no `/ndsa` vale
imediatamente para a próxima compra, mesmo antes do próximo sync do plugin.

## Faixas

- Preço (Nether/The End): `0` a `1.000.000.000` NDSCoins (padrão `9999`).
- Duração (Nether/The End): `1` a `86.400` segundos (padrão `1800` = 30 min).

Valor fora da faixa ou não numérico é recusado no prompt, sem gravar.

## Fluxo do admin

1. `/ndsa` → **Dimensões**.
2. Clique em **Preço do Nether**, **Preço do The End**, **Duração do Nether** ou
   **Duração do The End**.
3. Digite o novo número no prompt; o painel re-renderiza com o valor novo.
4. Em até 10 s o plugin aplica no GUI do NPC (e o `/ndsdim reload` força na hora).

O bloqueio de portais continua valendo para todos, inclusive OPs: só um ingresso
ativo comprado libera a dimensão.
