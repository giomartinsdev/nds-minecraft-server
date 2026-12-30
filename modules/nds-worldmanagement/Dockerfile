# syntax=docker/dockerfile:1
#
# Builds `NDSWorldManagement.jar` and carries the voicechat-discord bridge that
# the voice screens depend on.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

COPY pom.xml ./
COPY modules ./modules
RUN mvn -B -ntp -pl modules/nds-worldmanagement -am package -DskipTests

RUN set -eu; \
    jar=modules/nds-worldmanagement/target/NDSWorldManagement.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsWorldManagementPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|com/google/gson/)'; then \
      echo "provided dependency was bundled into the jar" >&2; exit 1; \
    fi

ARG DVC_URL=https://cdn.modrinth.com/data/S1jG5YV5/versions/SUialMd7/voicechat-discord-paper-3.2.2.jar
ARG DVC_SHA256=0dbb666496414b803d3fd96f4dc1c921d4d32484172a7cf1f62cc537cecc9a89
RUN set -eu; \
    curl -fsSL -o /tmp/voicechat-discord.jar "$DVC_URL"; \
    echo "$DVC_SHA256  /tmp/voicechat-discord.jar" | sha256sum -c -; \
    mv /tmp/voicechat-discord.jar /voicechat-discord.jar

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
COPY --from=build /src/modules/nds-worldmanagement/target/NDSWorldManagement.jar /NDSWorldManagement.jar
COPY --from=build /voicechat-discord.jar /voicechat-discord.jar
