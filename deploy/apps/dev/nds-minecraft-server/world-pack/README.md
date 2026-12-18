# `nds_world` — rules that need to exist in every new world

Minimal datapack, a single `minecraft:load`: sets the overworld border to
15,000 in diameter (7,500 blocks on each side of 0,0), with slow damage outside
the border.

It exists because the world reset wipes `level.dat`, and the border lives in it.
If the border were just a `/worldborder set` in the console, the next reset (or
a PVC restore) would lose it. `dataprep` copies this zip to `/data/.datapacks`
and to the current world on every boot; `minecraft:load` runs again when the
server comes up.

Generate the zip after editing `border.mcfunction`:

```bash
python3 deploy/apps/dev/nds-minecraft-server/world-pack/build.py
```

Check in game:

```bash
kubectl -n dev exec -c minecraft deploy/nds-minecraft-server -- \
  rcon-cli 'worldborder get'
```
