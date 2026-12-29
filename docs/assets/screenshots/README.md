# In-game screenshots — capture list

The repository currently ships **design assets only** (GUI skins, icons, pet
renders and item textures). Real in-game captures still need to be taken on a
running server. Do not substitute mockups for gameplay screenshots.

## Recommended captures

| Suggested file | What to show | Notes |
| --- | --- | --- |
| `01-home-java.png` | `/nds` open on Java Edition with the custom skin, icons visible over the cards | 1920×1080 or higher, GUI scale 2; full window including title bar of the chest |
| `02-admin-hub.png` | `/ndsa` admin hub on Java | Blur player names if the capture is from a live server |
| `03-polls.png` | Poll list and one open poll with results visible | Show the `✔ Seu voto` feedback |
| `04-shop.png` | NDSCoins shop and a listing detail | Include the wallet balance line |
| `05-virtual-chest.png` | Virtual chest or the craftable NDS backpack opening the same storage | Show both paths if possible |
| `06-hearts.png` | Heart collection with owned/locked states and the heart tooltip | One enabled passive/cast detail tooltip |
| `07-professions.png` | Profession overview and one profession detail screen | Use an account with some XP |
| `08-mounts.png` | Tamed mount with a gold/diamond saddle, and taming item tooltip | Daytime, clear background |
| `09-pets.png` | Pet album and a placed pet/example NPC | Use the pet renders in `../pets/` only if they are actually visible in-game |
| `10-bedrock-form.png` | The same `/nds` screen rendered as a Bedrock form (mobile or Geyser) | Captured from a Bedrock client, not emulated |
| `11-changelog-board.png` | Changelog `TextDisplay` board in the world | Readable angle, no HUD clutter |
| `12-rankings.png` | Ranking or profile screen with statistics | Blur other players' names if necessary |

## Capture rules

- Use a clean client with the server's resource packs active and no debug HUD.
- Crop only to the game window (or the relevant screen) and keep pixel art crisp.
- Never expose API keys, panel URLs, IP addresses, private hostnames or personal
  account details in the frame; use placeholder accounts or redact names.
- Store captures as optimized PNG (or WebP for wide shots) in this directory and
  add them to the README gallery in `docs/assets/README.md` and the root README.
