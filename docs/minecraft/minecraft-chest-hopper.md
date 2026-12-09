> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Baús: quais nascem com funil bloqueado

Runbook da trava de funil do **ChestLockLite** (jar de terceiro, 1.3.0), no
servidor de produção da Enxada (`f0431aea`). Horários do painel em UTC.

## O que a trava é

`plugins/ChestLockLite/locks.db` é SQLite e mora no container do jogo. A tabela
`chest_locks` tem a coluna `hopper_enabled` (1 = funil puxa/entrega, 0 = não).

O plugin cria a tabela com **`hopper_enabled INTEGER DEFAULT 1`** e o INSERT de
um baú novo **não passa a coluna**. Ou seja: todo baú nasce com funil liberado,
e é assim que 137 baús de 22 donos viravam duto de item numa auditoria em
2026-12-08.

## O que foi aplicado (2026-12-08, 13:26 do servidor)

1. os 137 baús existentes foram para `hopper_enabled = 0` (comando do GUI, já
   feito antes — backup `locks.db.bak-hopper-20261208-1209`);
2. o **padrão dos novos** foi invertido por um trigger, sem alterar o jar:

```sql
CREATE TRIGGER IF NOT EXISTS chest_locks_hopper_default
AFTER INSERT ON chest_locks
BEGIN
    UPDATE chest_locks SET hopper_enabled = 0 WHERE id = NEW.id;
END
```

O toggle do GUI usa `UPDATE`, então o dono continua liberando o funil quando
quiser. O trigger só decide o **estado inicial**: baú novo nasce bloqueado.

## Por que um trigger, e não o default da tabela

SQLite não tem `ALTER COLUMN`, e recriar a tabela mexeria no schema de um plugin
de terceiro. O trigger é a única forma de mudar o padrão sem tocar no jar e sem
restart — e sobrevive ao boot: o `createTables()` do plugin usa
`CREATE TABLE IF NOT EXISTS`, que não remove triggers.

## Como aplicar de novo (outro servidor, banco restaurado)

`/tmp/chest_hopper_default.py` faz a troca inteira: baixa o banco, aplica o
trigger, sobe como `.next`, troca os nomes, recarrega e confere. Ele documenta
as duas pegas do painel:

- `files/rename` é PUT, recebe `{"root","files":[{"from","to"}]}` com nomes
  **relativos ao root**; com caminho absoluto responde 204 e **não renomeia**;
- o plugin recusa `cl reload` do console (`This command can only be used by
  players!`). O que funciona é o Essentials: **`sudo <jogador> cl reload`**.

## A pegadinha que quase custou caro

O plugin mantém a conexão SQLite **aberta no inode**. Renomear o `locks.db`
não fecha essa conexão: o plugin passa a escrever no arquivo que virou backup e
cada escrita falha com

```
[SQLITE_READONLY_DBMOVED] The database file has been moved since it was opened
```

Por isso a ordem é: subir o `.next`, trocar os nomes e **imediatamente**
recarregar. Qualquer janela sem o reload deixa o plugin sem escrita. Se o reload
não acontecer, o script devolve os nomes (rollback) antes de mais nada.

## Verificar

```bash
python3 /tmp/chest_hopper_default.py status   # conta e lista quem tem funil
```

A prova de que o padrão inverteu é um baú criado **depois** do reload nascer com
`hopper_enabled = 0` — não basta o trigger existir.

```sql
select owner_name, x, y, z, hopper_enabled, created_at
from chest_locks where created_at > '<hora do reload>' order by created_at;
```

Medido em 2026-12-08, reload às 13:26 do servidor:

```
('Tio_Kau', -527, 132, -1470, 0, '2026-12-08 16:36:06')   <- bloqueado
```

Total depois: 151 baús, 143 bloqueados / 8 liberados (os 8 são toggles que os
donos fizeram ou baús criados nos minutos anteriores à troca).

## Rollback

O banco anterior fica em `plugins/ChestLockLite/locks.db.bak-trigger-<stamp>`.
Para voltar **inclusive o padrão**: renomeie o ao vivo para `locks.db.new`,
o backup para `locks.db` e rode `sudo <jogador> cl reload` (mesma janela, mesma
regra: reload imediato).
