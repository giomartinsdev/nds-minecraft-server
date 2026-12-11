> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Subir o servidor de Minecraft a partir do backup

Runbook único: restaurar o mundo, ligar o servidor no cluster e deixar o plugin
de menus funcionando. O que é código está em
[`modules/api`](../modules/api/README.md) e
[`modules/plugin`](../modules/plugin/README.md); aqui é só a
operação.

## O que veio no backup, e o que isso obriga

O backup é o diretório de trabalho do servidor que rodava num provedor terceiro
(Pterodactyl), empacotado inteiro:

| no backup | tamanho | destino |
|---|---|---|
| `world/` | ~4,7 GB | restaurado |
| `plugins/` | ~127 MB, ~20 jars | restaurado |
| `server.properties`, `ops.json`, `whitelist.json`, `bukkit.yml`, `spigot.yml`, `purpur.yml` | pequeno | restaurado |
| `copyTo/`-style configs (`config/`, `.paper/`, `journeymap/`) | pequeno | restaurado |
| `server.jar`, `versions/`, `libraries/`, `cache/` | ~270 MB | **descartado** |
| `logs/`, `crash-reports/` | 1 MB | **descartado** |
| `neoforge-*.jar` | — | **descartado** |

Três descartes merecem o porquê, porque ninguém os adivinha:

- **`server.jar` + `versions/` + `libraries/`**: a imagem `itzg/minecraft-server`
  gerencia o Paper (`TYPE=PAPER`, `PAPER_BUILD`). Um jar velho restaurado
  disputaria espaço e poderia ser carregado no lugar do build que o manifesto
  fixa.
- **`logs/` e `crash-reports/`**: diário de bordo, não estado. Ficam no arquivo
  original.
- **`neoforge-*`**: resíduo de uma tentativa de rodar NeoForge que não vingou. O
  servidor que gerou o backup é Paper (`logs/latest.log`: `Paper 26.3-244-main`).

Dois fatos do backup que mudam configuração:

- **porta 26179** (o provedor atribuía). Os jogadores batem em
  `mc.giomartins.dev:25565`, e o `hostPort` do pod é 25565 — o env `SERVER_PORT`
  e o restore reescrevem `server-port`.
- **`online-mode=false` e whitelist desligada**. Restaurar assim mantém o
  servidor aberto a quem tem o endereço. É o estado herdado; fechar é decisão
  separada (ver "Whitelist" no README do plugin).

### Dois plugins do backup estão corrompidos

`logs/latest.log` do próprio servidor antigo mostra `zip END header not found`
para pelo menos dois jars (`InteractiveChat…` e `_1.13_-_26.3__SoloSleep.jar`).
O Paper loga ERROR e segue — o plugin simplesmente não existe em `/plugins`, e o
sintoma ("o item no chat parou") não aponta para o jar. O restore move esses
arquivos para `plugins/.quarantine/` e diz quais são; baixe de novo a versão
certa depois que o servidor estiver de pé.

## Ordem, e por que ela não é negociável

```
1. commit do manifesto com replicas: 0        (ArgoCD cria PVC/Service/ConfigMap)
2. minecraft-secret.sh                        (Secrets: API + servidor)
3. minecraft-restore.sh <backup>              (escreve no PVC em repouso)
4. commit com replicas: 1                     (ArgoCD sobe o jogo)
5. conferir: log, /ndsa teste, nc de fora
```

O passo 1 antes do 3 porque o PVC precisa existir. O 3 antes do 4 porque o
entrypoint do itzg **gera um mundo novo** quando encontra `/data/world` vazio —
subir antes do restore grava um mundo por cima do que você ia restaurar, e o
`replicas: 1` no manifesto é a única coisa que segura isso (o `selfHeal` do
ArgoCD desfaz um `kubectl scale`).

## 1. Manifests

