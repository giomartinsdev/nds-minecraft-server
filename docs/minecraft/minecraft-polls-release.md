> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Plano: enquetes + profissões em produção

Escrito em 2026-11-17, depois de medir o cluster. **Não execute na ordem errada**: os
dois primeiros passos são de leitura e não mudam nada.

## A ordem, em uma tela

| # | o que | muda o quê | precisa de release? |
|---|---|---|---|
| 0 | conferir `api-url` do pod | nada (leitura) | não |
| 1 | `pg_dump` dos dois bancos | nada (arquivos locais) | não |
| 2 | levar `elections`/`candidates`/`votes` de prod para `minecraft_dev` | banco vivo, tabelas ociosas | não |
| 3 | rodar `transpose-elections.sql` | **a enquete aparece no menu dos jogadores** | não |
| 4 | apagar as 2 enquetes de teste | menu dos jogadores | não |
| 5 | merge `dev` → `main` | reinicia jogo + API de prod | **sim** |
| 6 | conferir no jogo | nada | não |
| 7 | dropar as tabelas velhas (outro dia) | banco vivo | não |

Os passos 2–4 funcionam **sem** o 5, porque a API de dev já roda o código novo e é
ela que serve o menu. O 5 é independente: leva o mesmo código para a imagem de
produção. Se der errado no 5, o banco está resolvido e o menu continua funcionando.

## O que a medição achou (e muda o plano)

### 1. O servidor dos jogadores NÃO usa o banco de produção

O pod `applications-dev/minecraft` é o servidor de verdade (jogadores entram nele:
`TaldoJovis`, `UkesleyJ` no log). O `config.yml` dele diz:

```
api-url: "http://minecraft-api-dev.applications-dev.svc.cluster.local:8099"
```

E a chave do Secret `minecraft/MC_API_KEY` é **idêntica** à do Secret
`minecraft-api-dev/API_KEY`. Ou seja: **o menu que os jogadores veem vem do banco
`minecraft_dev`**.

Isto foi decidido em `aa2dc00c` ("aponta servidor de jogo para minecraft-api-dev"),
em 12/11. A doc `docs/minecraft-dev.md` ainda descreve o contrário — está
desatualizada.

### 1b. A troca só passou a valer hoje, 21:29

O `config.yml` dentro do PVC é reescrito a cada boot (`sed` do ConfigMap). O commit
de 12/11 mudou o ConfigMap, mas **o pod não reiniciou até hoje**: o arquivo tem
`mtime 2026-11-16 21:29 -0300`, e o pod começou em `2026-11-17T00:28:58Z`. Até
21:29 de hoje o jogo ainda falava com a API de **produção**.

É isso que explica os 29 votos estarem em `minecraft`: **todos** foram gravados
antes da troca — o último às 21:07. Não é uma eleição "antiga", é a eleição que
acabou de acontecer.

Um detalhe não fechado: a API de produção ainda registrou uma sequência de
cliques às `00:54:42Z` (21:54 local), 26 minutos **depois** do restart do pod —
resposta de 7465 bytes, tela inteira. Depois disso, zero. Ou foi o pod antigo
terminando, ou existe um segundo cliente que não achei. O passo 0 reconfere isso
no momento da execução; se a API de produção voltar a receber cliques, pare.

Os UUIDs são `offline-mode` (`online-mode=false` no `server.properties`), então o
mesmo jogador tem o mesmo UUID em qualquer servidor — a transposição casa com
quem votou.

### 2. Onde está o estado real de cada banco

| dado | `minecraft` (produção) | `minecraft_dev` (o que os jogadores usam) |
|---|---|---|
| votos da eleição de prefeito | **29** (12/11 a 16/11, últimos às 21:07) | 0 (tabelas nem existem) |
| carteiras | 2 | 6 |
| baú virtual (slots vivos) | 0 | 522 |
| itens de tela | 615 | 2052 |
| enquetes | 0 (sem tabela) | 2, ambas de teste |
| `player_stats` | tabela não existe | 3 linhas |

Conclusão: **o estado vivo está em `minecraft_dev`**. Os 29 votos da eleição estão
no banco de produção, que nenhum pod lê hoje — são os votos reais de uma eleição
que os jogadores votaram quando o servidor ainda apontava para a API de produção.

