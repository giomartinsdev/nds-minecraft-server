# syntax=docker/dockerfile:1
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

RUN set -eu; \
    jar=target/NDSDimensions.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsDimensionsPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|com/google/gson/)'; then \
      echo "dependencia provided empacotada no jar" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
COPY --from=build /src/target/NDSDimensions.jar /NDSDimensions.jar
COPY --from=build /src/target/classes/config.yml /config.yml
