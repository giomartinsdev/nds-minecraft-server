# syntax=docker/dockerfile:1
#
# NDSCommon: uma imagem que NÃO RODA O JOGO. Carrega o jar de montarias até o nó
# e entrega ao initContainer do pod `minecraft-nds-dev`, que copia para o PVC.
#
# ## Por que imagem, e não asset de release
#
# O mesmo motivo dos outros três plugins: o repositório é privado,
# `releases/download` devolve 404 sem token, e servir o jar exigiria um PAT de
# longa duração dentro do cluster. O registry interno é o caminho que o resto do
# repo já usa — o digest da imagem é conferido pelo kubelet antes de o jar
# existir no volume.
#
# ## Por que o `config.yml` NÃO vai na imagem
#
# A config DESTE plugin é a credencial da API (`api-key`), que muda por ambiente
# e nunca é commitada. O initContainer do Deployment escreve o arquivo a partir
# de um ConfigMap com `__API_KEY__`, como o NascerDoSol faz. Os números de jogo
# (chances, selas, fôlego) não moram no arquivo: vêm do Postgres pela API.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` primeiro: o cache de dependências sobrevive a mudanças de Java.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# As mesmas checagens do CI, agora DENTRO do build. Um jar sem `plugin.yml` sobe,
# o Paper ignora o arquivo e as montarias somem sem erro. E `paper-api`/`gson`
# empacotados dariam duas cópias na JVM — o `provided` do pom existe para isso.
RUN set -eu; \
    jar=target/NDSCommon.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsCommonPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|com/google/gson/)'; then \
      echo "dependencia provided empacotada no jar" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Nome fixo, e não o do artefato do Maven: é o caminho que o initContainer do
# Deployment lê, e ele não pode mudar se o `<finalName>` do pom mudar.
COPY --from=build /src/target/NDSCommon.jar /NDSCommon.jar
