# Profissões — Poção Potente (Alquimista) no teto vanilla

Corrigido em **13/12/2026**, no dev, por `tools/ndshot/nds-hotdeploy.sh --dev
ndsprofessions` (`/plugman reload NDSProfessions`, sem restart e sem kick).
Produção não foi tocada.

## O bug

A habilidade de nível 15 do Alquimista ("Poção Potente", `BREW_STRONGER`) não
fazia nada nas poções que o jogador ferve. `AbilityEngine.strengthen()` lia
`PotionMeta.getCustomEffects()`, e poção vanilla **não tem** custom effects: o
efeito mora no tipo base (`PotionMeta.getBasePotionType()`). A lista vinha
vazia e a habilidade não pagava.

Onde ela pagava (poção feita por plugin, com custom effects) ela subia
`Math.min(10, amplifier + 1)`: dava para chegar a nível XI, coisa que o jogo
nunca tem. Era o oposto do Encantador, que trava no teto vanilla.

## O que passa a valer

O upgrade é o **item vanilla**, não um efeito montado à mão:

| Antes | Agora |
|---|---|
| `getCustomEffects()` vazio → nada acontece | lê o **tipo base** da poção |
| `amplifier + 1` até 10 | troca para a variante `strong_*` da poção (`strength` → `strong_strength`) |
| item com custom effects (não empilha com poção normal) | item 100% vanilla: empilha, Geyser/Bedrock entende, tooltip é o do jogo |
| — | poção já no teto (qualquer `strong_*`) não tem `strong_strong_*` e fica como está |
| +25% de duração | duração é a da variante forte (o +25% continua só para poção de plugin, que não tem tier vanilla acima) |

O teto é o do jogo, consultado no `Registry.POTION` pelo nome `strong_<base>`.
É a mesma regra do Encantador — `min(teto vanilla, nível + 1)` — com a tabela
que o próprio Minecraft já tem: poção nova numa versão futura entra sozinha.

## O que muda para o jogador

- 40% por fornada; quando o roll passa, **as três poções da mesa** saem na
  variante forte (é a mesma fornada).
- Força I → Força II, Velocidade I → II, Cura I → II, Tartaruga → Mestre
  Tartaruga forte (Resistência IV, Lentidão VI) — exatamente o que uma
  **glowstone dust** faria.
- Poção que não tem variante forte no vanilla (Fraqueza, Água, Estranha) não
  sobe; a habilidade não inventa nível.
- A duração é a da variante forte (metade da normal), como no vanilla. A linha
  "e 25% mais duração" saiu do card.
- Custo: a habilidade virou "40% de chance de uma glowstone grátis" na fornada.

## Card

O texto vem do `Catalog.java` do plugin (o menu desenha o que ele manda):

```
Antes: 40% de chance de preparar poções com +1 nível e 25% mais duração.
Agora: 40% de chance de +1 nível na poção, até o teto vanilla.
```

O fixture do renderer em `modules/api/tests/professions_steps_test.go` foi
atualizado junto (é o que o teste da API compara).

## Verificação

- `mvn -o test` — 8 classes, todas verdes; `ProfessionBalanceTest` fixa o card
  novo e a regra de duração (`stretched`: 1800 → 2250, instantâneo segue 1).
- `go test ./tests/ -count=1` — verde (fixture do menu).
- Ao vivo no dev (`tools/mc-agent/live-potion.mjs`): bot nível 15 ao lado da
  mesa, RCON enche as três garrafas `awkward` e põe blaze powder; a fornada
  saiu com as três em `minecraft:strong_strength` e **sem** `custom_effects`.
  4 PASS / 0 FAIL.

## O que não foi feito

- Produção: o jar do dev **não** foi para o painel. Subir exige ordem explícita
  do dono; o caminho é o mesmo (`--panel ndsprofessions --sim-eu-sei`) ou o
  próximo restart de janela.
- `BREW_SAVE` (Ingrediente Econômico) e a atribuição da mesa por proximidade
  (`AbilityEngine.nearby`) não mudaram.
