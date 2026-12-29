# syntax=docker/dockerfile:1
#
# NDSHearts: an image that does NOT RUN THE GAME. It carries the jar to the node and delivers it to
# the `minecraft-test` pod's initContainer, which copies it to the volume.
#
# ## Why an image, and not a release asset
#
# The same reason as `NascerDoSol`: the repository is private, `releases/download`
# returns 404 without a token, and serving the jar would require a long-lived PAT inside
# the cluster. The internal registry is the path the rest of the repo already uses — the
# same `build-push-cluster`, the same `bump-digest.sh`, the same
# `registry-credentials` that the pod already declares.
#
# ## Why `busybox` and not `scratch`
#
# The initContainer needs `cp` and `chown`. `scratch` would force a second
# image just for the shell. Busybox is ~4 MB and is already the base of the other two
# plugin images in this repo.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` first: the dependency cache survives Java changes.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# The same CI checks, now inside the build. A jar without `plugin.yml` deploys,
# Paper ignores the file and `/hearts` disappears — a symptom that does not point to the
# build. And bundled `paper-api` would give two copies of the API in the JVM: the first
# plugin that depends on another version dies with `NoSuchMethodError`.
RUN set -eu; \
    jar=target/NDSHearts.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NdsHeartsPlugin\.class$'; \
    if jar tf "$jar" | grep -q '^io/papermc/paper/'; then \
      echo "paper-api empacotado no jar (deveria ser provided)" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Fixed name, and not the Maven artifact's: it is the path the Deployment's
# initContainer reads, and it must not change if the pom's `<finalName>` changes.
COPY --from=build /src/target/NDSHearts.jar /NDSHearts.jar
# The catalog also goes in the image, separate from the jar. `saveDefaultConfig()` only
# writes when the file does NOT exist: an old config on the PVC would never be
# replaced and the server would keep reading the old catalog (symptom seen
# in testing: every heart "kill 1x Pig"). The initContainer copies this file
# over it on every boot, as NascerDoSol does with its config.
COPY --from=build /src/target/classes/config.yml /config.yml