```bash
git checkout -b minecraft-backup
# deployment.yaml já vem com replicas: 0
git add deploy/apps/applications/minecraft k8s/LAYOUT.yaml && git commit -m "minecraft: servidor Paper 26.3 + plugin de menus"
git push -u origin minecraft-backup
```

Depois do merge, confirmar que o ArgoCD viu (o `ls` do disco não prova nada —
armadilha 9 do `k8s/README.md`):

```bash
kubectl get app minecraft-api -n argocd
kubectl get app minecraft -n argocd
kubectl -n applications get pvc minecraft-data
```

## 2. Secrets

```bash
sudo install -m 700 deploy/bootstrap/minecraft-secret.sh /usr/local/sbin/
sudo minecraft-secret.sh
```

Cria o role/database `minecraft` no Postgres de `persistence`, e os dois
Secrets. A `API_KEY` e a `MC_API_KEY` são o **mesmo valor** porque os dois lados
compartilham um segredo; a `RCON_PASSWORD` é só do pod do jogo.

Rotacionar é rodar de novo: a chave antiga morre. O `config.yml` do plugin é
reescrito no boot do pod com o valor corrente, então o restart resolve os dois
lados.

## 3. Restore

```bash
cd k8s/bootstrap
./minecraft-restore.sh ~/Downloads/27afca6d-....tar.gz
```

O script:

1. recusa se `deploy/minecraft` não estiver em `replicas: 0`;
2. espera o PVC `minecraft-data` ficar `Bound`;
3. cria um pod efêmero com o PVC montado (imagem do itzg, `sleep infinity`);
4. recusa se `/data` não estiver vazio (sem `--force`) e confere que o tar tem
   `world/level.dat` **antes** de escrever qualquer coisa;
5. extrai pelo `kubectl exec -i`, sem cópia intermediária, para
   `/data/.restore-tmp` — uma queda de rede deixa `/data` vazio, não um mundo
   pela metade;
6. conserta: remove `world/session.lock`, força `server-port=25565`, move jars
   corrompidos para `plugins/.quarantine/` e entrega o volume ao uid `1000`
   (o `chown -R` do entrypoint sobre 4,7 GB atrasaria o primeiro boot em
   minutos);
7. move para `/data` com `mv` (rename no mesmo filesystem, sem recopiar) e apaga
   o pod.

Rodar de novo depois de uma falha: `--force` (a checagem de conteúdo já passou
antes de qualquer escrita). Trocar um mundo que **está rodando**: pare o jogo e
faça um backup do atual primeiro — o script diz isso e não faz por você.

O arquivo original não é tocado em nenhum passo.

## 4. Ligar

Ligar é uma linha — edite `replicas: 0` → `1` em
`deploy/apps/applications/minecraft/deployment.yaml` e commite. Acompanhar:

```bash
kubectl -n applications logs -f deploy/minecraft -c minecraft
```

Procurar: `Paper 26.3-248`, `Loading server properties`, `Starting Minecraft
server`, `Done (XX.XXXs)! For help, type help`. O primeiro boot também baixa o
Paper e as bibliotecas, então são alguns minutos.

O initContainer `plugin` aparece antes: `plugin pronto: NNNNN bytes (digest da
imagem)`. Ele copia o jar de dentro da imagem `nascerdosol` — se falhar, a
mensagem é `ImagePullBackOff` (falta `registry-credentials`) ou o `cp`, nunca um
download. O pod nem chega a subir.

## 5. Conferir, do mais barato ao mais caro

```bash
# a API está de pé e enxerga o banco?
kubectl -n applications get pods -l app.kubernetes.io/name=minecraft-api
kubectl -n applications exec deploy/minecraft-api -- \
  wget -qO- http://localhost:8099/healthz     # ou: kubectl port-forward

# o plugin carregou e consegue falar com ela?
kubectl -n applications exec deploy/minecraft -c minecraft -- rcon-cli "ndsa teste"

# o jogo responde de FORA (hostPort fura o firewall; testar do host não prova)
nc -vz mc.giomartins.dev 25565

# Bedrock (Geyser) e voz, se for usar
nc -vz mc.giomartins.dev 26600
```

