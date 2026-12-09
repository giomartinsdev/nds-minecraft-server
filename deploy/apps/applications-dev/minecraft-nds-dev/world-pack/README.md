# `nds_world` — regras que precisam existir em todo mundo novo

Datapack mínimo, um único `minecraft:load`: fixa a borda do overworld em
15.000 de diâmetro (7.500 blocos para cada lado do 0,0), com dano lento fora
da borda.

Ele existe porque o reset de mundo apaga o `level.dat`, e a borda vive nele.
Se a borda fosse só um `/worldborder set` no console, o próximo reset (ou um
restore do PVC) a perderia. O `dataprep` copia este zip para
`/data/.datapacks` e para o mundo atual em todo boot; o `minecraft:load` roda
de novo quando o servidor sobe.

Gerar o zip depois de editar `border.mcfunction`:

```bash
python3 k8s/apps/applications-dev/minecraft-nds-dev/world-pack/build.py
```

Conferir em jogo:

```bash
kubectl -n applications-dev exec -c minecraft deploy/minecraft-nds-dev -- \
  rcon-cli 'worldborder get'
```