Ninguém perdeu voto: eles estão parados no banco errado.

### 3. Uma enquete de teste está na frente dos jogadores

`minecraft_dev` tem:

```
eleicoes-para-prefeito | Eleições para prefeito | opções: TaldoJovis, a, enizim, tiokau | 1 voto
qual-meu-nome          | qual meu nome          | 1 voto
```

São testes. A primeira **parece** a eleição real e não é.

## Decisão que o plano assume

**Continuar com os jogadores no banco `minecraft_dev`** e trazer os 29 votos de
produção para lá. Motivo: o oposto (apontar o jogo para o banco de produção)
exigiria migrar 522 slots de baú, 6 carteiras, todos os itens de tela e as
estatísticas — uma migração de estado vivo, com o servidor rodando. Trazer 33
linhas (1 eleição + 3 candidatos + 29 votos) é ordens de grandeza menor.

A dívida fica registrada no fim: um dia o servidor dos jogadores tem de apontar
para a API de produção.

---

## Passo 0 — Confirmar o split-brain (2 min, não muda nada)

```bash
ssh ubuntu@168.138.135.6 '
  P=$(sudo k3s kubectl -n applications-dev get pods \
        -l app.kubernetes.io/name=minecraft -o jsonpath="{.items[0].metadata.name}")
  echo "== para qual API o jogo fala"
  sudo k3s kubectl -n applications-dev exec $P -c minecraft -- \
    grep "api-url" /data/plugins/NascerDoSol/config.yml
  echo "== a API de producao ainda recebe clique? (deve ser 0)"
  sudo k3s kubectl -n applications logs \
    $(sudo k3s kubectl -n applications get pods -l app.kubernetes.io/name=minecraft-api \
      -o jsonpath="{.items[0].metadata.name}") --since=10m 2>&1 | grep -c "v1/click" || true
'
```

O `|| true` no fim existe porque `grep -c` sai com 1 quando a contagem é `0` — sem
ele o comando parece ter falhado justamente no caso bom.

Se `api-url` contiver `minecraft-api-dev` e o contador de produção for `0`, o plano
abaixo é o certo.

**Pare e me avise** se:

- `api-url` contiver `minecraft-api` (produção) — o plano inverte: aí os jogadores
  já estão no banco de produção e o que falta é o inverso;
- o contador de produção for diferente de `0` — significa que existe outro cliente
  falando com a API de produção, e o passo 2 estaria copiando votos de um banco que
  **continua** recebendo votos novos. Nesse caso a transposição precisa ser refeita
  na hora do corte, não antes.

## Passo 1 — Backup dos dois bancos

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    pg_dump -U minecraft_api -d minecraft_dev' > dev-antes.sql
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence exec postgres-f5cc97c-pzzzs -- \
    pg_dump -U minecraft -d minecraft' > prod-antes.sql
```

Sem os dois arquivos, não siga. Os dois somam ~500 KB (medido: 473 KB o de dev).

> Confira que o `prod-antes.sql` tem conteúdo: o `pg_dump` de produção escreve os
> avisos em **stderr**, e com um `ssh` que engole o stderr um dump vazio parece um
> dump bom. `grep -c "COPY public" prod-antes.sql` deve ser > 0.

## Passo 2 — Levar a eleição de produção para o banco vivo

Copiar SÓ as três tabelas antigas (não o banco inteiro, que sobrescreveria os 522
slots de baú).

Sem `--data-only`: as tabelas ainda não existem em `minecraft_dev` (conferido: 0
relações com esses nomes), então o dump precisa trazer o `CREATE TABLE` junto.

Sem `--no-owner` o dump sai com `ALTER TABLE ... OWNER TO minecraft`, e o
`minecraft_api` (quem conecta em `minecraft_dev`) **não é membro** do papel
`minecraft` — o `psql` morre em `must be able to SET ROLE "minecraft"`. Com
`--no-owner`, as tabelas nascem com o dono da conexão (`minecraft_api`), igual às
tabelas vivas (`polls`, `wallets`, `screens`). Ensaiei os dois caminhos.

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence exec postgres-f5cc97c-pzzzs -- \
    pg_dump -U minecraft -d minecraft --no-owner --clean --if-exists \
      --table=elections --table=candidates --table=votes' > eleicao.sql
```

