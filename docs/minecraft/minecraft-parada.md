# Parar o NDS inteiro: a manutenção de um botão

Existe um interruptor ACIMA dos módulos: `/ndsa` → **Módulos** → primeira linha,
**"NDS no ar"**. Um clique para o NDS; o mesmo clique religa.

## O que "parado" significa

- Todo menu de jogador responde com a tela **"NDS em manutenção"** (uma barreira,
  sem dados da tela pedida). Nenhuma linha de nenhum módulo é lida do banco.
- Todo clique de jogador — inclusive de um menu que já estava aberto, e uma
  resposta de prompt digitada no chat — responde
  "&cO NDS está em manutenção. Volte em instantes.".
- **O admin não é parado.** O painel (`/ndsa`) continua abrindo normalmente, e é
  por ele que se religa. Trancar o admin junto com os jogadores transformaria
  uma manutenção em outage que só um console SQL desfaria.
- Nada é apagado: `module_flags` fica exatamente como estava, e religar devolve
  todas as telas na próxima abertura.

## Onde mora o estado

`server_settings`, chave `maintenance`, valor `on` ou `off`. **Sem linha = no
ar** — banco novo nunca nasce em manutenção. O audit journal registra a mudança
(o trigger de `server_settings`), com o autor do evento.

## Quando usar

- **Rollout da API** (`dev` → `main`): parar → deixar a mensagem chegar aos
  jogadores → push → conferir o pod novo → religar.
- **Janela de manutenção** em que nenhum menu deve abrir (mudança de schema
  grande, importação, correção de dados).

## Parada numa versão ANTIGA da API

O master (`server_settings.maintenance`) só vale depois que a API que o lê está
no ar. Para parar antes disso — ou se o painel estiver inacessível — use o que a
versão antiga já entende: **desligar todos os módulos em `module_flags`**:

```sql
-- parar
INSERT INTO module_flags (module, enabled)
SELECT m, false
FROM unnest(ARRAY['poll','shop','storage','shelf','voice','statistics',
                  'professions','ledger','inbox','hearts','pix','ndscoin',
                  'guilds','notifications']) AS m
ON CONFLICT (module) DO UPDATE SET enabled = false, updated_at = now();

-- religar (restaura o estado que o admin tinha antes)
-- guarde o snapshot ANTES de parar: SELECT module, enabled FROM module_flags;
```

A tela de módulos (`admin_modules`) continua acessível ao admin nos dois
caminhos: ela é o módulo `toggles`, que não tem interruptor.

## Diferença para "módulo desligado"

| | módulo desligado (`module_flags`) | NDS parado (`maintenance`) |
|---|---|---|
| Alcance | as telas e cliques DAQUELE módulo | todas as telas e cliques de jogador |
| O que o jogador vê | a tela do módulo com "Módulo desligado" | a tela "NDS em manutenção" |
| Admin | vê o mesmo aviso (pode religar em Módulos) | entra normalmente |
| Estado guardado | por módulo | um só, acima de todos |
