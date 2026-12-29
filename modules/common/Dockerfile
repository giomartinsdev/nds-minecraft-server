# syntax=docker/dockerfile:1
#
# NDSCommon: an image that does NOT RUN THE GAME. It carries the mounts jar to the node
# and delivers it to the `minecraft-nds-dev` pod's initContainer, which copies it to the PVC.
#
# ## Why an image, and not a release asset
#
# The same reason as the other three plugins: the repository is private,
# `releases/download` returns 404 without a token, and serving the jar would require a long-lived PAT
# inside the cluster. The internal registry is the path the rest of the
# repo already uses — the image digest is verified by kubelet before the jar
# exists on the volume.
#
# ## Why `config.yml` does NOT go in the image
#
# THIS plugin's config is the API credential (`api-key`), which changes per environment
# and is never committed. The Deployment's initContainer writes the file from
# a ConfigMap with `__API_KEY__`, as NascerDoSol does. The game numbers
# (chances, saddles, stamina) do not live in the file: they come from Postgres through the API.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` first: the dependency cache survives Java changes.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# The same CI checks, now INSIDE the build. A jar without `plugin.yml` deploys,
# Paper ignores the file and the mounts vanish without an error. And bundled `paper-api`/`gson`
# would give two copies in the JVM — the pom's `provided` exists for that.
RUN set -eu; \
    jar=target/NDSCommon.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsCommonPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|com/google/gson/)'; then \
      echo "dependencia provided empacotada no jar" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Fixed name, and not the Maven artifact's: it is the path the Deployment's
# initContainer reads, and it must not change if the pom's `<finalName>` changes.
COPY --from=build /src/target/NDSCommon.jar /NDSCommon.jar