`--clean --if-exists` faz o passo ser re-executável: o dump começa com
`DROP TABLE IF EXISTS votes/elections/candidates`. Ensaiei duas execuções seguidas
e as duas passam. As três tabelas são justamente as que estão sendo restauradas, e
nada além de `poll_votes` (que já é cópia) depende delas — então dropar e recriar
não perde nada.

O `pg_dump` sai com `\restrict`/`\unrestrict` e `SET transaction_timeout = 0` — os
dois bancos são **PostgreSQL 17.11** (medido nos dois pods), então nada disso
precisa ser filtrado. A nota antiga de "dev é PG 16" estava errada. Ensaiei o dump
cru, sem filtro, e ele aplica limpo.

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec -i postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -v ON_ERROR_STOP=1' < eleicao.sql
```

As tabelas `elections`/`candidates`/`votes` nascem junto com o dump (ele traz o
`CREATE TABLE`). Conferir:

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -c "select count(*) from votes"'
```

Esperado: **29**.

## Passo 3 — Rodar a transposição

```bash
scp modules/api/ops/transpose-elections.sql ubuntu@168.138.135.6:/tmp/
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec -i postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -v ON_ERROR_STOP=1' < /tmp/transpose-elections.sql
```

Saída esperada:

```
NOTICE:  transpose: eleicao-do-prefeito -> poll Eleição do prefeito! (options=3, votes=29)
 eleicao-do-prefeito |        29 |        29 |       3
```

`old_votes = new_votes = 29`. Ensaiado ponta a ponta contra o banco `minecraft_dev`
real, num `BEGIN…ROLLBACK`: dump cru → script → apagar enquetes de teste → aplicar
`schema.sql` + `seed.sql` (o que o boot da API faz) → os 29 votos continuam lá.
Distribuição 18/9/2, timestamps preservados, segunda execução sem duplicar.

> O script precisa de `search_path` com `public`. O `psql` de um dump define
> `search_path = ''`, e o `transpose-elections.sql` não qualifica os nomes das
> tabelas. Rodado como arquivo solto (`psql -f`) o `search_path` é o padrão, então
> funciona; concatenado com um dump, falha com `relation "elections" does not
> exist`. Se for rodar junto com outra coisa, prefixe `SET search_path = public;`.

## Passo 4 — Apagar as enquetes de teste

Os jogadores não podem ver `qual-meu-nome` nem a `eleicoes-para-prefeito` (sem
acento, com opções `a`, `enizim`).

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev \
      -c "DELETE FROM polls WHERE slug = '"'"'eleicoes-para-prefeito'"'"'" \
      -c "DELETE FROM polls WHERE slug = '"'"'qual-meu-nome'"'"'" '
```

Uma `-c` por enquete: dentro de aspas simples do `ssh`, uma aspa simples é
`'"'"'`, e duas delas na mesma string viram uma confusão que já errou uma vez.
Separadas, cada linha é verificável sozinha.

Conferir o que os jogadores vão ver:

```bash
ssh ubuntu@168.138.135.6 '
  sudo k3s kubectl -n persistence-dev exec postgres-dev-79df49f6f7-998t5 -- \
    psql -U minecraft_api -d minecraft_dev -c \
    "select p.slug, p.title, p.hide_results, p.ends_at, count(v.*) as votos
       from polls p left join poll_votes v on v.poll_slug = p.slug
      group by 1,2,3,4 order by 1"'
```

Esperado: **uma** linha, `eleicao-do-prefeito`, `hide_results = t`, `votos = 29`.

## Passo 5 — Release do código (`dev` → `main`)

Medi o que **já** está em `main` e o que falta:

| peça | digest em `main` | digest em `dev` | precisa merge? |
|---|---|---|---|
| `NascerDoSol` (jar do menu) | `22b2358` | `22b2358` | **sim**, só pelo fonte — o jar já está certo |
| `NDSProfessions` | `2df2241` | `2df2241` | **sim** — fonte não existe em `main` **e** o digest é do código anterior ao `a6f341bd` |
| `minecraft-api` | (main) | (dev) | **sim** — 83 arquivos, `polls`/`professions` |

