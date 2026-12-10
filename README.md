# nds-minecraft-server

Stack Minecraft do NDS: a API dos menus, os três plugins (NascerDoSol,
NDSProfessions, NDSHearts), os packs e os manifestos do cluster.

Este repositório nasceu de um recorte do `gio-random-projects`: o código e os
manifestos foram copiados **inteiros**, com os mesmos basenames de diretório,
para que o ArgoCD adotasse as Applications existentes em vez de recriá-las. O
repositório antigo deixou de conter qualquer coisa de Minecraft depois que este
virou autoritativo.

## Layout

```
modules/            código que vira imagem ou jar
  api/              API dos menus (Go) — /v1/*
  plugin/           NascerDoSol.jar (Paper)
  professions/      NDSProfessions.jar
  hearts/           NDSHearts.jar
  expansions/       fontes de referência das expansões (não builda)
deploy/             GitOps (ArgoCD aplica a partir daqui)
  bootstrap/
    appset.yaml               ApplicationSet `root` (main) — varre deploy/apps/*/*
    applications/*.yaml       Applications que já existiam no cluster (adotadas)
  apps/
    applications/minecraft-api/            API de produção
    applications-dev/minecraft-api-dev/    API de dev
    applications-dev/minecraft-nds-dev/    servidor de jogo + plugins
    persistence/minecraft-backup-whatsapp/ backup do mundo por WhatsApp
  components/minecraft-redis/             cache do agregado de carteiras
```

## Branches

| branch | onde aplica | o que é |
| ------ | ----------- | ------- |
| `main` | ArgoCD `root` (`deploy/apps/*/*`, menos as três adotadas) | produção |
| `dev`  | Applications `*-dev` | servidor de jogo e API de teste |

O servidor que os jogadores usam é o `minecraft-nds-dev` (namespace
`applications-dev`): ele segue `dev`, como a API de dev. "Testar antes de
publicar" é o desenho, não um acidente.

## CI/CD

Tudo roda no runner self-hosted do cluster (`runs-on: vps-arm64`), porque o
registry é `registry.support.svc.cluster.local:5000` — HTTP puro, sem DNS
público, alcançável só de dentro.

| workflow | gatilho | resultado |
| -------- | ------- | --------- |
| `api-dev.yml` | push em `dev`, `modules/api/**` | testa (testcontainers) → publica `minecraft-api-dev` → grava o digest em `deploy/apps/applications-dev/minecraft-api-dev/` |
| `api-prod.yml` | push em `main`, `modules/api/**` | testa → publica `minecraft-api` → grava o digest em `deploy/apps/applications/minecraft-api/` |
| `plugin.yml` | push em `dev`/`main`, `modules/plugin/**` | publica `nascerdosol`; em `dev` grava o digest, em `main` publica o jar (artifact + release) |
| `professions.yml` | idem, `modules/professions/**` | `ndsprofessions` |
| `hearts.yml` | idem, `modules/hearts/**` | `ndshearts` |
| `gitops-validate.yml` | pull request e push em `deploy/**` | renderiza todo kustomization e valida com kubeconform |

Gravar o digest é o deploy: o manifesto fixa `@sha256:` e o ArgoCD (auto-sync +
selfHeal) aplica. Nada de `kubectl apply` no dia a dia.

### Produção dos plugins (o jar no painel)

O servidor ao vivo **não roda no cluster**: é um painel (EnxadaHost) com upload
de arquivo. O caminho de uma mudança de plataforma é:

1. merge em `main` → `plugin.yml`/`professions.yml`/`hearts.yml` publicam o jar
   como release (`nascerdosol-<data>-<sha>`, `ndsprofessions-…`, `ndshearts-…`);
2. `gh release download <tag> -p '*.jar'`;
3. subir em `/plugins/<Jar>.jar` no painel, com backup do anterior;
4. reiniciar o servidor **somente com 0 jogadores** (`list` pelo console).

Para **código dos três jars** existe o caminho sem restart:
`tools/ndshot/nds-hotdeploy.sh --panel <plugin> --sim-eu-sei` faz backup,
confere o jar byte a byte e chama `/plugman reload`. O reload de config é
`/ndsa recarregar`, `/ndsa coracoes recarregar` e `/ndsa profissao recarregar`.
Runbook completo: [`docs/minecraft/minecraft-hot-reload.md`](docs/minecraft/minecraft-hot-reload.md).

O passo 3/4 continua manual de propósito: reiniciar um servidor de jogo com
gente online (ou hot-reloadar produção) não é uma decisão que um push deva
tomar sozinho. Paper, Geyser, Floodgate e ViaVersion **só** por restart.

## Bootstrap do cluster (uma vez)

```sh
# 1. credencial de clone do ArgoCD (repo privado)
kubectl -n argocd get secret repo-github-giomartinsdev   # já existe; confira o repoURL

# 2. ApplicationSet raiz
kubectl apply -f deploy/bootstrap/appset.yaml

# 3. as três Applications adotadas
kubectl apply -f deploy/bootstrap/applications/
```

As Applications de `deploy/bootstrap/applications/` existem porque já eram donas
de recursos com PVC no cluster: aplicar o arquivo troca `spec.source` na MESMA
Application (mesmo UID) e nada é apagado. O cabeçalho de cada arquivo descreve o
procedimento completo.

## Segredos (nunca no git)

- `support/registry-credentials` — pull/push do registry;
- `argocd/repo-github-giomartinsdev` — clone deste repositório;
- `applications/minecraft-api` — `API_KEY` da API de produção;
- `applications-dev/minecraft-api-dev` — `API_KEY` da API de dev;
- `applications-dev/minecraft` — `MC_API_KEY`, `RCON_PASSWORD` e
  `CRAUDE_API_KEY` (chave do 9router usada pelo `/craude`).

## Rodando local

```sh
cd modules/api && go test ./...      # testcontainers: precisa de Docker
cd modules/plugin && mvn -q package  # target/NascerDoSol.jar
```
