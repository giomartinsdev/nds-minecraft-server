# A cor da tag de guilda

A cor pertence à **guilda**, não ao jogador: o dono (ou um co-líder) pinta a tag
uma vez, e todo membro que escolhe mostrar aquela tag no perfil vê a mesma cor —
no baú das telas e no TAB.

## Quem pinta

| quem abre a tela | "Cor da tag" |
|---|---|
| dono da guilda | pinta |
| co-líder | pinta |
| membro comum | vê a cor; a tela explica "Só o dono ou um co-líder pinta a tag da guilda" |
| tag de admin (grant individual, sem guilda) | sempre branca; a tela explica "Tag de admin é sempre branca" |
| admin (`/ndsa`) | age como o dono, como no resto das ações de guilda |

O fluxo de telas é o que já existia: `/nds` → **Guildas** → **Tags** → **Cor da
tag** (tela `tag_colors`, 13 cores curadas). A paleta nasce marcando a cor atual
da guilda; a ação continua sendo `tags_color`, com os itens `tags.color.<nome>`.

## Onde mora

- `guilds.color` — **nome** da paleta (`red`, `gold`, …), nunca um código do
  Minecraft. **Vazio = branco**, o padrão que a tag tinha antes da paleta.
- A paleta (`white`, `gray`, `black`, `red`, `gold`, `yellow`, `green`,
  `dark_green`, `aqua`, `dark_aqua`, `blue`, `light_purple`, `dark_purple`) vive
  em `modules/api/internal/domain/guilds/tags.go`; nome fora dela é branco.
- `guild_tag_choices.color` é **histórico**: era a cor por jogador (commit
  `e21cacb`). Não é mais escrita nem lida na renderização; o backfill do boot a
  usa uma vez para dar cor inicial às guildas.

## Como a cor efetiva é resolvida

Em todo lugar que desenha a tag — mapa do TAB (`GET /v1/guilds/tags` com
`colors=1`), tela de Tags, placeholder `{guild_tag}`, card/listas de guildas —
o valor sai de uma regra só:

1. a tag escolhida bate com `upper(guilds.tag)` (a mesma comparação do índice
   único `guilds_tag_unique`)? então usa `guilds.color`;
2. senão (tag de admin, sem guilda), branco.

`colors=1` devolve `&<código><TAG>` (`&cLOB`); sem `colors=1` a tag viaja crua
(`LOB`), como um plugin antigo espera. A expansão do PlaceholderAPI traduz `&`
para `§` antes de desenhar.

## Migração e backfill

Tudo em `modules/api/internal/postgres/schema.sql`, na ordem em que o DDL sobe
(a migração fica **depois** de `guilds`, `guild_members` e `guild_tag_choices`,
que o backfill lê):

```sql
ALTER TABLE guilds ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';
```

e um `UPDATE` idempotente que roda em todo boot: para cada guilda com
`color = ''`, conta `guild_tag_choices.color` dos **membros** cuja tag
escolhida bate `upper(guilds.tag)` e grava a cor **mais usada**. Empate cai no
nome da cor (ordem determinística — a paleta não é duplicada no SQL). Guilda que
já tem cor **nunca** é sobrescrita, então pintar à mão no banco é definitivo.

Se o backfill encontrar zero votos (guilda nova, ou sem cor antiga), a guilda
continua `''` = branco.

## Eventos

Pintar publica `guild.tag_color_chosen` (`GuildTagColorChosen`: guild, tag, cor,
autor, instante) no journal de auditoria. O antigo `guild.tag_color_chosen` por
jogador (`TagColorChosen`) foi removido: nenhum consumidor o lia, e a cor por
jogador deixou de existir como regra.

## Testes

```bash
cd modules/api
go test ./tests/ -run 'TestGuildTags$' -count=1 -v
go test ./tests/ -run 'TestGuilds$'    -count=1
```

`guild_tags.feature` cobre: dono pinta e todos os membros veem, co-líder pinta,
membro comum é recusado (tela e ação), tag de admin branca mesmo com a linha
histórica do jogador dizendo outra cor, troca de tag mostrando a cor da guilda
nova, e o backfill (o cenário reaplica o schema, como o boot faz).
