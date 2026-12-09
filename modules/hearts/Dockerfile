# syntax=docker/dockerfile:1
#
# NDSHearts: uma imagem que NÃO RODA O JOGO. Carrega o jar até o nó e entrega ao
# initContainer do pod `minecraft-test`, que copia para o volume.
#
# ## Por que imagem, e não asset de release
#
# O mesmo motivo do `NascerDoSol`: o repositório é privado, `releases/download`
# devolve 404 sem token, e servir o jar exigiria um PAT de longa duração dentro
# do cluster. O registry interno é o caminho que o resto do repo já usa — o
# mesmo `build-push-cluster`, o mesmo `bump-digest.sh`, o mesmo
# `registry-credentials` que o pod já declara.
#
# ## Por que `busybox` e não `scratch`
#
# O initContainer precisa de `cp` e `chown`. `scratch` obrigaria uma segunda
# imagem só para o shell. O busybox é ~4 MB e já é a base das outras duas
# imagens de plugin deste repo.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` primeiro: o cache de dependências sobrevive a mudanças de Java.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# As mesmas checagens do CI, agora dentro do build. Um jar sem `plugin.yml` sobe,
# o Paper ignora o arquivo e o `/hearts` some — sintoma que não aponta para o
# build. E `paper-api` empacotado daria duas cópias da API na JVM: o primeiro
# plugin que depender de outra versão morre com `NoSuchMethodError`.
RUN set -eu; \
    jar=target/NDSHearts.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsHeartsPlugin\.class$'; \
    if jar tf "$jar" | grep -q '^io/papermc/paper/'; then \
      echo "paper-api empacotado no jar (deveria ser provided)" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Nome fixo, e não o do artefato do Maven: é o caminho que o initContainer do
# Deployment lê, e ele não pode mudar se o `<finalName>` do pom mudar.
COPY --from=build /src/target/NDSHearts.jar /NDSHearts.jar
# O catálogo também vai na imagem, separado do jar. O `saveDefaultConfig()` só
# escreve quando o arquivo NÃO existe: um config velho no PVC nunca seria
# substituído e o servidor continuaria lendo o catálogo antigo (sintoma visto
# em teste: todos os corações "mate 1x Pig"). O initContainer copia este arquivo
# por cima a cada boot, como o NascerDoSol faz com o config dele.
COPY --from=build /src/target/classes/config.yml /config.yml
