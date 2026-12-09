> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Profissões — o que entrou no restart de 2026-12-08

Aplicado de madrugada, **sem tocar no servidor em execução**. O jar novo já está
em `/plugins/NDSProfessions.jar` na Enxada; o plugin antigo continua rodando em
memória até o restart automático. Às **06:00 BRT** o painel faz `power stop` e às
**06:15** `power start` — não há restore de backup nesse horário (o backup roda
05:00 e só cria arquivo). O jar entra no boot.

## O que muda para o jogador

| Sistema | Antes | Agora |
|---|---|---|
| Netherite (espada, machado, lança, picareta, armadura) | **zero XP** em toda profissão | paga a profissão dona do item, faixa `netherite` (200 XP) |
| Alquimista — cana-de-açúcar | 50 XP (renovável por pilha) | **5 XP** |
| Alquimista — fungo do Nether | 5 XP (porta de toda poção) | **50 XP** |
| Machado | ferramenta (pagava Ferramenteiro) | **arma e ferramenta** (paga Ferreiro **e** Ferramenteiro, no craft e na mesa) |
| Ferreiro — combate | só subia craftando | também sobe abatendo com arma (3/6/9 por dimensão) |
| Bônus de craft (2ª habilidade, nível 15) | 30% de chance | **garantido** em toda peça craftada |
| Curva de nível | travava no nível 8 (primeira habilidade é nível 10) | níveis 1–8 com o mesmo acumulado, 9–20 mais suave |
| Jogador sem profissão | nada avisava | aviso no chat uma vez por sessão |
| Vitrine do Ferreiro | card "Arma Reforçada" mostrava **machado** | mostra espada |

Ninguém perde nível: a curva só ficou mais barata no meio, e o `load` normaliza
para cima. Na base real, 3 jogadores que estavam no nível 4 subiram para o 5.

## O que foi feito no banco

No boot, o plugin:
1. tira uma cópia `professions.db.bak-antes-remover-sub`;
2. remove as colunas `sub_prof` / `sub_level` / `sub_xp` (a sub profissão volta na
   v2, em tabela própria);
3. apaga linhas fantasma (sem profissão **e** sem XP) e nomes duplicados.

Rodado contra a cópia real de produção: **53 → 39 linhas**, e as **39/39 com
profissão foram preservadas**. Cada passo tem `catch` próprio: se a limpeza
falhar, a tabela fica como está e o plugin sobe normal — uma arrumação nunca
desabilita a feature.

## Como voltar atrás (se algo der errado)

O jar antigo está no servidor e foi conferido por hash:

```
/plugins/NDSProfessions.jar.bak-20261208T0527Z   (md5 bb3e9c934279b0ac3474b6bfd5c093de)
```

Para reverter: pare o servidor, copie esse `.bak-...` por cima de
`NDSProfessions.jar`, suba. O banco **não precisa** ser revertido (o código
antigo lê as 5 colunas que ficaram), mas se quiser, a cópia pré-migração está em
`/plugins/NDSProfessions/professions.db.bak-antes-remover-sub`.

## O que conferir depois das 06:15

1. `plugins/NDSProfessions/professions.db.bak-antes-remover-sub` existe.
2. No log: `NDSProfessions ready: 15 professions...` e **nenhuma** linha
   `migration skipped` (se aparecer, a limpeza não rodou — o jogo segue normal).
3. `sqlite3 professions.db "select count(*) from player_data;"` → deve dar ~39 e
   só crescer com quem escolher profissão.
4. Menu de profissões: card do Ferreiro com espada; tabela do Alquimista com
   fungo 50 / cana 5; Ferreiro com as linhas de abate.
5. Teste real: jogador Ferreiro upa uma armadura de diamante para netherite e vê
   XP entrar.

## O que NÃO foi feito (não estava na sua lista)

- **PR6** (custo/cooldown para trocar de profissão) — você apagou a linha.
- **PR11** (habilidade de nível 25 inalcançável) — a segunda habilidade foi
  movida de 25 para **15** na rodada seguinte (ver abaixo); 12.150 XP até lá.

## Rodada seguinte (mesma data, antes do restart)

Três ajustes pedidos depois da primeira rodada, todos no mesmo jar:

1. **Machado paga os dois lados.** O craft de machado e o upgrade para netherite
   creditam Ferreiro (`diamante`/`netherite`) **e** Ferramenteiro na mesma ação.
   Nenhum outro item passou a pagar duas vezes.
2. **Segunda habilidade no nível 15.** As 15 profissões tinham o segundo nó no
   nível 25 (215.950 XP acumulados, ~8x o líder da época). Agora o topo abre no
   **15** (12.150 XP acumulados), um alvo real para um jogador regular.
3. **Netherite confirmado.** O XP de smithing (arma, ferramenta e armadura) já
   estava no jar em produção desde os commits `8da513d8`/`1289b111`; não havia
   nada faltando. O CSV marcava P3 como pendente por engano.
- **PR9/PR10/PR14** já existiam no código (tabela de XP no menu, actionbar/som de
  level-up, ranking de profissões) — não precisaram de mudança.

## Verificação feita antes de subir

- **36 testes** JUnit no plugin (regras puras: material → profissão, faixas de
  XP, curva, migração, trim não paga).
- Migração rodada contra **cópia do banco de produção**.
- **Dois boots reais** de um Paper 26.3 local com o jar exato que está em
  produção: plugin habilita, migração aplica e é idempotente no segundo boot,
  zero exceções. Bytecode conferido idêntico ao arquivo em produção.
- Testes do espelho da API (`modules/api/tests`) verdes.
