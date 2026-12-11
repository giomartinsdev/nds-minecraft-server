# Auditoria do mundo (CoreProtect)

Runbook do log de blocos do servidor do painel. Escrito depois do incidente de
2026-12-10: duas TNTs na igreja do spawn, a noiva morta e a aliança roubada de
um baú — e **nenhuma** dessas coisas era respondível com o `latest.log`, porque
o log do Paper não registra bloco nem transação de baú.

O CoreProtect fecha esse buraco: registra quem colocou/quebrou cada bloco, quem
acendeu TNT, quem abriu baú e o que tirou/colocou, morte com assassino, chat,
comando e sessão. E permite desfazer (`/co rollback`) — a parte que o log do
Paper nunca deu.

## 1. Decisões (e por quê)

| Decisão | Valor | Motivo |
|---|---|---|
| Plugin | **CoreProtect CE 25.0** | Suporta Paper 26.3; é o padrão de log de bloco, com rollback |
| Banco | **SQLite** (`database.db`) | O heap do servidor **é** o limite do container: sem folga para o buffer nativo do DuckDB (ver 1.1) |
| Instalação | **servidor parado** | Plugin novo não entra no hot reload dos nossos jars |
| Retenção | **60 dias**, purge semanal | `auto-purge` do CoreProtect é exclusivo de build Patreon; no CE o purge é manual/agendado |
| Permissão | `op` (default do plugin) | Só os 4 ops veem histórico; staff novo entra por LuckPerms |

### 1.1 Por que SQLite e não DuckDB

O CoreProtect 25 usa DuckDB por default, com `duckdb-memory-limit: 512MB` de
memória **nativa**, fora do heap da JVM. Neste servidor isso não cabe:

```
/spark health (2026-12-10 21:13)
  heap:        used 4.9 GB / max 7.0 GiB
  non-heap:    used 0.7 GB
  container:   memory limit 7168 MB = 7516192768 bytes
  heap max:                         = 7516192768 bytes   ← mesmo número
```

O egg passa `-Xmx7G` e o limite do cgroup também é 7 GiB: o heap máximo ocupa
o container inteiro. Qualquer biblioteca nativa (DuckDB, JNI, compression) tira
memória de um lugar onde não há sobra — e `oom_disabled: true` quer dizer que o
container não é morto pelo OOM killer, e sim que a alocação falha dentro da JVM.

SQLite usa poucos MB nativos, o banco fica em um arquivo só e para 20–30
jogadores o volume é tranquilo. O preço: arquivo maior e lookup mais lento que
DuckDB — aceitável. Se um dia o plano subir de memória (ou o `-Xmx` descer),
`/co migrate-db duckdb` migra com validação, sem perder histórico.

## 2. Instalar

Só em janela com o dono mandando na conversa (regra 1 do
`minecraft-ops-painel.md`). O script faz a parte chata e verifica cada passo.

```bash
# 1. conferência: estado, jar, sha256, backup recente. NÃO altera nada.
tools/ndshot/nds-coreprotect-install.sh --check

# 2. instalação de verdade (para e sobe o servidor)
tools/ndshot/nds-coreprotect-install.sh --install --sim-eu-sei --announce 120
```

O `--install` faz, nesta ordem:

1. exige backup `is_successful: true` com menos de 120 min (senão aborta);
2. avisa no chat (`--announce 120` = 2 min de contagem);
3. para o servidor e espera `offline` (4 min de limite);
4. sobe o jar e a config **com o servidor parado**;
5. baixa os dois de volta e compara `cmp` byte a byte; diferente = servidor
   fica parado e o script sai com erro;
6. sobe o servidor, espera `Done (`, confere as linhas do CoreProtect no log e
   o `database.db` em `/plugins/CoreProtect/`;
7. roda `co status` no console e mostra a resposta.

O jar vem **pinado** no script (`CoreProtect-CE-25.0.jar`,
sha256 `830ae2ed…c06fed`, do Modrinth) e é baixado se não estiver em
`~/Downloads/nds-coreprotect/`. Trocar de versão = trocar as 3 constantes do
topo do script, nunca `curl` solto no servidor.

### 2.1 Teste de fumaça (2 min, logo depois do boot)

Como op, no spawn:

```text
coloque um bloco qualquer            # tem que aparecer "placed" no /co l
/quebre o bloco
/co l r:5 t:2m                      # o seu nome nas duas linhas
/co i                               # inspetor ligado; clique num baú e veja o histórico
```

Se o `/co l` voltar vazio com o servidor rodando, confira `/co status` e o log:
`plugins/CoreProtect/config.yml` pode ter ficado com `block-place: false`
(edição manual) — default é `true`.

### Desfazer a instalação

```bash
tools/ndshot/nds-coreprotect-install.sh --rollback --sim-eu-sei
```

