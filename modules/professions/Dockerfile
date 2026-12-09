# syntax=docker/dockerfile:1
#
# NDSProfessions: uma imagem que NÃO RODA O JOGO. Ela carrega o jar de profissões
# até o nó e entrega ao initContainer do pod `minecraft`, que copia de um volume.
#
# ## Por que imagem, e não asset de release do GitHub
#
# O mesmo motivo do NascerDoSol: o repositório é privado, `releases/download`
# devolve 404 sem token, e servir o jar exigiria um PAT de longa duração dentro do
# cluster. O registry interno já é o caminho de todo o resto — `build-push-cluster`,
# `bump-digest.sh`, `registry-credentials`. O digest da imagem substitui um sha256
# de arquivo e é conferido pelo kubelet antes de o jar existir no volume.
#
# ## Por que uma imagem SEPARADA da do NascerDoSol
#
# São dois artefatos com dois ciclos de vida. Um bug de bônus de mineração não
# deve obrigar um rebuild do jar que desenha o menu — e, principalmente, cada um
# pode voltar atrás sozinho: trocar o digest de um não toca no outro.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` primeiro: o cache de dependências sobrevive a mudanças de Java.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# As mesmas checagens do CI, agora DENTRO do build. Um jar sem `plugin.yml` sobe,
# o Paper ignora o arquivo e o `/prof` some — sintoma que não aponta para o build.
#
# `paper-api` empacotado daria duas cópias da API no servidor; `sqlite-jdbc`
# empacotado daria dois drivers JDBC. O `provided` do pom existe para isso, e
# esta checagem é o que impede alguém de trocar o escopo sem perceber.
RUN set -eu; \
    jar=target/NDSProfessions.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsProfessionsPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|org/sqlite/)'; then \
      echo "dependencia provided empacotada no jar" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Nome fixo, e não o do artefato do Maven: é o caminho que o initContainer do
# Deployment lê, e ele não deve mudar se o `<finalName>` do pom mudar.
COPY --from=build /src/target/NDSProfessions.jar /NDSProfessions.jar
