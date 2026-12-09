> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Backup diário do banco do Minecraft no WhatsApp

Dois jobs cobrem o banco, com recortes e destinos diferentes:

| job | quando (BRT) | o que leva | destino | retenção |
|---|---|---|---|---|
| `pg-backup` | 03:00 | todas as bases, incluindo `audit_journal` e `backup_v1` | MinIO (`pg-backup/`) | 30 dias |
| `minecraft-backup-whatsapp` | 00:00 | base `minecraft` sem os DADOS da auditoria e sem `backup_v1` | WhatsApp do dono, como anexo | o chat |

O segundo é o "backup de meia-noite" que chega no celular. Ele é pequeno de
propósito: sem os dados do `audit_journal` (80% do volume, já no MinIO) e sem o
snapshot `backup_v1` (que é um backup dentro do banco), o dump fica na casa dos
~100 KB. Um `.dump` de 70 MB por dia no WhatsApp seria 2 GB por mês.

## O caminho

```
CronJob (persistence)                  alert-relay (observability)          Evolution API
pg_dump -Fc  ->  wget --post-file  ->  POST /backup  -> sendMedia  ->  documento no WhatsApp
pg_dump falhou -> wget /text       ->  POST /text    -> sendText
```

- Manifestos: `deploy/apps/persistence/minecraft-backup-whatsapp/` e
  `deploy/apps/observability/observability/alert-relay.yaml`.
- O job usa a imagem do `deploy/postgres` (mesmo `pg_dump`) e o `wget` do
  busybox; não há imagem nova no cluster.
- O dump vai em **base64**, não cru: o `wget` do busybox trunca `--post-file`
  no primeiro byte NUL, e o `.dump` tem um na assinatura (byte 8). Medido em
  2026-12-07: um dump de 87 KB chegou ao relay como 7 bytes.
- O relay decodifica, compara com `X-Backup-Size` (o tamanho que o job leu do
  arquivo) e **recusa truncado com 400** — um anexo cortado nunca vira
  documento. O teto é **16 MiB** (413), também sobre o tamanho decodificado.
- Destinatário: `ALERT_WHATSAPP_NUMBER` do `alert-relay` (o mesmo dos alertas).

## Falha

Cada passo do job é `|| falhar`: o próprio job manda um texto curto pelo
`/text` antes de sair com erro. `backoffLimit: 1` dá uma retentativa para erro
transitório — o dono pode receber o aviso da primeira tentativa mesmo que a
segunda passe.

Se o `pg_dump` sair 0 mas o arquivo estiver corrompido/truncado, o
`pg_restore --list` pega: é a diferença entre "criou arquivo" e "arquivo
restaurável". Dump abaixo de 1 KB também é tratado como falha.

## Testar sem esperar a meia-noite

```bash
ssh ubuntu@168.138.135.6 '
  sudo -n k3s kubectl -n persistence create job --from=cronjob/minecraft-backup-whatsapp \
    backup-teste-$(date +%H%M%S)
  sudo -n k3s kubectl -n persistence get jobs -l app.kubernetes.io/name=minecraft-backup-whatsapp'

# log do job (deve terminar em "== enviado:")
ssh ubuntu@168.138.135.6 'sudo -n k3s kubectl -n persistence logs job/<nome-do-job>'

# log do relay (deve dizer "backup enviado (N bytes, arquivo.dump)")
ssh ubuntu@168.138.135.6 'sudo -n k3s kubectl -n observability logs deploy/alert-relay --tail=20'
```

Smoke test sem tocar em banco/WhatsApp: `POST /text` com qualquer texto e
`POST /backup` com um arquivo pequeno e `X-Backup-Filename`.

## Restaurar o anexo

O `.dump` é `custom format` (`-Fc`), restaurável com o mesmo `pg_restore` 17.x:

```bash
pg_restore -d minecraft_novo --no-owner minecraft-v2-AAAAMMDDTHHMMSSZ.dump
```

Para conferir antes de restaurar: `pg_restore -l minecraft-....dump | head`.