Ele para o servidor, **renomeia** o jar para `/plugins/CoreProtect-CE-25.0.jar.failed-<data>`
e sobe de novo. `plugins/CoreProtect/` (config + banco) **não** é tocado: é dado
de jogador, e voltar atrás é só renomear o jar de volta.

## 3. Permissão

O plugin já nasce com `coreprotect.lookup`, `coreprotect.inspect`,
`coreprotect.rollback` etc. em `default: op`. Os ops atuais (`CAP_y_`,
`UkesleyJ`, `Thiagooxsila`, `MedidorStats`) já podem usar.

O `/co` em si (`coreprotect.co`) é `default: true` — todo mundo pode digitar,
mas sem `coreprotect.lookup` a resposta é "sem permissão". Se quiser um staff
sem rollback:

```text
/lp group moderador permission set coreprotect.lookup true
/lp group moderador permission set coreprotect.inspect true
/lp group moderador permission set coreprotect.lookup.container true
/lp group moderador permission set coreprotect.lookup.block true
/lp group moderador permission set coreprotect.lookup.chat true
# NÃO dê coreprotect.rollback / coreprotect.restore / coreprotect.purge
```

## 4. Como investigar (o caso de 10/12 respondido agora)

No jogo, como op:

```text
/co i                              # liga o inspetor: clique no bloco e veja o histórico
/co l r:20 t:2h a:block            # blocos colocados/quebrados nos últimos 2h num raio de 20
/co l u:Jherson13 a:block r:30 t:3h
/co l i:tnt t:1d                   # tudo que envolveu TNT no último dia (bloco e item)
/co l a:container u:nalaura_vet t:3h   # o que a noiva tirou/colocou em baús
/co l a:container r:10 t:2h #summary   # resumo por jogador perto de você
/co l u:Tio_Kau t:1h a:kill        # mortes causadas
/co l u:Tio_Kau t:1h a:command     # comandos (inclui /msg)
```

Para desfazer um grief:

```text
/co rb u:Fulano t:1h r:30 #preview   # mostra o que seria revertido, sem tocar no mundo
/co rb u:Fulano t:1h r:30            # aplica
/co rs u:Fulano t:1h r:30            # desfaz o rollback, se errou
/co undo                             # inverte o último rollback/restore
```

`#tnt` como usuário aparece em `u:`: explosão de TNT tem autor `#tnt`, e o
ignitor (quem usou isqueiro) aparece como `a:click`. Cruzando os dois, o "quem
armou" deixa de ser dedução.

## 5. Retenção e disco

- Limite do painel: **30 GB**, uso em 10/12 21:00: **10,8 GB**.
- CoreProtect CE **não tem** `auto-purge` (é Patreon). O purge é agendado.
- Estimativa com a config atual (fluxo de água/lava, folha, sculk, hopper→hopper
  desligados): **10–30 MB/dia**; 60 dias ≈ **0,6–1,8 GB**. Medir de verdade com
  `/co status` depois de uma semana e ajustar.
- Backup horário do painel cresce junto (o banco entra no tar). Se virar
  problema, `duckdb-file`/`sqlite-file` movem o banco para fora de
  `plugins/CoreProtect/` — **não fazer sem decidir antes**, porque aí o
  histórico deixa de acompanhar o backup do mundo.

Agendamento (segunda, 05:00 BRT):

```text
co purge t:60d
```

Já existe uma automação criada e **pausada** — `CoreProtect purge 60d (seg 05:00
BRT)`. Ativar (`automation resume`) só depois que o plugin estiver instalado e
respondendo. Ela manda o comando pelo `POST /command` do painel, sem modelo e
sem imprimir token.

Rodar do console (o painel aceita `POST /command`). Só apaga dado com mais de
24h quando vem do console, então 05:00 com o servidor vazio é seguro. O comando
roda em background e não trava o tick.

## 6. Limites (o que o CoreProtect não vê)

- **Edição por pacote** (Axiom, `/setblock` de plugins que não disparam evento)
  pode não ser logada. WorldEdit é suportado (`softdepend`), inclusive bulk.
- **Antes da instalação** não existe histórico: o banco começa vazio.
- **Rollback não é backup**: `#preview` antes, e o backup horário continua sendo
  a rede de segurança de verdade.
- Chat e comandos ficam gravados (é o que permitiu reconstruir o plano da TNT).
  Avise os jogadores; se um dia isso incomodar, `player-messages: false` /
  `player-commands: false` no `config.yml` + `/co reload`.

## 7. Arquivos

| caminho | conteúdo | perder significa |
|---|---|---|
| `/plugins/CoreProtect-CE-25.0.jar` | o plugin | sem log novo até reinstalar |
| `/plugins/CoreProtect/config.yml` | config (cópia versionada em `tools/ndshot/coreprotect/config.yml`) | volta ao default no próximo boot |
| `/plugins/CoreProtect/database.db` | **o histórico** | investigações antigas e rollbacks perdidos |

`config.yml` e `database.db` entram no backup horário do painel como qualquer
outro dado de jogador.
