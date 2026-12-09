#language: pt
Funcionalidade: O item do menu mostra o que ele REALMENTE é

  Um livro encantado, uma poção com efeito e um item renomeado não são
  "material + quantidade": o que os distingue vive no NBT, dentro do payload que
  o plugin serializou. Quando o menu desenha só o material, o jogador olha uma
  prateleira com dois livros idênticos — um Afiação V, outro Inquebrável III — e
  não tem como escolher.

  ## A regra

  O render de um slot que representa um ITEM DE JOGADOR carrega `item_data`: os
  mesmos bytes opacos que o anúncio guarda. O plugin decodifica esse payload e
  desenha o ItemStack de verdade, então o tooltip do cliente (encantamento,
  efeito de poção, durabilidade, nome) aparece ao passar o mouse — igual ao
  inventário.

  O `material` continua no render: é o que a API usa para decidir ícone e o que
  um plugin antigo desenha quando não entende o payload. Nenhum campo novo é
  obrigatório, e um slot de controle (botão, vidro) simplesmente não manda
  `item_data`.

  Background:
    Dado um servidor de teste com o seed aplicado

  # ------------------------------------------------------- prateleira

  Cenário: o item na prateleira leva o payload do que o jogador depositou
    Dado o jogador "Alex" tem 1 unidades de "enchanted_book" na mochila
    Quando o jogador "Alex" põe o item da mão na prateleira
    Então a resposta é ok
    E o item de prateleira traz o payload do item depositado

  Cenário: o anúncio publicado repete o payload da prateleira
    Dado o jogador "Alex" tem 1 unidades de "potion" na mochila
    Quando o jogador "Alex" põe o item da mão na prateleira
    E o jogador "Alex" define o preço do slot "0" da prateleira em "10"
    E o jogador "Alex" anuncia o último item da prateleira
    Então o anúncio de "Alex" traz o payload do item depositado

  # ------------------------------------------------------------ baú

  Cenário: o baú desenha o item guardado com o payload
    Dado o jogador "Alex" tem 1 unidades de "splash_potion" na mochila
    Quando o jogador "Alex" deposita as "1" unidades de "splash_potion" no baú
    Então o item do baú de "Alex" traz o payload guardado

  # -------------------------------------------------------- loja do vendedor

  Cenário: a loja mostra o anúncio como o item é, não como o material
    Dado o jogador "Alex" tem 1 unidades de "enchanted_book" na mochila
    Quando o jogador "Alex" anuncia o item da mão por "50"
    E o jogador "Bea" abre a loja de "Alex"
    Então o anúncio desenhado para "Bea" traz o payload do item depositado

  # --------------------------------------------------------- controles

  Cenário: um botão do menu não carrega payload nenhum
    Quando o jogador "Alex" abre o menu "shop"
    Então o item "Voltar" não traz payload

  Cenário: a compra continua entregando o payload do anúncio
    Dado o jogador "Alex" tem 1 unidades de "potion" na mochila
    Quando o jogador "Alex" anuncia o item da mão por "50"
    E o jogador "Bea" tem 100 NDSCoins
    E o jogador "Bea" compra 1 unidades de "potion" de "Alex"
    Então a resposta entrega o item "potion" com 1 unidades
