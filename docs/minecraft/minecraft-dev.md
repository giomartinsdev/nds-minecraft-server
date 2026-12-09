> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# O mapa do cluster, em três ambientes

Este documento descreve onde cada coisa mora depois da separação de ambientes.
Ele substitui a versão anterior, que dizia "dev é a API e o banco, e o jogo fica
em produção" — o jogo mudou de lugar.

## Os namespaces

```
persistence/          o estado de produção: Postgres, MinIO, Redis, RabbitMQ, MySQL
applications/         quem consome aquele estado: as APIs e SPAs de produção
persistence-dev/      o estado de dev: postgres-dev (2Gi, sem backup)
applications-dev/     o jogo e a API de dev
```

`persistence_dev` com underscore **não existe e não pode existir**: namespace no
Kubernetes é RFC 1123 label (minúsculas, dígitos e `-`). O traço é o que a API
aceita.

## Onde cada coisa está

| Peça | Namespace | Host / endereço | Branch que aplica |
|---|---|---|---|
| Servidor de jogo (Paper 26.3) | `applications-dev` | `mc.giomartins.dev:25566` | `main` |
| API de produção | `applications` | `minecraft-api.giomartins.dev` | `main` |
| API de dev | `applications-dev` | `minecraft-api-dev.giomartins.dev` | `dev` |
| Banco de produção | `persistence` | `postgres:5432/minecraft` | `main` |
| Banco de dev | `persistence-dev` | `postgres-dev:5432/minecraft_dev` | `main` |

## A regra que separa dev de produção: o branch, não o namespace

O nome do namespace engana. O que decide se um push derruba jogador é **qual
ApplicationSet aplica o diretório**:

```
deploy/apps/applications-dev/minecraft-nds-dev   ← main   (servidor de jogo)
deploy/apps/applications-dev/minecraft-api-dev   ← dev    (código em teste)
deploy/apps/persistence-dev/postgres-dev         ← main   (infraestrutura)
```

`minecraft-nds-dev` mora num namespace chamado "dev" porque o ambiente de dev
precisava do par completo num lugar só. Ele é o único servidor de jogo desde
2026-11-30, quando o antigo `minecraft-live` (deploy `minecraft`, `replicas: 0`
desde 12/nov) foi removido junto com o PVC `minecraft-data`. Um backup do PVC
(818M) foi tirado antes: `~/minecraft-live-final-20261130.tar.gz` no host.

O `minecraft-api-dev` segue o branch `dev`. É o único diretório que muda sem
revisão, e o único cujo pod pode reiniciar a qualquer momento.

Se o jogo seguisse `dev`, cada push de trabalho reiniciaria o servidor dos
jogadores — exatamente o problema que este ambiente existe para resolver.

## Por que o banco de dev é um servidor separado

A primeira versão punha `minecraft_dev` **dentro** do `persistence/postgres`.
Funcionava, mas dev e prod dividiam processo, `shared_buffers` e `pg_hba`: um
teste de carga ou um `DROP DATABASE` no banco errado alcançava os jogadores.

`persistence-dev/postgres-dev` é processo, PVC e senha próprios. O que continua
igual é a imagem (mesmo digest) — se o dev rodasse outro Postgres, um bug de
versão apareceria em produção e não aqui.

Duas decisões dentro dele:

- **Role da API não é o `POSTGRES_USER`.** O `initdb` cria o `POSTGRES_USER` como
  SUPERUSUÁRIO por definição. A API conecta com `minecraft_api`: só `LOGIN`,
  `NOSUPERUSER`, `NOCREATEDB`, `NOCREATEROLE`. Criar tabela vem de `GRANT`, não
  de ser poderosa.
- **`ALTER SCHEMA public OWNER`** é necessário no Postgres 15+. Desde a 15 o
  schema `public` não é mais gravável por `PUBLIC`, e ser dono do database não
  dá o schema. Sem essa linha a API sobe, tenta migrar e falha com
  `permission denied for schema public` — que parece rede.

## O mundo mudou de PVC

O servidor de teste roda o mundo restaurado do backup de produção. `level.dat` é
o mesmo; o PVC é `minecraft-test-data` (nome mantido do diretório antigo — é o
PVC que tem os 8Gi de dado, renomear PVC é apagar e recriar).

### A armadilha que a cópia exigiu evitar

O entrypoint do itzg, ao encontrar `/data/world` sem `level.dat`, **gera um mundo
novo** — que responde `mc-health`, sobe `1/1 Running` e passa em todos os
healthchecks. O mundo real seria substituído por um vazio, em silêncio. Por isso:

1. `replicas: 0` nos dois lados durante a cópia
2. cópia com o pod parado, conferida por tamanho e contagem de `playerdata`
3. só então `replicas: 1`

`deploy/bootstrap/minecraft-move-dev.sh` faz os passos 1–2 e recusa rodar se houver
pod `Running` ou se o destino não estiver vazio.

## A API de dev serve o servidor de teste

O `configmap-nascerdosol.yaml` do `minecraft-nds-dev` aponta para a API de
**dev** (`minecraft-api-dev.applications-dev.svc.cluster.local`), porque o
NSDHearts deste pod já grava no Postgres de dev. Apontar para a API de produção
faria o teste escrever no banco dos jogadores.

## Chaves

| | Produção | Dev |
|---|---|---|
| API | `API_KEY` em `applications/minecraft-api` | `API_KEY` em `applications-dev/minecraft-api-dev` |

A chave de dev não abre a produção, e a de produção não abre o dev — testado com
`curl` nas quatro combinações. Rotacionar a de dev:

```bash
sudo /usr/local/sbin/minecraft-dev-secret.sh
```

Isso regera a `API_KEY` e a senha do role `minecraft_api`, preservando o banco.
O Paper de teste precisa ser atualizado junto, senão leva `401`.

## Fluxo de trabalho

```bash
git checkout dev
# ... mexe no código ...
git push origin dev
```

O workflow `minecraft-api dev` testa, builda `minecraft-api-dev` e commita o
digest no próprio branch. O ArgoCD aplica em `applications-dev`. Nada toca o
servidor de jogo, que segue `main`.

Gostou? PR de `dev` para `main`. O merge é o que builda a imagem de produção — e
o merge que tocar em `minecraft-nds-dev` reinicia o servidor.

Quando o release envolve dado que existe em produção (a eleição de prefeito, por
exemplo), a ordem dos passos importa mais que o merge:
[`minecraft-polls-release.md`](minecraft-polls-release.md).

## Métricas e logs: quem está chamando a API

A API não registrava nada até 2026-11-12. Um menu que não abria deixava como
único rastro a ausência de resposta — sem status, sem rota, sem duração, sem
jogador. "Estão chamando a API?" era irrespondível, e o pod seguia `1/1 Running`
o tempo todo.

Hoje cada requisição vira **um contador** e **uma linha de log**:

| | Nome | O que responde |
|---|---|---|
| Contador | `minecraft_api_http_requests_total{method,route,status}` | *se* chamaram, e *com que resultado* |
| Histograma | `minecraft_api_http_request_duration_seconds{method,route}` | *quão lento* |
| Log | `msg=request method=… route=… status=… duration_ms=… bytes=…` | o que sobrevive ao restart do pod |

O contador volta a zero quando o pod reinicia; a linha de log não. Por isso os
dois: o painel mostra o agora, o Loki mostra ontem.

### A porta 9090, e por que não a 8099

O Ingress publica `path: /` para `minecraft-api.giomartins.dev`. Um `/metrics`
na 8099 estaria **na internet**, publicando contagem de requisição, nome de rota
e latência para qualquer scanner que achasse o host.

A 9090 é uma segunda porta do Service, ClusterIP puro: o Ingress nunca aponta
para ela e só o Prometheus a alcança, pelo nome do Service dentro do cluster.
`METRICS_ADDR=""` desliga o listener.

### O rótulo da rota é o padrão do chi, não o caminho

`/v1/screens/main` e `/v1/screens/elections` são a mesma rota. Rotular pelo
caminho cru criaria uma série por id de tela e por id de venda — cardinalidade
que cresce com o jogo, no único banco onde cardinalidade não se compra de volta.
`chi.RouteContext().RoutePattern()` dá `/v1/screens/{id}`.

O middleware é registrado com `router.Use`, **dentro** do router. Envolvido por
fora, o contexto da requisição é o original, `RoutePattern()` vem vazio e toda
série sai como `unmatched` — um painel que parece funcionar e não mostra nada.

### `/healthz` não conta e não loga

O kubelet chama a cada 15s, para sempre. Contado, seria a rota mais movimentada
do painel e achataria a escala das que importam.

### O que o log NÃO guarda

A query string carrega o UUID do jogador e as estatísticas `st_*`; o header
carrega o `X-Api-Key`. Nenhum dos dois chega ao log — um é dado pessoal, o outro
é a chave vazada. Há um cenário de teste afirmando exatamente isso.

### Onde ver

Grafana → pasta **Minecraft**: `Minecraft — Produção` e `Minecraft — Dev`. Cada
um lê só o seu `env`, com as três primeiras linhas de painéis iguais (tráfego,
status, latência) e o resto específico do ambiente.

Os painéis só passam a ter dado depois que a imagem com a instrumentação é
publicada: o Service já expõe a 9090, então até o digest novo chegar o alvo fica
`down` em `up{job="minecraft-api-dev"}` — visível, não silencioso.

**O `prometheus-config` e o `grafana-provisioning` têm nome fixo.** Editar o
ConfigMap não recria o pod, então mudança de scrape job ou de provider exige
`kubectl -n observability rollout restart deploy/prometheus` (ou `deploy/grafana`).
Sem isso o ArgoCD fica verde e o cluster continua com a config velha.

## Armadilhas

**O gerador de diretórios do ArgoCD casa glob.** Uma entrada `path:` sem
curinga não produz Application nenhuma, e o controller registra
`generated 0 applications` **sem erro**. Foi assim que a API de dev ficou sem pod
por 20 minutos durante esta migração. Use `deploy/apps/<ns>/*` com `exclude`.

**Nome do diretório é nome de Application.** Dois diretórios com o mesmo
basename colidiriam no ArgoCD (o `valida-layout.sh` proíbe). Por isso o servidor
de teste se chama `minecraft-nds-dev` e não `minecraft`.

**O `exclude` do appset de produção é por caminho**, não por namespace: só
`applications-dev/minecraft-api-dev` é excluído. `minecraft-nds-dev` e
`persistence-dev` continuam sendo aplicados por `main`.

**Digest é por repositório.** `minecraft-api-dev@sha256:<digest do
minecraft-api>` não existe no registry. O que se copia entre ambientes é o
código, não o digest.

**`bump-digest.sh` casa o nome exato.** Um nome que apenas comece com
`minecraft-api` seria reescrito pelo build de produção.

**Se o PVC do jogo for recriado**, `replicas` tem que voltar a `0` antes do
primeiro boot. Senão o itzg gera um mundo vazio e passa em todos os testes.
