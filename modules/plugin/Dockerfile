# syntax=docker/dockerfile:1
#
# NascerDoSol: an image that does NOT RUN THE GAME. It carries the plugin jar to
# the node and delivers it to the `minecraft` pod's initContainer, which copies it from a volume.
#
# ## Why an image, and not a GitHub release asset
#
# It used to be a release asset, and the design broke on a detail that only shows up in
# the pod: the repository is **private**. The URL `releases/download/<tag>/x.jar` returns
# 404 for anyone without a token (measured: 404 even when sending `Authorization`), and only
# the API URL with `Accept: application/octet-stream` returns the file. Serving
# that would require a long-lived PAT inside the cluster — exactly what
# `support/github-mcp` avoids — for a 29 KB jar.
#
# The cluster registry is the path the rest of the repo already uses: the same
# `build-push-cluster`, the same `bump-digest.sh`, the same `registry-credentials`
# that pods already declare in `imagePullSecrets`. The image digest replaces the
# file's sha256: immutable for the same reason, and verified by kubelet itself
# before the jar exists on the volume.
#
# ## Why `busybox` and not `scratch`
#
# The initContainer needs a shell (`cp`, `sed`, `chmod`, `chown`) to deliver
# the jar and write `config.yml` with the API key from the Secret. `scratch` would force the
# initContainer to run a second image just for the shell, and then the copy
# would depend on the two sharing the volume — three moving pieces to copy
# one file. Busybox is ~4 MB, has everything used here and is a stable
# base (Alpine abandoned busybox-as-base; official busybox did not).
#
# What is NOT in the image: `curl` — busybox's `wget` is enough for the only
# download (the DVC jar, see below) and busybox's own `sha256sum` verifies
# the byte. There is no other download to do: the NascerDoSol jar already comes from the
# Maven stage and its verified digest is the image's.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` first: the dependency cache survives Java changes.
# `-q` only hides the download; compilation errors still appear in full.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# The same CI checks, now INSIDE the build. A jar without `plugin.yml` or
# without the main class deploys, Paper ignores the file and `/nascerdosol` disappears —
# a symptom that does not point to the build. And `paper-api` leaking into the jar
# gives two copies of the API on the server (the pom's `provided` exists for that): the
# first plugin that depends on another version dies with `NoSuchMethodError`.
#
# `jar tf` instead of `unzip -l`: the stage has the JDK (which brings `jar`), not the
# `unzip` package.
RUN set -eu; \
    jar=target/NascerDoSol.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NascerDoSolPlugin\.class$'; \
    if jar tf "$jar" | grep -q '^io/papermc/paper/'; then \
      echo "paper-api empacotado no jar (deveria ser provided)" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Fixed name, and not the Maven artifact's: it is the path the Deployment's
# initContainer reads, and it must not change if the pom's `<finalName>` changes.
COPY --from=build /src/target/NascerDoSol.jar /NascerDoSol.jar

# --- DVC: the Discord bridge, delivered alongside --------------------------
#
# ## Why this jar comes in the SAME image
#
# The Voice Mobile menu returns `/dvc start`, `/dvc stop` and `/dvc group leave`. Without
# `voicechat-discord` those commands do not exist and the whole screen falls into
# the "the bridge is not installed" branch — exactly the symptom of "voice mobile does not
# work".
#
# The download happens HERE, in a stage with `curl` and `sha256sum`, and not in the
# initContainer: the final stage's `busybox` has neither. Downloading there
# would mean asking for `curl` from an image that lacks it, or relying on a checksum-less `wget`.
#
# ## What guarantees the byte is right
#
# The `sha256` is pinned below and `sha256sum -c` fails the BUILD if it does not match —
# a jar swapped on the CDN becomes a red build, not a broken voice server
# discovered by a player. After that the image digest plays the role that
# NascerDoSol's does: kubelet verifies it before the container exists.
#
# ## Why 3.2.2 and paper
#
# It is the version that declares `26.3` (ours) and is the `paper`/`purpur`/`folia` build.
# The jar brings `natives/linux-aarch64`, which is the node's architecture — without it DVC
# loads and dies on the first `native`.
ARG DVC_URL=https://cdn.modrinth.com/data/S1jG5YV5/versions/SUialMd7/voicechat-discord-paper-3.2.2.jar
ARG DVC_SHA256=0dbb666496414b803d3fd96f4dc1c921d4d32484172a7cf1f62cc537cecc9a89
RUN set -eu; \
    wget -q -O /tmp/voicechat-discord.jar "$DVC_URL"; \
    echo "$DVC_SHA256  /tmp/voicechat-discord.jar" | sha256sum -c -; \
    mv /tmp/voicechat-discord.jar /voicechat-discord.jar
