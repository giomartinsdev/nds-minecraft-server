> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Backup do banco antes do v2

Feito em **2026-12-07 03:20 UTC**, antes de o servidor entrar no "v2" (moedas,
rankings, baú virtual, votações e loja recomeçando do zero). O snapshot é uma
cópia congelada do estado v1; a limpeza das tabelas de jogador foi executada
depois, às **03:26 UTC** (ver "Limpeza executada" abaixo).

## Duas camadas, de propósito

| camada | onde | tamanho | para quê |
|---|---|---|---|
| schema `backup_v1` | Postgres `minecraft` (cluster, `persistence`) | 461 MB | consultar sem sair do banco; copiar tabela por tabela de volta |
| dump lógico (`pg_dump -Fc`) | VPS `/home/ubuntu/backups/` e Mac `~/Backups/minecraft/` | 36 MB | restaurar o banco inteiro em outro lugar |

O schema é a cópia "quente" (está no mesmo Postgres, sujeita ao mesmo disco); o
dump é a cópia fora do cluster. Um não substitui o outro.

## O que o snapshot contém

`backup_v1` tem as **33 tabelas** de `public` copiadas com
`CREATE TABLE (LIKE ... INCLUDING ALL)` + `INSERT ... SELECT`, numa transação
`REPEATABLE READ` (snapshot consistente mesmo com o banco recebendo escrita):

- **408.192 linhas** no total;
- `backup_v1.snapshot_info` registra data, origem e totais;
- a contagem de cada tabela foi conferida contra `public` na mesma transação —
  divergência abortava tudo.

As tabelas do backup **não** têm FK nem trigger (o `LIKE` não copia), então
mexer nelas não mexe em `public`. O schema não é usado pela aplicação; o role do
`minecraft-api` não tem privilégio nele.

O que **não** está aqui porque não é banco: mundo, `scoreboard.dat`, `playerdata`
(já zerados) e o `professions.db` do NDSProfessions (SQLite, fica no servidor de
jogo). Se o v2 for resetar profissões, arquive esse arquivo à parte.

## Arquivos do dump

```
/home/ubuntu/backups/minecraft-pre-v2-20261207T032020Z.dump
   sha256 fcc8f527eb6eb14229704f24f8120bfebe7f7b9f3886f36255567cf9821b6a87

/home/ubuntu/backups/minecraft-pre-wipe-20261207T032615Z.dump
   sha256 b5c67079002bc167b1cea9e3c13267267a1b08562aeb4b9392a12e12479ef80a

/home/ubuntu/backups/minecraft_dev-pre-v2-20261207T032020Z.dump
   sha256 31864bb8c89225ef42356c0b2ef39bd6e8e1ba79732d2b37a2fa9da23a5ef79c
```

O `pre-wipe` é o estado exato do instante da limpeza (servidor parado, 72 MB);
o `pre-v2` é o snapshot anterior, com o schema `backup_v1` correspondente.

Cópia idêntica em `~/Backups/minecraft/` na máquina local (mesmos checksums).
O dump é `custom format` (`-Fc`), 164 objetos no TOC — validado com
`pg_restore -l`.

## Conferir

```bash
ssh ubuntu@168.138.135.6 '
  POD=$(sudo -n k3s kubectl -n persistence get pod -l app.kubernetes.io/name=postgres -o jsonpath="{.items[0].metadata.name}")
  U=$(sudo -n k3s kubectl -n persistence get secret postgres -o jsonpath="{.data.POSTGRES_USER}" | base64 -d)
  sudo -n k3s kubectl -n persistence exec $POD -- psql -U "$U" -d minecraft \
    -c "select * from backup_v1.snapshot_info" \
    -c "select count(*) from backup_v1.wallets"'
```

## Limpeza executada (03:26 UTC)

Servidor de jogo parado, um único `TRUNCATE` (57 ms) nas tabelas de jogador:

- **moedas/recompensas**: `wallets`, `daily_claims`, `welcome_bonuses`,
  `mission_baselines`, `mission_claims`
- **ranking**: `player_stats`
- **mercado**: `shop_listings`, `shop_shelf`, `shelf_state`, `sales`
- **baú virtual**: `storage_slots`, `storage_state`
- **enquetes/votações**: `polls`, `poll_options`, `poll_votes`
- **caixa de entrada**: `inbox_reads`
- **loja antiga da prefeitura**: `special_purchases`, `special_shop_balance`,
  `treasury`, `treasury_payouts`
- **NDSHearts**: `nds_hearts_owners`, `nds_hearts_progress`,
  `nds_hearts_cooldowns`

Mantidos de propósito:

- **UI/config**: `screens`, `screen_items`, `ui_icons`, `server_settings`,
  `module_flags`, `dev_bootstrap`
- **config da loja antiga** (inerte, nenhum código lê): `special_shop_items`,
  `special_shop_overrides`
- **histórico financeiro**: `pix_transfers` (0 linhas na época)
- **trilha**: `audit_journal` (274.201 linhas, append-only) — preserva o que
  aconteceu no v1
- **snapshot**: `backup_v1`

Verificado por contagem (23 tabelas em zero) e pela API com o servidor de volta:
`/v1/wallets`, `/v1/storage`, `/v1/shelf` e `/v1/announcements` vazios,
`/v1/nds-hearts/owners` 200, boot sem erro.

## Restaurar

Banco inteiro, num banco novo (não sobrescreve `minecraft`):

```bash
ssh ubuntu@168.138.135.6 '
  POD=$(sudo -n k3s kubectl -n persistence get pod -l app.kubernetes.io/name=postgres -o jsonpath="{.items[0].metadata.name}")
  U=$(sudo -n k3s kubectl -n persistence get secret postgres -o jsonpath="{.data.POSTGRES_USER}" | base64 -d)
  sudo -n k3s kubectl -n persistence exec $POD -- createdb -U "$U" minecraft_restore
  sudo -n k3s kubectl -n persistence exec -i $POD -- pg_restore -U "$U" -d minecraft_restore --no-owner \
    < /home/ubuntu/backups/minecraft-pre-v2-20261207T032020Z.dump'
```

Uma tabela específica, a partir do schema (depois de o v2 já ter resetado):

```sql
BEGIN;
TRUNCATE public.wallets;
INSERT INTO public.wallets SELECT * FROM backup_v1.wallets;
COMMIT;
```

Sequências não estão em `backup_v1`; se restaurar tabelas com `serial`, rode
`setval` a partir do maior id restaurado.
