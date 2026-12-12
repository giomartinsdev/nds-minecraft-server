# AFK e kick por inatividade

Como o servidor do painel trata jogador parado (11/12/2026).

## Regra atual

1. **5 min sem nenhuma atividade** → Essentials marca o jogador como `[AFK]` e
   anuncia no chat (`broadcast-afk-message: true`). Qualquer movimento, chat,
   comando ou interação cancela a contagem.
2. **15 min sem atividade** → o jogador é **kickado** com a mensagem
   `Você ficou AFK e foi desconectado. Volte quando estiver jogando.`

O aviso de AFK existe justamente para servir de aviso antes do kick: são 10 min
entre a mensagem e a desconexão. O primeiro valor (6 min) foi curto demais e
gerou reclamação; vale a folga de 10 min.

## Onde está configurado

`/plugins/Essentials/config.yml` (produção):

```yaml
auto-afk: 300
auto-afk-timeout: 900
afk-timeout-commands:
  - kick {USERNAME} Você ficou AFK e foi desconectado. Volte quando estiver jogando.
```

- O `auto-afk-timeout` **conta da última atividade**, não do aviso de AFK.
  Precisa ser maior que `auto-afk` para o aviso aparecer antes do kick.
- Com `afk-timeout-commands` preenchido, o Essentials dispara o comando (aqui,
  `kick`) em vez do kick padrão em inglês. O `{USERNAME}` é substituído pelo
  nome do jogador; o comando roda pelo console, uma vez só.
- Aplicar sem restart: `/essentials reload` (foi o que valeu em 11/12 16:30).
- `server.properties` continua com `player-idle-timeout=0` (kick por
  ociosidade do vanilla desligado). O caminho é o Essentials.

## Quem é isento

`essentials.afk.kickexempt` — o Essentials checa essa permissão e também
`essentials.kick.exempt` antes de kickar.

O grupo `default` **não** tem a permissão (foi removida em 11/12). Não existe
grupo de staff no LuckPerms; a isenção é por usuário:

| jogador | por quê |
|---|---|
| `TaldoJovis` | dono |
| `UkesleyJ` | op |
| `Thiagooxsila` | op |
| `0a91fee1-941f-3769-9c14-add1716a74de` (`MedidorStats`) | op/conta de medição |

Novo staff: `lp user <nome> permission set essentials.afk.kickexempt true`.

O plugin `NascerDoSol` (`anti-kick.minutes: 5`) continua ativo: ele dá um nudge
em quem está parado para reduzir kick por **keepalive timeout** — que é outra
coisa (cliente parou de responder) e não tem relação com esta regra.

## Mudar o tempo

```yaml
auto-afk: 300          # quando anuncia [AFK]
auto-afk-timeout: 900  # quando kicka (contado da última atividade)
```

- Kick no mesmo instante do aviso: `auto-afk-timeout: 300`.
- Voltar ao valor de 11/12 (6 min): `auto-afk-timeout: 360`.
- Só avisar, nunca kickar: `auto-afk-timeout: -1` e `afk-timeout-commands`
  vazio.
- Sempre `auto-afk-timeout` > `auto-afk`, senão o jogador é kickado sem ver o
  aviso.

Depois de editar: subir por `files/write` (corpo cru, `--data-binary`) e
conferir com `cmp`, e então `/essentials reload`.

## Rollback

- Config anterior: `.nds-hotdeploy/Essentials-config.yml.bak-20261211-162903`
- Permissão do `default` de volta: `lp group default permission set
  essentials.afk.kickexempt true`
- Documentação de operação do painel: [`minecraft-ops-painel.md`](minecraft-ops-painel.md)