O jar do menu já roda `nds`+`ndsa` no pod hoje (conferido lendo o `plugin.yml` de
dentro do PVC). O de profissões **não**: o `plugin.yml` do jar que está no PVC ainda
diz `aliases: [profissao, profissoes, jobs]`, ou seja, o digest `2df2241` é do código
anterior ao `a6f341bd`. O que ainda não está em `main` é o **código-fonte** dos dois
plugins e da API — o digest é igual ao de `dev` só por causa dos carries `ops(dev):`,
e nenhum workflow consegue reconstruir dali.

```bash
git checkout main && git pull --rebase origin main
git merge --no-edit origin/dev
git push origin main
```

O merge é limpo: ensaiei num worktree, sem conflito, 114 arquivos.

Como o `main` passa a ter `modules/professions/**` e `modules/plugin/**`
pela primeira vez, os dois workflows de release disparam (~10 min). Resultado
esperado:

- `Plugin de Profissões` → digest **novo** (`jobs`/`profissao`/`profissoes` fora do
  tab-complete). O pod reinicia, porque o initContainer `professions` muda de imagem.
- `Plugin do Minecraft` → digest provavelmente **igual** ao atual (o fonte não mudou
  desde o carry); o `bump-digest.sh` sai com 0 e não commita nada.
- `Go deploy` → `minecraft-api` de produção rebuilt e reiniciado (ver abaixo).

O `deployment.yaml` do `minecraft-nds-dev` é **idêntico** entre `main` e `dev`
(conferido com `git diff`) — o único diff em `k8s/` é um comentário no ConfigMap, e
não há annotation de `checksum` no pod. Então o restart do jogo vem do digest de
profissões, não do ConfigMap.

**O merge reinicia o servidor de jogo.** Avise no chat antes. Não faça isso com
gente online no meio de uma votação.

O merge também rebuilda e reinicia a **API de produção** (`go-ci-cd.yml` dispara
com `apps/**` no `main`). Ela sobe com o schema novo e, no boot, cria as tabelas
`polls`/`poll_options`/`poll_votes` em `minecraft`, roda o seed (615 → 2052 itens
de tela) e deixa `polls` **vazia**. Ensaiado num `BEGIN…ROLLBACK` contra o banco de
produção de verdade: os 29 votos de `votes` sobrevivem, o schema só usa
`CREATE TABLE IF NOT EXISTS` e `ADD COLUMN IF NOT EXISTS`, e não há mais `DROP`. A
eleição de produção **não** é transposta automaticamente — ela migra pelo script
do passo 3, e só para `minecraft_dev`.

Depois do CI, o ArgoCD aplica e o pod recria. Conferir:

```bash
ssh ubuntu@168.138.135.6 '
  P=$(sudo k3s kubectl -n applications-dev get pods \
        -l app.kubernetes.io/name=minecraft -o jsonpath="{.items[0].metadata.name}")
  sudo k3s kubectl -n applications-dev exec $P -c minecraft -- python3 -c "
import zipfile
for jar in (\"/data/plugins/NascerDoSol.jar\", \"/data/plugins/NDSProfessions.jar\"):
    print(\"==\", jar)
    print(zipfile.ZipFile(jar).read(\"plugin.yml\").decode())
" | grep -E "^==|^commands:|^  [a-z]+:|aliases"
'
```

Esperado: `commands:` com `nds` + `ndsa` (nenhum `nascerdosol`) no primeiro jar, e
`prof:` **sem** `aliases` no segundo.

> A API de dev já roda o código novo (`polls`, `professions`). Se o passo 5 falhar,
> os passos 2–4 continuam válidos — eles só mexem no banco.

## O que foi executado em 2026-11-17 (01:38–01:50 UTC)

| passo | estado |
|---|---|
| 1 — backups | `dist/backups-20261117/dev-antes.sql` (473 KB) e `prod-antes.sql` (82 KB, 29 votos conferidos) |
| 5 — merge + release | **feito**: fast-forward `8e795253..2b5ea055`; 4 workflows verdes |
| — API de produção | digest `6ac192aa`, pod `minecraft-api-6f7cc94f68-hsntw`, tabelas `polls` criadas no boot |
| — plugins | `NascerDoSol` `c088473e` (já era o mesmo código), `NDSProfessions` `a9be87f6` (**sem** `/jobs`) |
| — jogo | reiniciou às `01:44:28Z`, `Done (33.9s)`, os dois plugins carregados |
| 2 e 3 — transposição **em produção** | **feito**: 29 → 29 votos, 3 opções (N3f4u 18, Ezinim 9, Tio_Kau 2), timestamps 12/11→16/11, prazo 19/11, `hide_results = t` |
| 4 — apagar enquetes de teste | **não feito em dev**: as 2 continuam lá (foram restauradas depois de eu apagá-las por engano) |

