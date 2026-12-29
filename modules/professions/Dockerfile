# syntax=docker/dockerfile:1
#
# NDSProfessions: an image that does NOT RUN THE GAME. It carries the professions jar
# to the node and delivers it to the `minecraft` pod's initContainer, which copies it from a volume.
#
# ## Why an image, and not a GitHub release asset
#
# The same reason as NascerDoSol: the repository is private, `releases/download`
# returns 404 without a token, and serving the jar would require a long-lived PAT inside the
# cluster. The internal registry is already the path of everything else — `build-push-cluster`,
# `bump-digest.sh`, `registry-credentials`. The image digest replaces a file sha256
# and is verified by kubelet before the jar exists on the volume.
#
# ## Why an image SEPARATE from NascerDoSol's
#
# They are two artifacts with two lifecycles. A mining bonus bug must not
# force a rebuild of the jar that draws the menu — and, especially, each one
# can roll back on its own: changing one digest does not touch the other.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` first: the dependency cache survives Java changes.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# The same CI checks, now INSIDE the build. A jar without `plugin.yml` deploys,
# Paper ignores the file and `/prof` disappears — a symptom that does not point to the build.
#
# Bundled `paper-api` would give two copies of the API on the server; bundled `sqlite-jdbc`
# would give two JDBC drivers. The pom's `provided` exists for that, and
# this check is what stops someone from changing the scope without noticing.
RUN set -eu; \
    jar=target/NDSProfessions.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsProfessionsPlugin\.class$'; \
    if jar tf "$jar" | grep -qE '^(io/papermc/paper/|org/sqlite/)'; then \
      echo "dependencia provided empacotada no jar" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Fixed name, and not the Maven artifact's: it is the path the Deployment's
# initContainer reads, and it must not change if the pom's `<finalName>` changes.
COPY --from=build /src/target/NDSProfessions.jar /NDSProfessions.jar
