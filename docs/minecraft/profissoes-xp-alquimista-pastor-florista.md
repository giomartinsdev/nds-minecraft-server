# Profissões — XP de Alquimista, Pastor e Florista (12/12/2026)

Aplicado por **hot reload** (`/plugman reload NDSProfessions`), sem restart e
sem kick. O servidor nunca gerou o Nether: o Alquimista não tinha como subir de
nível, e Pastor e Florista tinham uma linha de XP cada.

## Alquimista — agora sobe sem Nether

| Chave | XP | Quando paga |
|---|---|---|
| `fungo` | 50 | nether wart usado na mesa (continua a linha cara) |
| `pocao` | 25 | **toda fornada que a mesa termina** (3 poções, qualquer ingrediente) |
| `bruxa` | 15 | matar uma bruxa (glowstone, redstone, açúcar, eye, pólvora) |
| `ingrediente` | 5 | glowstone, redstone, pólvora, dragon's breath, eye fermentado, pé de coelho, melão reluzente, eye de aranha, baiacu, magma cream, blaze powder, cenoura dourada, casco de tartaruga, membrana |
| `cana` | **2** | açúcar usado na mesa (o dono pediu 2: cana é renovável por pilha) |

O caminho de quem nunca foi ao Nether: coletar cana, ferver, encher garrafas e
usar a mesa. Cada fornada paga 27 (25 + 2). A bruxa no Overworld paga 15 e ainda
larga ingrediente. As habilidades de brew continuam valendo — a mesa agora tem o
que ferver.

**Por que pagar a fornada e não a poção:** a mesa só inicia com ingrediente
válido, e o trabalho é o mesmo com ou sem Nether (3 garrafas, combustível, 20 s).
Sem essa linha, o servidor sem Nether só tinha um jeito de subir: a cana.

## Pastor — quatro linhas

| Chave | XP | Quando paga |
|---|---|---|
| `la` | **6** | tosquiar ovelha |
| `cria` | 12 | reproduzir animal (o criador é jogador, não dispenser) |
| `leite` | 4 | ordenhar vaca/mooshroom com balde, mão principal |
| `ovo` | 2 | pegar no chão um ovo posto por galinha (ovo derrubado por jogador não conta) |

## Florista — três linhas

| Chave | XP | Quando paga |
|---|---|---|
| `flor` | **6** | quebrar flor (inclui planta alta, cacto-flor, spore blossom) |
| `mel` | 6 | colher colmeia/colmeia silvestre **cheia** com garrafa ou tesoura |
| `cogumelo` | 3 | cogumelo pequeno, bloco de cogumelo gigante e caule (bloco colocado não paga) |

## Habilidades ajustadas (o card mostra o número novo)

| Profissão | Nível | Habilidade | Antes | Agora |
|---|---|---|---|---|
| Pastor | 10 | Lã Extra | 15% | **25%** de lã extra |
| Pastor | 15 | Tosa Dupla | 25% | **40%** de dobrar a lã |
| Florista | 10 | Buquê | 15% | **30%** de flor extra |
| Florista | 15 | Ímã Floral | +50% | **o dobro** do alcance de coleta (~3,5 blocos) |

## Por que não vira farm

- Bloco colocado não paga (guarda que já existia): cogumelo e muda não são farm.
- Ovo só paga quando **não tem dono** — derrubar a própria pilha e pegar de volta
  não rende nada.
- Mel exige colmeia cheia: o tempo da abelha é o cooldown, e dispensers não
  disparam o evento.
- Leite só na mão principal (o evento dispara duas vezes, uma por mão).
- Reprodução exige jogador como criador; dispenser alimentando dois bichos não paga.
- Tudo continua valendo **só em survival** (`earning`) e só para a profissão
  principal do jogador; admin com `/ndsa profissao darxp` não é afetado.

## Admin

As taxas continuam ajustáveis sem compilar:

```
/ndsa profissao xp alquimista             # lista as chaves e o valor atual
/ndsa profissao xp pastor               # idem
/ndsa profissao xp florista mel 3       # nerfa uma linha
/ndsa profissao xp reset                # tudo ao padrão
```

As chaves são congeladas: um override salvo antes continua valendo (as chaves
antigas `fungo` e `cana` não mudaram de nome). O padrão de `cana` caiu de 5 para
2 — quem tinha override explícito mantém o valor do override.