Conferido pela API de produção, como o jogador TaldoJovis:

```
title: &e&lEnquete &8› &e&lEnquetes
'Ezinim'  | &8Contagem em segredo
'Tio_Kau' | &8Contagem em segredo
'N3f4u'   | &8Contagem em segredo / &a✔ Seu voto   (glow: true)
```

## O que ficou em aberto — leia antes de anunciar a eleição

**A enquete está no banco de produção e o jogo lê o banco de dev.** Medi os dois
lados depois de tudo:

```
prod:  1 enquete (eleicao-do-prefeito, 29 votos)   <- API de producao serve
dev:   2 enquetes (as duas de teste, 2 votos)      <- JOGO le
```

Ou seja: quem entrar em `mc.giomartins.dev` **não vê a eleição** — vê as duas
enquetes de teste. A transposição está certa e completa, mas o servidor dos
jogadores ainda aponta para `minecraft-api-dev` (passo 0).

Duas saídas, e a escolha é sua:

1. **Apontar o jogo para a API de produção** — troca o `api-url` do ConfigMap
   `nascerdosol-config` em `dev` + merge em `main` + rotacionar `MC_API_KEY` para a
   chave de produção. É o caminho "certo", mas o banco de produção não tem as
   carteiras/baú/estatísticas dos jogadores (2 carteiras contra 6; 0 slots de baú
   contra 32). Perde o estado de jogo.
2. **Transpor também em dev** — a mesma enquete com os mesmos 29 votos aparece no
   menu que os jogadores já usam, sem mexer em `api-url`. As duas cópias divergem a
   partir de um voto novo: quem votar em dev fica só em dev.

A opção 2 é a única que mostra a eleição **hoje** sem migrar estado de jogo. Faço
quando você disser.


Entrar em `mc.giomartins.dev` e:

1. `/nds` abre o menu; `/nds @p` responde `Uso: /nds`.
2. `/ndsa` abre a central do admin (só para OP).
3. Profissões pelo menu (Escolher / Trocar / Sub); **`/prof` não existe mais** —
   nem `/jobs`, nem `ndsprofessions:prof`. O staff usa `/ndsa profissao`.
4. Enquetes → **Eleição do prefeito!** → prazo 19/11, e cada jogador que votou em
   novembro vê "✔ Seu voto" na opção que escolheu. O placar fica **escondido até
   19/11** (`hide_results = true`): aparece "Contagem em segredo", sem números —
   é o suspense que a eleição já tinha, não um bug. Depois do prazo o total de cada
   opção vira público sozinho.

> Dá para verificar o voto de um jogador sem entrar no jogo: o painel mostra "✔ Seu
> voto" comparando `poll_votes.voter_uuid`. `TaldoJovis` é
> `2b38b6a0-6c5b-3345-8047-89d204865ba4` — o mesmo UUID nas duas tabelas
> (`votes` e `poll_votes`), porque o servidor é `online-mode=false`.

## Passo 7 — Só depois: dropar as tabelas velhas

Quando o passo 6 estiver confirmado, e de preferência em outro dia:

```sql
-- no minecraft_dev
DROP TABLE IF EXISTS votes CASCADE;
DROP TABLE IF EXISTS candidates CASCADE;
DROP TABLE IF EXISTS elections CASCADE;
```

O `schema.sql` não faz mais isso no boot (mudou nesta rodada). E no banco de
produção as tabelas ficam como estão — são o arquivo morto da eleição.

> Atenção: com o banco de produção já tendo feito boot do código novo (passo 5), a
> API de produção passa a servir o menu novo para quem chamar `minecraft-api`. Hoje
> ninguém chama. Se você quiser que a produção também mostre a eleição — para o caso
> de um dia o jogo voltar a apontar para lá — rode o mesmo `transpose-elections.sql`
> no `minecraft`, onde as tabelas antigas já estão. Não é necessário agora, e as duas
> cópias divergiriam: votos novos iriam só para um dos bancos.

