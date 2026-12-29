# Pets — assets do FreeMinecraftModels (FMM)

Fonte de verdade dos pets que rodam no servidor do painel (`NDS`, EnxadaHost).
O código que consome esses arquivos é o `PetsBridge` do `NascerDoSol`
(`modules/plugin`) e a API em `modules/api/internal/domain/pets`; a parte de
modelos, módulos `.pet.yml` e scripts Lua é do plugin **FreeMinecraftModels**.

Cada arquivo aqui foi comparado por `sha256` com o que está no servidor em
produção e está idêntico.

## Onde cada arquivo vive no servidor

| Local no repo | Destino no servidor |
|---|---|
| `models_fmm/*.bbmodel` | `/plugins/FreeMinecraftModels/models/` |
| `config/*.pet.yml` | `/plugins/FreeMinecraftModels/models/` |
| `config/*.lua` | `/plugins/FreeMinecraftModels/pet_behaviors/` |

O `FreeMinecraftModels` lê o `.pet.yml` ao lado do `.bbmodel` de mesmo nome
base (ex.: `capybara.bbmodel` + `capivara.pet.yml`). O `pets.yml` global do
plugin (modo `COSMETIC`, limites) fica só no servidor.

## Deploy

Upload é manual pelo painel, um arquivo por vez, corpo cru
(`application/octet-stream`), com backup do anterior e conferência de `sha256`
depois (o mesmo fluxo do runbook do painel). Para aplicar sem reiniciar o
servidor, recarregue o FMM pelo console:

```
fmm reload
```

O log de boot esperado é `Loaded 16 pet species; pet mode is COSMETIC.`

## Conteúdo

- 16 espécies: `models_fmm/*.bbmodel` (versão ajustada para o FMM) e o
  `config/*.pet.yml` correspondente.
- 2 módulos Lua: `beija_flor_nectar.lua` e `corvo_soar.lua`.
- `catalogo-pets.csv`: catálogo com preço, tipo, habilidade, autor, licença e
  crédito de cada modelo.

Os `.bbmodel` de `models_fmm/` são derivados de modelos de terceiros — a
coluna `licenca`/`credito` de `catalogo-pets.csv` é a atribuição obrigatória.
Os arquivos originais e os previews ficam fora do git.
