# Visual assets

This directory holds the public visual material used by the root README and the
documentation. None of the images here pretend to be an in-game screenshot: the
hardware / 3D renders and icon previews are exported design assets, and the GUI
and item art is taken directly from the resource packs in this repository.

| Path | What it is | Source |
| --- | --- | --- |
| [`logo.svg`](logo.svg) | Nascer do Sol logo (sun over a blocky horizon + wordmark) | Hand-authored SVG in this repository |
| [`banner.svg`](banner.svg) | Wide banner used at the top of the root README | Hand-authored SVG in this repository |
| [`gui/nds_home.png`](gui/nds_home.png) | Java menu home skin (176×222, slate + gold frame) | `deploy/apps/dev/nds-minecraft-server/gui-pack` |
| [`gui/admin.png`](gui/admin.png) | Java admin panel skin (176×222, slate + gold frame, 6×9 wells) | `deploy/apps/dev/nds-minecraft-server/gui-pack` |
| [`gui/menu.png`](gui/menu.png) | Generic Java chest menu skin (176×222) | `deploy/apps/dev/nds-minecraft-server/gui-pack` |
| [`icons/menu/`](icons/menu/) | Menu item icons (wallet, pets, professions, voice, ranking, backpack, profile, inbox, virtual chest, shop, navigation) | `gui-pack` item textures |
| [`icons/hearts/`](icons/hearts/) | A selection of collectible heart icons | `gui-pack` item textures |
| [`icons/level-30/`](icons/level-30/) | 15 profession level-30 ability icons (256×256 previews) | Design preview renders (local-only source) |
| [`pets/`](pets/) | 16 pet render previews (`*.webp`) | Design preview renders (local-only source) |
| [`screenshots/README.md`](screenshots/README.md) | Capture list and guidance for real in-game screenshots | — (captures still to be taken) |

## Design notes

- Palette: deep slate (`#0b1322` / `#1b2b44`), gold (`#ffd768` / `#f3c14b`) and
  warm sun gradients (`#fff4c2` → `#ef8121`), matching the `gui-pack` menu art.
- The SVG logo and banner are text-selectable, responsive and work on both light
  and dark GitHub themes.
- The PNG/WebP files are kept at their original pixel-art resolution; do not
  upscale or re-encode them when reusing in docs.

## Adding assets

1. Keep real screenshots in `screenshots/` with the names proposed in the
   capture list, and remove the placeholder note from the README when they land.
2. Never mock up an in-game screenshot and present it as real gameplay.
3. Prefer small, optimized files; use `webp` for renders and keep PNGs lossless
   for pixel art.
