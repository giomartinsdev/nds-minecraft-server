> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Ajuste de performance do Blaze (Paper 26.3)

O servidor de jogo roda na Blaze (`sd-br13.blazebr.com`, jogo `26179`), não no
cluster. O acesso é SFTP na porta `14000`; a raiz é a pasta do servidor, então
`/server.properties` no SFTP é o arquivo que o painel chama de
`server.properties`.

Este documento registra **o que foi mudado, por quê e como voltar**. As versões
anteriores estão no próprio servidor com o sufixo `.pre-perf-20261206-122619`
(ou `.bak-…`, das mudanças anteriores).

## O diagnóstico antes de mexer

O `spigot.yml` já estava no ponto: `mob-spawn-range: 6`,
`entity-activation-range` baixo, `merge-radius` 6.5, hopper 8/8,
`max-entity-collisions: 2`, `sync-chunk-writes=false`,
`region-file-compression=lz4`. Nenhum log dos últimos três dias tinha
`Can't keep up` — ou seja, **o servidor não estava em lag**; o ajuste é margem,
não resgate.

O item que ainda não tem resposta é o **heap**. `user_jvm_args.txt` não define
`-Xmx`, então o valor vem do painel da Blaze. Com 38 plugins (Grim, Via,
Geyser, CraftEngine, FMM, ExecutableItems, voicechat×3…), 4 GB passa aperto e o
sintoma apareceria como pausa de GC, não como plugin culpado. **Conferir o plano
no painel** é o próximo passo de maior impacto.

## O que mudou

| Arquivo | Antes | Depois | Por quê |
|---|---|---|---|
| `config/paper-world-defaults.yml` | `anti-xray.engine-mode: 2` | `3` | O mode 2 decide bloco a bloco em cada chunk enviado. O 3 decide uma vez por camada: menos CPU, e ainda esconde minério exposto em caverna (o mode 1, que seria o mais barato, não esconde). Reduz ~2× o pacote de entrada porque camadas iguais comprimem melhor. |
| `config/paper-world-defaults.yml` | `chunks.delay-chunk-unloads-by: 10s` | `2s` | 10s mantinha chunk carregado (RAM + tick de entidade) depois que todos saíam. O chunk de destino de quem anda continua carregado. |
| `server.properties` | `entity-broadcast-range-percentage=100` | `75` | Menos pacotes de posição de entidade por jogador. A nametag/mob some um pouco mais cedo — é o único efeito visível. |
| `plugins/TAB/config.yml` | `default-refresh-interval: 500` | `1000` | O TAB avalia placeholder de TODOS os jogadores online 2×/s para belowname e sidebar. 1 s é o mesmo ritmo do sidebar do NascerDoSol e metade do custo de PlaceholderAPI. |

O `hidden-blocks` do anti-xray **não** foi enxugado: a lista de 23 blocos é o que
o mode 3 usa para semear os falsos, e cortar item dela enfraquece a proteção sem
ganho medível.

## O que NÃO foi mudado (e por quê)

- **`view-distance`** continua `10`. Baixar para 8 é o maior ganho por jogador,
  mas o horizonte diminui — é decisão de gameplay, não de config.
- **`simulation-distance: 4`** já está no osso.
- **`network-compression-threshold: 256`** — com Geyser e voice, subir piora
  banda.
- **`per-player-mob-spawns: true`**, `optimize-explosions`,
  `redstone-implementation: ALTERNATE_CURRENT` — já no ponto certo.
- **`purpur.yml`** (61 KB) é **inerte**: este servidor é Paper, não Purpur. Não
  pesa, mas engana quem for editar.

## Como aplicar e reverter

O servidor **não** tem `enable-rcon` (`server.properties`), então não dá para
recarregar de fora. `paper-world-defaults.yml` e `server.properties` só valem
depois de **restart**; o TAB aceita `/tab reload` em jogo.

Reverter é copiar o `.pre-perf-20261206-122619` por cima do arquivo e reiniciar:

```bash
# exemplo, por SFTP
cp /config/paper-world-defaults.yml.pre-perf-20261206-122619 /config/paper-world-defaults.yml
cp /server.properties.pre-perf-20261206-122619 /server.properties
cp /plugins/TAB/config.yml.pre-perf-20261206-122619 /plugins/TAB/config.yml
```

## Plugins desligados

Desligar é **renomear o `.jar`** para `.disabled`: o servidor não carrega, o
`config.yml` e os bancos ficam intactos, e voltar é renomear de volta. Nenhum
destes tinha dado de jogador.

| Plugin | Desligado em | Por quê | Voltar |
|---|---|---|---|
| TickFlow | 2026-12-06 | Ver abaixo | `mv TickFlow-1.3.1.jar.disabled TickFlow-1.3.1.jar` |

### TickFlow (jar lido e descompilado)

O jar foi baixado e descompilado (`javap`): 31 classes, 10 features. A maior
parte repete o que o Paper/Spigot deste servidor já fazem:

| Feature | O Paper já cobre? |
|---|---|
| `armor-stand-optimization` | Sim, e melhor (`entities.armor-stands.tick: false`) |
| `projectile-cleanup` | Sim (`non-player-arrow-despawn-rate: 20`) |
| `xp-merging` | Sim, com raio maior (`merge-radius.exp: 6.0`) |
| `fast-trash-despawn`, `item-merging` | Já vinham desligadas no config |

O que ele fazia de **único** — e por que saiu:

- `chunk-entity-limiter` (25 do mesmo tipo por chunk): é o único ganho real.
  Perder isso deixa só o `spawn-limits` do `bukkit.yml`, que é global.
- `villager-lobotomy`: a cada 5 s marca `setAware(false)` em vilarejo preso
  (bom) **e** zera `setUses` das trocas com 5% de chance (ruim: troca de livro
  nunca trava, com o datapack `nds_balance` vira economia infinita de esmeralda).
- `adaptive-spawn-throttling` / `adaptive-growth-throttling`: sob TPS baixo
  cancelam spawn e freiam cana/cacto/kelp/bambu — mudança de gameplay silenciosa.
- Envia bStats: telemetria de plugin terceiro fechado.

Se o efeito de villager for desejado depois, dá para chegar perto sem plugin em
`paper-world-defaults.yml`:

```yaml
tick-rates:
  behavior:
    villager:
      acquirepoi: 200        # padrão 120
      validatenearbypoi: 100 # padrão 60
```

## Outros candidatos (não aplicados)

38 plugins é muito para o tamanho do servidor. Os candidatos restantes, do mais
claro ao mais polêmico, ficam registrados para quando houver medição do
`/spark`:

- **GrimAC + ViaVersion + ViaBackwards** — o log avisa
  `ViaBackwards on 1.21.2+ unsupported` (veículos para cliente antigo). É o maior
  ganho isolado de CPU **se** todos os jogadores já estão no 26.3.
- **CraftEngine × FreeMinecraftModels × ExecutableItems/SCore/ExecutableCrafting**
  — três stacks de item custom; os que não estiverem em uso são boot e tick
  pagos à toa. `CustomTrades` loga `Nexo nicht gefunden!` e provavelmente está
  morto.
- **ImageFrame / AxiomPaper / JourneyMap** — pesados, só valem se usados.
- **Essentials** loga `unsupported server version` e reclama de Vault (LuckPerms
  existe, Vault não).

O caminho para decidir isso é medir, não adivinhar: `/spark profiler start`,
60 s com gente online, `stop`, e ler o que está no topo.
