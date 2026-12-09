> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Diário de auditoria

Toda mutação de **custódia** (`storage_slots`, `shop_shelf`, `shop_listings`),
**dinheiro** (`wallets`, `treasury`, `treasury_payouts`, `daily_claims`,
`special_purchases`), **voto** (`poll_votes`) e **estado de operação**
(`module_flags`, `sales`) grava uma linha em `audit_journal`. Todo evento de
domínio publicado no bus grava na MESMA tabela, com `source = 'event'`.

Nada disso depende de o código lembrar: quem escreve é o Postgres, por trigger.

## Por que no banco

`storage.Repo.Trim` corrige um depósito com

```sql
UPDATE storage_slots SET qty = $2 WHERE id = $1
```

Isso **sobrescreve** a quantidade. Um log escrito pela aplicação precisaria
registrar o valor anterior em cada um dos quatro caminhos (depositar, retirar,
restaurar, corrigir) e um caminho novo que esquecesse ficaria invisível. O
trigger vê a linha inteira antes e depois, então o `64` que o `UPDATE`
descartou continua no diário.

## Uma tabela, três origens

| pergunta | `source` | o que a linha guarda |
|---|---|---|
| como a linha estava às 3h05 | `trigger` | `before` / `after` completos |
| quem fez o quê, e quando | `event` | `actor_uuid`, `payload` |
| um fluxo que não é nem linha nem evento | `app` | `actor_uuid`, `payload` |

`entity` diz sobre o quê: a tabela (`trigger`), o nome do evento (`event`) ou a
ação (`app` — `SYNC`, `SHELF_SYNC`, `set`, `reset`, `reset_all`).

Antes eram QUATRO tabelas (`audit_journal`, `event_journal`,
`storage_audit_log`, `ui_icons_audit`). As três menores foram copiadas para
`audit_journal` no boot que as derrubou. Quatro respostas para "o que
aconteceu" é uma a mais do que alguém consegue reconciliar: no dia em que duas
discordassem, ninguém saberia qual vale.

`before`/`after` guardam a linha inteira em JSONB, incluindo `item_data` (o
payload opaco do item). Dá para reconstruir o item, não só contá-lo.

## Reconstruir o baú de um jogador num instante

```sql
-- Estado de cada slot às 03:47 de 17/11, reconstruído do diário.
SELECT row_key,
       after->>'slot'      AS slot,
       after->>'material'  AS material,
       after->>'item_name' AS item,
       (after->>'qty')::int AS qty
  FROM (
    SELECT row_key, after,
           row_number() OVER (PARTITION BY row_key ORDER BY id DESC) AS pos
      FROM audit_journal
     WHERE source = 'trigger'
       AND entity = 'storage_slots'
       AND actor_uuid = '<uuid-do-jogador>'
       AND at <= '2026-11-17 03:47:00-03'
  ) t
 WHERE pos = 1
   AND after->>'removed_at' IS NULL
 ORDER BY (after->>'slot')::int;
```

`qty` é o valor **daquele instante**, mesmo quando um `Trim` posterior o
sobrescreveu na tabela viva.

## Achar quem depositou

```sql
SELECT at, entity AS event, payload->>'ItemName' AS item, payload->>'Qty' AS qty,
       payload->>'Slot' AS slot
  FROM audit_journal
 WHERE source = 'event'
   AND entity = 'storage.item_stored'
   AND actor_uuid = '<uuid-do-jogador>'
 ORDER BY at DESC;
```

## Reverter uma mutação

```sql
-- O que a transação mudou junto (mesmo commit = mesmo txid).
SELECT id, source, entity, op, row_key, before, after
  FROM audit_journal
 WHERE txid = <txid>
 ORDER BY id;
```

Para desfazer, `after` → `before` naquela tabela. O diário é append-only: a
correção entra como linha nova, com `op = 'UPDATE'` e o `before` igual ao
`after` que você está desfazendo.

## Limites conhecidos

- **Ator.** `audit_journal.actor_uuid` é o dono da linha nas linhas de
  `trigger`, não quem clicou. Uma tabela sem coluna de jogador (`module_flags`)
  registra a mudança sem autor; o autor está na linha de `source = 'event'`,
  quando o fluxo publica evento. Nas linhas de `app` o ator é quem executou o
  fluxo (o admin que trocou o ícone, o jogador que sincronizou o baú).
- **Volume.** `screens`, `screen_items`, `special_shop_items`,
  `special_shop_overrides` (reescritos pelo seed a cada boot),
  `player_stats` e `inbox_reads` **não** são auditados: encheriam o diário com
  boot e perfil, escondendo o que importa.
- **`poll_votes` sem `row_key`.** A linha não tem `id` nem `player_uuid`: a
  cadeia de chaves do trigger não acha nada e grava `row_key = ''`. A linha
  ainda diz **quem** (`voter_uuid`/`voter_name`), o que muda e quando; só não
  dá para agrupar por chave sem `(before->>'poll_slug', before->>'voter_uuid')`.
- **`poll.vote_cast` sem nome.** O evento carrega `VoterUUID` e não
  `VoterName`, então `audit_journal.actor_name` fica vazio nele. O nome existe
  na linha de `trigger` do mesmo voto (`source = 'trigger'`, `entity =
  'poll_votes'`) — medido: 6 eventos, 6 sem nome; 3 linhas de auditoria com nome.
- **PITR.** `archive_mode=off`. O diário cobre o que passou pelo banco; um
  desastre que perca o banco ainda perde até 24h (backup diário 03:00 UTC).
- **Imutável por trigger.** `UPDATE`/`DELETE` em `audit_journal` são recusados
  para as três origens. Em produção, nada remove linha. Os testes usam
  `TRUNCATE`, que não passa pelo trigger de linha.

## Onde está no código

- `modules/api/internal/postgres/schema.sql` — a tabela, a migração das
  três antigas, a função `audit_journal_write()` e os triggers.
- `modules/api/internal/domain/journal/journal.go` — observador do bus
  que grava `source = 'event'`.
- `modules/api/internal/shared/cqrs/bus.go` — `Observe`, o gancho que vê
  todo evento sem lista por tipo.
- `modules/api/internal/domain/storage/repo.go`,
  `internal/domain/shelf/repo.go`, `internal/domain/icon/repo.go` — as escritas
  de `source = 'app'`.
- `modules/api/tests/features/audit.feature` — 16 cenários.
- `modules/api/tests/features/audit_single_table.feature` — 9 cenários
  da tabela única.