---

## Desfazer

O script não apaga nada. Se algo sair errado:

```sql
-- no minecraft_dev
DELETE FROM polls WHERE slug = 'eleicao-do-prefeito';
```

Cascade leva opções e votos. As tabelas antigas continuam com os 29 votos
originais, e é só corrigir e rodar o script de novo (idempotente).

## Dívida registrada (não resolver agora)

1. **O servidor dos jogadores aponta para a API de dev.** Um deploy de dev pode
   reiniciar o pod dele, e um `DROP TABLE` de teste pode apagar o menu dos
   jogadores. Corrigir exige mover o estado vivo (522 slots de baú, 6 carteiras,
   itens de tela) para o banco de produção e então trocar `api-url` + rotacionar
   `MC_API_KEY` (o `minecraft-secret.sh` regenera as duas chaves juntas).
2. **`docs/minecraft-dev.md`** descreve o contrário do que o cluster faz hoje.
3. **`prof` perdeu os aliases** (`profissao`, `profissoes`, `jobs`): só `prof`.
   Se algum jogador usava `/jobs`, vai precisar do nome novo.

## O que acontece quando a enquete fecha (implementado em 17/11)

1. O prazo passa. Não há cron: "encerrada" é o relógio.
2. O plugin (não a API) pergunta `GET /v1/announcements` a cada minuto e
   **transmite no chat** uma linha por enquete encerrada ainda não anunciada:
   `Enquete encerrada: <título> — Vencedor: <opção> (N votos)`, ou `Empate: A e B`,
   ou `encerrada sem votos`.
3. Depois do broadcast o plugin chama `POST /v1/announcements/{slug}`, que grava
   `polls.announced_at`. A marca mora no Postgres porque o plugin reinicia em todo
   deploy; memória replayaria o resultado de toda enquete que já fechou.
4. A caixa de entrada de quem **votou** (e do dono) ganha a linha "Enquete
   encerrada", com o nome de quem ganhou. Antes só o dono era avisado.

Duas propriedades que valem guardar:

- **Estender uma enquete zera `announced_at`**: o novo fim é anunciado de novo.
  Sem isso, reabrir uma enquete já anunciada silenciava o segundo resultado.
- **A caixa não fica mais escura para sempre**: sem `inbox_reads` a janela é de 30
  dias. Antes, quem nunca clicou "marcar como lidas" (que só existe DENTRO da
  caixa) nunca via o sino acender — o bug que deixava `inbox_reads` vazio em
  produção com 31 votos e 3 vendas acontecendo.

## Dentro da enquete: quem votou e apagar (implementado em 18/11)

Duas coisas que faltavam na tela da enquete, ambas só de API — o plugin não
muda e não precisa de release:

- **Quem votou, no tooltip da opção.** Com os resultados visíveis (contagem
  ligada, ou enquete já encerrada), o lore da opção lista os nomes em ordem
  alfabética, até 10; acima disso fecha com `e mais N`. Opção sem voto diz
  "Ninguém votou ainda." Com suspense ligado e a enquete aberta, o bloco inteiro
  some — mostrar os nomes entregaria a contagem um nome de cada vez.
- **Apagar enquete** no slot 49 da fileira do dono, entre os dois controles de
  prazo. Não apaga no clique: abre o prompt `poll_delete` e exige a palavra
  `confirmar` no chat. As opções e os votos vão junto por `ON DELETE CASCADE`, e
  um anúncio ainda pendente deixa de existir (o teste cobre os dois).

Quem apaga: o dono, ou um admin. A permissão é re-lida na resposta do prompt, não
herdada da pergunta — entre as duas linhas de chat, o dono pode ter mudado.

Um detalhe que o teste de exclusão expôs e foi corrigido: abrir a tela de uma
enquete já apagada respondia **404**. O renderizador já devolvia uma enquete
vazia de propósito ("tela vazia é melhor que caixa de erro"), mas os
placeholders (`{poll}`, `{deadline}`) consultavam o banco antes e derrubavam a
requisição. Agora um `ErrNotFound` ali deixa os placeholders sem resolver, e a
tela vazia chega ao cliente como o renderizador sempre quis.