O `/ndsa teste` é o teste que importa para este projeto: ele pede o menu
à API (sem jogador), monta o inventário e loga slot a slot. Se a API estiver de
pé e a chave bater, aparece `OK: main (27 slots, 27 itens, 0 vazios)`. Se não:

| sintoma | causa provável |
|---|---|
| `menu está indisponível` | API fora do ar, ou `api-url` errado no ConfigMap |
| `401` nos logs | `MC_API_KEY` ≠ `API_KEY` (rode o `minecraft-secret.sh` e reinicie os dois) |
| `slot` com `BARRIER` | material do banco que não existe nesta versão do jogo |
| menu vazio | seed não rodou: `kubectl logs deploy/minecraft-api` |

## Mudar o menu (o dia a dia)

Nada disso acima é preciso de novo para mudar o que aparece no jogo. Menu é
dado:

```bash
kubectl -n applications exec -it deploy/postgres -- psql -U minecraft -d minecraft
```

- texto/lore de um item: `UPDATE screen_items SET name = '&aNovo' WHERE key = '…'`
- candidato novo, tela nova: `INSERT` (ver `modules/api/README.md`)
- ordem dos candidatos: derivada da contagem de votos, não se edita

Vale no próximo clique de qualquer jogador, sem restart e sem jar novo.

## Container travado

Quando o save do baú falha ou é recusado (409), o plugin grava o snapshot em
`plugins/NascerDoSol/pending_storage/<uuid>[-shelf].json` e trava **aquele**
container até o replay passar.

O caminho do jogador é o comando, sem admin:

```text
/nds refresh_chest    # baú virtual
/nds refresh_shelf    # prateleira de venda
```

Ele **replaya primeiro** — é o que preserva as alterações — e só descarta quando
a API prova que o snapshot é de uma sessão antiga (409 com conteúdo diferente)
ou quando o arquivo não parseia. Falha de rede não descarta nada: o journal e o
lock continuam, e o jogador pode tentar de novo.

### Por que dá para confiar no comando

Duas janelas do mesmo container eram a causa dos conflitos (baú pelo menu e pela
mochila, por exemplo): as duas carregavam a mesma versão e a segunda gravação era
recusada. O plugin passou a **recusar a segunda abertura** enquanto o container
já está aberto (`O seu baú já está aberto. Feche-o antes de abrir de novo.`), com
o mesmo escopo do lock: baú e prateleira são containers diferentes, e um jogador
nunca bloqueia outro. Sem corrida, o snapshot só pode ser o estado mais novo (o
save falhou na rede) ou um save que já chegou (a resposta é que se perdeu) — os
dois casos que o replay resolve.

O caminho de staff continua existindo para o que sobrar (journal ilegível,
lock sem arquivo, snapshot de antes do guard):

```bash
kubectl -n applications-dev exec deploy/minecraft -c minecraft -- \
  rcon-cli "ndsa pendentes"                 # todos, com jogador, versão e idade
kubectl -n applications-dev exec deploy/minecraft -c minecraft -- \
  rcon-cli "ndsa destravar TaldoJovis"      # só MOSTRA o que será perdido
kubectl -n applications-dev exec deploy/minecraft -c minecraft -- \
  rcon-cli "ndsa destravar TaldoJovis bau confirmar"
```

`destravar` descarta o snapshot: as alterações daquela sessão se perdem e o
container volta ao último save bom. Prefira `/nds refresh_chest`: ele tenta
aplicar antes de descartar.

O lock é por `(jogador, container)`: baú travado **não** trava a prateleira.
O lock também é em memória — um restart limpa o `locked` e o journal é
re-tentado no próximo open, então "travado" não é permanente por si só.

`pendentes` marca `ILEGÍVEL` quando o arquivo não parseia: aí não há snapshot
recuperável, só o descarte.
