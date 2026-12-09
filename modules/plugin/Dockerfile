# syntax=docker/dockerfile:1
#
# NascerDoSol: uma imagem que NÃO RODA O JOGO. Ela carrega o jar do plugin até o
# nó e entrega ao initContainer do pod `minecraft`, que copia de um volume.
#
# ## Por que imagem, e não um asset de release do GitHub
#
# Era asset de release, e o desenho quebrou por um detalhe que só aparece no
# pod: o repositório é **privado**. A URL `releases/download/<tag>/x.jar` devolve
# 404 para quem não tem token (medido: 404 mesmo mandando `Authorization`), e só
# a URL da API com `Accept: application/octet-stream` devolve o arquivo. Servir
# isso exigiria um PAT de longa duração dentro do cluster — exatamente o que o
# `support/github-mcp` evita — por um jar de 29 KB.
#
# O registry do cluster é o caminho que o resto do repo já usa: o mesmo
# `build-push-cluster`, o mesmo `bump-digest.sh`, o mesmo `registry-credentials`
# que os pods já declaram em `imagePullSecrets`. O digest da imagem substitui o
# sha256 do arquivo: imutável pelo mesmo motivo, e conferido pelo próprio kubelet
# antes de o jar existir no volume.
#
# ## Por que `busybox` e não `scratch`
#
# O initContainer precisa de shell (`cp`, `sed`, `chmod`, `chown`) para entregar
# o jar e escrever o `config.yml` com a API key do Secret. `scratch` obrigaria o
# initContainer a rodar uma segunda imagem só para o shell, e aí a cópia
# dependeria de as duas compartilharem o volume — três peças móveis para copiar
# um arquivo. O busybox é ~4 MB, tem tudo o que é usado aqui e é uma base
# estável (Alpine abandonou busybox-as-base; o busybox oficial não).
#
# O que NÃO está na imagem: `curl` — o `wget` do busybox basta para o único
# download (o jar do DVC, ver abaixo) e o `sha256sum` do próprio busybox confere
# o byte. Não há outro download para fazer: o jar do NascerDoSol já vem do palco
# Maven e o digest verificado dele é o da imagem.
FROM maven:3.9-eclipse-temurin-25@sha256:93b8a14ea2f412782e4e842651273b4d903e35cc496284f178fbbe2d67d00976 AS build
WORKDIR /src

# `pom.xml` primeiro: o cache de dependências sobrevive a mudanças de Java.
# O `-q` esconde só o download; erro de compilação continua aparecendo inteiro.
COPY pom.xml ./
RUN mvn -B -ntp -q dependency:go-offline

COPY src ./src
RUN mvn -B -ntp package

# As mesmas checagens do CI, agora DENTRO do build. Um jar sem `plugin.yml` ou
# sem a classe principal sobe, o Paper ignora o arquivo e o `/nascerdosol` some —
# sintoma que não aponta para o build. E `paper-api` vazando para dentro do jar
# dá duas cópias da API no servidor (o `provided` do pom existe para isso): o
# primeiro plugin que depender de outra versão morre com `NoSuchMethodError`.
#
# `jar tf` em vez de `unzip -l`: o palco tem o JDK (que traz o `jar`), não o
# pacote `unzip`.
RUN set -eu; \
    jar=target/NascerDoSol.jar; \
    test -f "$jar"; \
    jar tf "$jar" | grep -q '^plugin\.yml$'; \
    jar tf "$jar" | grep -q 'NascerDoSolPlugin\.class$'; \
    if jar tf "$jar" | grep -q '^io/papermc/paper/'; then \
      echo "paper-api empacotado no jar (deveria ser provided)" >&2; exit 1; \
    fi

FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
# Nome fixo, e não o do artefato do Maven: é o caminho que o initContainer do
# Deployment lê, e ele não deve mudar se o `<finalName>` do pom mudar.
COPY --from=build /src/target/NascerDoSol.jar /NascerDoSol.jar

# --- DVC: a ponte do Discord, entregue junto -------------------------------
#
# ## Por que este jar vem na MESMA imagem
#
# O menu Voice Mobile devolve `/dvc start`, `/dvc stop` e `/dvc group leave`. Sem
# o `voicechat-discord` esses comandos não existem e a tela inteira fica no ramo
# "a ponte não está instalada" — foi exatamente o sintoma de "o voice mobile não
# funciona".
#
# O download acontece AQUI, num estágio com `curl` e `sha256sum`, e não no
# initContainer: o `busybox` do palco final não tem nenhum dos dois. Baixar lá
# seria pedir `curl` a uma imagem que não tem, ou confiar num `wget` sem checksum.
#
# ## O que garante que o byte é o certo
#
# O `sha256` está cravado abaixo e o `sha256sum -c` falha o BUILD se não bater —
# um jar trocado no CDN vira build vermelho, não um servidor de voz quebrado
# descoberto por um jogador. Depois disso o digest da imagem faz o papel que o
# do NascerDoSol faz: o kubelet confere antes de o container existir.
#
# ## Por que 3.2.2 e paper
#
# É a versão que declara `26.3` (a nossa) e é o build `paper`/`purpur`/`folia`.
# O jar traz `natives/linux-aarch64`, que é a arquitetura do nó — sem ele o DVC
# carrega e morre no primeiro `native`.
ARG DVC_URL=https://cdn.modrinth.com/data/S1jG5YV5/versions/SUialMd7/voicechat-discord-paper-3.2.2.jar
ARG DVC_SHA256=0dbb666496414b803d3fd96f4dc1c921d4d32484172a7cf1f62cc537cecc9a89
RUN set -eu; \
    wget -q -O /tmp/voicechat-discord.jar "$DVC_URL"; \
    echo "$DVC_SHA256  /tmp/voicechat-discord.jar" | sha256sum -c -; \
    mv /tmp/voicechat-discord.jar /voicechat-discord.jar
