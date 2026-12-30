# syntax=docker/dockerfile:1
#
# Builds `NDSChestsImprovements.jar` from the root Maven reactor and packages it in a minimal
# image that carries the jar (and config template) to the cluster.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

COPY pom.xml ./
COPY modules ./modules
RUN mvn -B -ntp -pl modules/nds-chestlock -am package -DskipTests

RUN set -eu; \
    jar=modules/nds-chestlock/target/NDSChestsImprovements.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'ChestSimPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|com/google/gson/)'; then \
      echo "provided dependency was bundled into the jar" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
COPY --from=build /src/modules/nds-chestlock/target/NDSChestsImprovements.jar /NDSChestsImprovements.jar
COPY --from=build /src/modules/nds-chestlock/target/classes/config.yml /config.yml
