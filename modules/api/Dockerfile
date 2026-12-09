# syntax=docker/dockerfile:1
#
# minecraft-api: o cérebro dos menus. Um binário estático, sem shell, sem
# arquivo de config — env e Postgres, como o uhumarketing-api.
#
# ## Por que distroless e não alpine
#
# O binário é CGO_ENABLED=0 e não chama nada externo: nem `psql`, nem `curl`.
# Distroless tira o shell (uma falha de segurança a menos) e o `nonroot` já vem
# com uid 65532, então o pod não roda como root sem precisar de
# `securityContext.runAsUser`.

FROM golang:1.25-alpine AS build
WORKDIR /src

# Só o go.mod/go.sum primeiro: o cache de módulos sobrevive a mudanças de código.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/minecraft-api .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/minecraft-api /minecraft-api

USER nonroot:nonroot
EXPOSE 8099
ENTRYPOINT ["/minecraft-api"]
