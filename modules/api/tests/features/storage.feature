Feature: Baú virtual e prateleira de venda

  O baú virtual é o armário pessoal de cada jogador: 36 slots, só dele, aberto
  de qualquer lugar. É o único lugar do servidor onde um item pode ficar sem
  estar na mochila — então toda regra aqui existe para uma coisa só: NENHUM
  ITEM PODE SUMIR.

  ## Como isso é garantido

  - Depositar: o Postgres grava a linha PRIMEIRO, e só depois o plugin tira o
    item da mão (`take_held`). Se a linha não gravar, a mão não é tocada.
  - Retirar: a linha é MARCADA como removida (não apagada) e o payload volta na
    resposta. Se a mochila não couber, o plugin devolve pelo id, e a linha volta
    a valer. Uma retirada repetida não devolve o item duas vezes.
  - Não existe "salvar o baú inteiro": cada movimento é uma transação de UM
    item. Um erro no meio não pode apagar os outros 35 slots.
  - O baú de um jogador não aparece, não conta e não é tocado por outro.

  A prateleira de venda usa o MESMO mecanismo, com um andar a mais: o baú de
  venda agrupa as pilhas iguais e grava as linhas da prateleira na MESMA
  transação; o preço é escolhido na tela de preço e respondido no prompt; e
  anunciar move a linha para `shop_listings` na MESMA transação, então não
  existe um instante em que o item não esteja em custódia.

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------- depositar

  Scenario: depositar um item guarda no baú
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then a resposta é ok
    And o baú de "Alex" tem 64 unidades de "diamond"
    And a resposta manda tirar o item da mão

  Scenario: depositar duas pilhas do mesmo item ocupa dois slots
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    And o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then a resposta é ok
    And o baú de "Alex" tem 128 unidades de "diamond"
    And o baú de "Alex" usa 2 slots

  Scenario: itens diferentes ficam em slots diferentes
    Given o jogador "Alex" tem 1 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "1" unidades de "diamond" no baú
    And o jogador "Alex" deposita as "3" unidades de "gunpowder" no baú
    Then o baú de "Alex" tem 1 unidades de "diamond"
    And o baú de "Alex" tem 3 unidades de "gunpowder"
    And o baú de "Alex" usa 2 slots

  Scenario: o payload volta byte a byte
    Given o jogador "Alex" tem 1 unidades de "diamond_sword" na mochila
    When o jogador "Alex" deposita as "1" unidades de "diamond_sword" no baú
    Then o payload guardado no baú de "Alex" é igual ao enviado

  # ------------------------------------------------------------- retirar

  Scenario: retirar devolve o item e libera o slot
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    Then a resposta é ok
    And a resposta entrega o item "diamond" com 64 unidades
    And o baú de "Alex" está vazio

  Scenario: retirar de um slot vazio é recusado
    When o jogador "Alex" tenta retirar o slot "0" do baú
    Then a resposta não é ok
    And a mensagem menciona "vazio"

  Scenario: retirar não duplica o item
    Given o jogador "Alex" guardou 10 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    And o jogador "Alex" tenta retirar o slot "0" do baú
    Then a resposta não é ok
    And o baú de "Alex" está vazio

  # A retirada acontece na API e a ENTREGA acontece no plugin, que é o único
  # que sabe se a mochila tem espaço. Se a entrega falhar, o slot volta a
  # valer — pelo id da retirada, nunca por "o último slot".

  Scenario: a retirada cuja entrega falhou volta para o baú
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    And a entrega do item falha e o slot é restaurado
    Then a resposta é ok
    And o baú de "Alex" tem 64 unidades de "diamond"

  Scenario: restaurar uma retirada que não aconteceu não duplica nada
    When o jogador "Alex" restaura uma retirada que não existe
    Then a resposta não é ok

  Scenario: a retirada devolve o id que pode ser restaurado
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    Then a resposta é ok
    And a resposta traz o id da retirada

  Scenario: uma retirada já entregue não pode ser restaurada de novo
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    And o jogador "Alex" restaura a última retirada
    And o jogador "Alex" restaura a última retirada de novo
    Then o baú de "Alex" tem 64 unidades de "diamond"

  # O PIOR caso do restore: a retirada liberou o slot, outro depósito tomou o
  # mesmo slot, e SÓ ENTÃO o plugin descobre que a entrega falhou e pede o
  # restore. A linha original precisa voltar — e não pode voltar para o slot que
  # agora é de outro item, nem ser recusada por um índice único. Recusar aqui é
  # perder o item: ele saiu da custódia, a mochila não aceitou, e o banco não
  # deixa voltar.

  Scenario: a retirada volta mesmo depois de outro depósito tomar o slot
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    And o jogador "Alex" guardou 32 unidades de "emerald" no baú
    And a entrega do item falha e o slot é restaurado
    Then a resposta é ok
    And o baú de "Alex" tem 64 unidades de "diamond"
    And o baú de "Alex" tem 32 unidades de "emerald"
    And o baú de "Alex" usa 2 slots

  # E se o baú estiver LOTADO quando a entrega falha? A linha continua no banco,
  # marcada como removida — nada é apagado — e a resposta diz o que fazer. Perder
  # o item é a única coisa proibida; o slot não.

  Scenario: restaurar num baú lotado é recusado e a linha continua guardada
    Given o baú de "Alex" está quase cheio com "diamond", com um slot livre
    When o jogador "Alex" retira o slot "0" do baú
    And o jogador "Alex" guardou 32 unidades de "emerald" no baú
    And o jogador "Alex" guardou 32 unidades de "emerald" no baú
    And a entrega do item falha e o slot é restaurado
    Then a resposta não é ok
    And a mensagem menciona "cheio"
    And a linha da retirada continua guardada

  Scenario: o item restaurado volta para o primeiro slot livre
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" retira o slot "0" do baú
    And o jogador "Alex" guardou 32 unidades de "emerald" no baú
    And a entrega do item falha e o slot é restaurado
    Then o baú de "Alex" usa 2 slots
    And o baú de "Alex" não tem dois itens no slot "0"

  # O depósito grava a linha PRIMEIRO, e o plugin tira a pilha DEPOIS. Se a
  # pilha já não estiver inteira na mochila (jogou no chão, guardou em outro
  # lugar, morreu no meio do caminho), o baú ficaria com unidades que o jogador
  # nunca entregou — item do nada. Reportar o que realmente saiu é o conserto.

  Scenario: o depósito devolve o id da linha que pode ser corrigida
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then a resposta é ok
    And a resposta traz o id da retirada

  Scenario: o depósito na prateleira guarda as linhas sem pedir texto no chat
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    Then a resposta é ok
    And a mensagem menciona "Itens guardados"
    And a resposta não pede texto no chat
    And o menu aberto é a tela "shop_shelf"
    And a prateleira de "Alex" tem 64 unidades de "diamond"

  Scenario: o depósito cujo item não saiu da mão é cancelado
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    And a saída do depósito falha e saíram 0 unidades
    Then a resposta é ok
    And o baú de "Alex" está vazio

  Scenario: o depósito que só tirou parte da mochila fica com o que saiu
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    And a saída do depósito falha e saíram 40 unidades
    Then a resposta é ok
    And o baú de "Alex" tem 40 unidades de "diamond"
    And o baú de "Alex" usa 1 slots

  Scenario: o depósito na prateleira que só tirou parte fica com o que saiu
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And a saída do depósito da prateleira falha e saíram 10 unidades
    Then a resposta é ok
    And a prateleira de "Alex" tem 10 unidades de "diamond"

  Scenario: reportar mais unidades do que o depósito tem não infla nada
    Given o jogador "Alex" tem 4 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "4" unidades de "diamond" no baú
    And a saída do depósito falha e saíram 64 unidades
    Then a resposta não é ok
    And o baú de "Alex" tem 4 unidades de "diamond"

  Scenario: ninguém cancela o depósito de outro jogador
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    And o jogador "Bia" reporta que saíram 0 unidades do depósito de "Alex"
    Then a resposta não é ok
    And o baú de "Alex" tem 64 unidades de "diamond"

  # ------------------------------------------------ o baú é de cada um

  Scenario: o baú de um jogador não aparece no de outro
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" abre o menu "storage"
    Then o menu aberto tem o item "diamond"
    And o baú de "Bia" está vazio

  Scenario: abrir o baú vazio mostra um aviso, não um buraco
    When o jogador "Alex" abre o menu "storage"
    Then a resposta é 200
    And o menu aberto tem o item "Baú vazio"

  # --------------------------------------------------------------- limites

  Scenario: depositar mais que uma pilha é recusado
    Given o jogador "Alex" tem 100 unidades de "diamond" na mochila
    When o jogador "Alex" tenta depositar as "65" unidades de "diamond" no baú
    Then a resposta não é ok
    And o baú de "Alex" está vazio

  Scenario: depositar item sem payload é recusado
    When o jogador "Alex" tenta depositar um item sem payload no baú
    Then a resposta não é ok
    And o baú de "Alex" está vazio

  Scenario: depositar zero unidades é recusado
    Given o jogador "Alex" tem 1 unidades de "diamond" na mochila
    When o jogador "Alex" tenta depositar as "0" unidades de "diamond" no baú
    Then a resposta não é ok
    And o baú de "Alex" está vazio

  Scenario: um baú cheio recusa o deposito inteiro, sem comer o item
    Given o baú de "Alex" está cheio com "diamond"
    When o jogador "Alex" tenta depositar as "1" unidades de "gunpowder" no baú
    Then a resposta não é ok
    And a mensagem menciona "cheio"
    And o baú de "Alex" usa 36 slots

  # Um slot guarda UMA pilha, e um depósito ocupa um slot inteiro. Quando não há
  # slot livre, um depósito de 64 é recusado por inteiro em vez de ser partido
  # entre o último slot pela metade e o resto em lugar nenhum.

  Scenario: deposito sem slot livre é recusado por inteiro
    Given o baú de "Alex" está cheio com "diamond" e só um slot com 63 unidades
    When o jogador "Alex" tenta depositar as "64" unidades de "diamond" no baú
    Then a resposta não é ok
    And o baú de "Alex" usa 36 slots
    And o baú de "Alex" tem 2303 unidades de "diamond"

  Scenario: slot fora da faixa é recusado
    When o jogador "Alex" tenta retirar o slot "36" do baú
    Then a resposta não é ok

  Scenario: slot negativo é recusado
    When o jogador "Alex" tenta retirar o slot "-1" do baú
    Then a resposta não é ok

  # ------------------------------------------------- prateleira de venda

  Scenario: pôr o item na prateleira pelo baú de venda não manda tirar o item da mão
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" põe o item da mão na prateleira
    Then a resposta é ok
    And a resposta não pede texto no chat
    And a resposta não manda tirar o item da mão
    And o menu aberto é a tela "shop_shelf"
    And a prateleira de "Alex" tem 64 unidades de "diamond"

  Scenario: depositar na prateleira não põe nada no baú
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    Then a resposta é ok
    And a prateleira de "Alex" tem 64 unidades de "diamond"
    And o baú de "Alex" está vazio

  Scenario: o baú e a prateleira são independentes
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" deposita as "3" unidades de "gunpowder" na prateleira
    Then o baú de "Alex" tem 64 unidades de "diamond"
    And a prateleira de "Alex" tem 3 unidades de "gunpowder"

  # O preço não é digitado num teclado dentro do menu: a tela de preço escolhe
  # POR UNIDADE ou LOTE INTEIRO e o clique abre uma pergunta no chat/Bigorna.
  # O número viaja na resposta do prompt, sem estado meio digitado guardado em
  # lugar nenhum.

  Scenario: clicar num item sem preço abre a tela de preço
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    Then a resposta é ok
    And o menu aberto é a tela "shop_price"
    And o menu aberto tem o item "Por unidade"
    And o menu aberto tem o item "Lote inteiro (atacado)"
    And o menu aberto não tem o item "1"
    And o jogador "Alex" tem 0 anúncios

  Scenario: escolher o modo e responder o preço no prompt grava o preço
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    Then a resposta é ok
    And a mensagem menciona "Preço definido"
    And a prateleira de "Alex" tem preço "5" no slot "0"
    And o menu aberto é a loja de "Alex"

  Scenario: confirmar sem digitar nada é recusado e o item fica na prateleira
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" confirma o preço sem digitar nada
    Then a resposta não é ok
    And a mensagem menciona "preço"
    And a prateleira de "Alex" tem 64 unidades de "diamond"
    And o jogador "Alex" tem 0 anúncios

  Scenario: anunciar move o item da prateleira para a loja
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    And o jogador "Alex" anuncia o slot "0" da prateleira
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio
    And o anúncio de "Alex" tem 64 unidades
    And a prateleira de "Alex" está vazia

  Scenario: anunciar é uma transação só — não sobra item nem anúncio pela metade
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    And o jogador "Alex" anuncia o último item da prateleira
    And o jogador "Alex" anuncia o último item da prateleira de novo
    Then a resposta não é ok
    And o jogador "Alex" tem 1 anúncio
    And a prateleira de "Alex" está vazia

  Scenario: preço zero não é aceito na prateleira
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" tenta definir o preço do slot "0" da prateleira em "0"
    Then a resposta não é ok
    And a prateleira de "Alex" tem 64 unidades de "diamond"

  Scenario: preço acima do teto não é aceito na prateleira
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" tenta definir o preço do slot "0" da prateleira em "1000000001"
    Then a resposta não é ok

  Scenario: a prateleira de outra pessoa não é tocada
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Bia" tenta definir o preço do slot "0" da prateleira de "Alex" em "5"
    Then a resposta não é ok
    And a prateleira de "Alex" tem 64 unidades de "diamond"

  Scenario: tirar um item da prateleira devolve para a mochila
    Given o jogador "Alex" tem 64 unidades de "DIAMOND" na mochila
    When o jogador "Alex" deposita as "64" unidades de "DIAMOND" na prateleira
    And o jogador "Alex" tira o item do slot "0" da prateleira
    Then a resposta é ok
    And a prateleira de "Alex" está vazia
    And a resposta entrega o item "DIAMOND" com 64 unidades
    And a resposta traz o id da prateleira

  Scenario: a prateleira mostra o item e o preço
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    And o jogador "Alex" abre o menu "shop_shelf"
    Then a resposta é 200
    And o menu aberto tem o item "diamond"
    And o lore do item "diamond" menciona "5 NDSC"

  Scenario: a tela de preço tem Voltar, Guia, Tirar da prateleira e Fechar
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    Then o menu aberto tem o item "Voltar"
    And o item chamado "Voltar" tem os padrões "rhombus:white,half_vertical_right:black,border:black"
    And o menu aberto tem o item "Como funciona"
    And o menu aberto tem o item "Tirar da prateleira"
    And o menu aberto tem o item "Fechar"
    And o item chamado "Fechar" tem os padrões "cross:red,border:black"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: na tela de preço, Voltar leva à prateleira
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" clica no slot "0" da prateleira
    And o jogador "Alex" clica no item "Voltar"
    Then o menu aberto é a tela "shop_shelf"

  Scenario: a prateleira tem Voltar, Guia e Fechar
    When o jogador "Alex" abre o menu "shop_shelf"
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Como funciona"
    And o menu aberto tem o item "Fechar"
    And o menu aberto não tem dois itens no mesmo slot

  Scenario: comprar um anúncio unitário pergunta a quantidade no chat
    Given o jogador "Alex" tem 100 NDSCoins
    And o jogador "Bia" anunciou 5 unidades de "gunpowder" a 10 NDSCoins cada
    When o jogador "Alex" abre a loja de "Bia"
    And o jogador "Alex" clica no item "gunpowder"
    Then a resposta é ok
    And a resposta não abre menu
    And a resposta pede a pergunta que começa com "shop_buy:"
    When o jogador "Alex" responde "2" na pergunta que começa com "shop_buy:"
    Then a resposta é ok
    And a carteira de "Alex" tem 80 NDSCoins
    And o anúncio de "Bia" tem 3 unidades

  # ------------------------------------------------------------- navegação

  Scenario: o baú tem Voltar, Guia e Fechar
    When o jogador "Alex" abre o menu "storage"
    Then o menu aberto tem o item "Voltar"
    And o menu aberto tem o item "Como funciona"
    And o menu aberto tem o item "Fechar"

  Scenario: no baú, Voltar leva ao menu principal
    When o jogador "Alex" abre o menu "storage"
    And o jogador "Alex" clica no item "Voltar"
    Then a resposta é ok
    And o menu aberto é "nds"

  # Um livro só abre com a INVENTORY DO MENU FECHADA. No Java, `openBook` com um
  # inventário aberto é engolido pelo cliente (o livro fica atrás da tela); no
  # Bedrock/Geyser, a tela do container tem precedência e o livro não aparece.
  # A resposta precisa fechar antes de nomear o guia — é o plugin que abre, mas
  # quem manda fechar é a API, como em toda outra navegação.
  Scenario: o guia do baú abre o livro no plugin
    When o jogador "Alex" abre o menu "storage"
    And o jogador "Alex" clica no item "Como funciona"
    Then a resposta é ok
    And a resposta manda abrir o guia
    And a resposta fecha o menu

  Scenario: o guia da prateleira também fecha o menu antes de abrir
    When o jogador "Alex" abre o menu "shop_shelf"
    And o jogador "Alex" clica no item "Como funciona"
    Then a resposta é ok
    And a resposta manda abrir o guia
    And a resposta fecha o menu

  Scenario: o menu principal abre o baú e as profissões no lugar das sugestões
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Baú virtual"
    And o menu aberto tem o item "Profissões"
    And o menu aberto não tem o item "Sugestões"

  # ------------------------------------------------------------- baú nativo (sync e anti-dupe)

  Scenario: obter o conteúdo do baú nativo retorna a versão e slots
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" consulta os itens do baú nativo
    Then a resposta de itens do baú é 200
    And a versão do baú é 1
    And o baú nativo tem o item "diamond" com 64 unidades no slot 0

  Scenario: sincronizar o baú nativo atualiza slots atomicamente e avança a versão
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" sincroniza o baú nativo da versão 1 com os itens:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 5    | diamond  | Diamante | 10  |
    Then o status do sync é 200
    And a versão do baú de "Alex" passa a ser 2
    And o baú de "Alex" tem 32 unidades de "emerald"
    And o baú de "Alex" tem 10 unidades de "diamond"
    And o baú de "Alex" não tem o item antigo no slot 0
    And o log de auditoria do baú de "Alex" tem 1 registro de "SYNC"

  Scenario: sincronizar com versão desatualizada é rejeitado para evitar duplicação
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" sincroniza o baú nativo da versão 1 com os itens:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
    And o jogador "Alex" tenta sincronizar o baú nativo da versão antiga 1 com os itens:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then o status do sync é 409
    And a resposta menciona "versão desatualizada"
    And o baú de "Alex" mantém 32 unidades de "emerald"
    And o baú de "Alex" não tem "diamond"
    And o log de auditoria do baú de "Alex" tem 1 registro de "SYNC_CONFLICT"

  Scenario: sincronizar slots inválidos ou duplicados faz rollback total
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" sincroniza o baú nativo da versão 1 com os itens inválidos:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 0    | gold     | Ouro     | 10  |
    Then o status do sync é 400
    And o baú de "Alex" mantém 64 unidades de "diamond"
    And a versão do baú de "Alex" continua 1

  # ------------------------------------------------- prateleira nativa (sync)

  Scenario: obter a prateleira nativa retorna a versão e os slots
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" consulta os itens da prateleira nativa
    Then a resposta de itens da prateleira é 200
    # O depósito sobe a versão: um baú nativo aberto antes do depósito não
    # pode salvar um snapshot velho por cima dele.
    And a versão da prateleira é 2
    And a prateleira nativa tem o item "diamond" com 64 unidades no slot 0

  Scenario: sincronizar a prateleira nativa substitui os slots e avança a versão
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" sincroniza a prateleira nativa da versão 2 com os itens:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 5    | diamond  | Diamante | 10  |
    Then o status do sync é 200
    And a versão da prateleira de "Alex" passa a ser 3
    And a prateleira de "Alex" tem 32 unidades de "emerald"
    And a prateleira de "Alex" tem 10 unidades de "diamond"
    And o log de auditoria do baú de "Alex" tem 1 registro de "SHELF_SYNC"

  Scenario: sincronizar a prateleira aceita lote agrupado acima de 64 e depois reduz ao retirar
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" sincroniza a prateleira nativa da versão 2 com os itens:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 128 |
    Then o status do sync é 200
    And a versão da prateleira de "Alex" passa a ser 3
    And a prateleira de "Alex" tem 128 unidades de "diamond"
    When o jogador "Alex" sincroniza a prateleira nativa da versão 3 com os itens:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then o status do sync é 200
    And a versão da prateleira de "Alex" passa a ser 4
    And a prateleira de "Alex" tem 64 unidades de "diamond"

  Scenario: sincronizar a prateleira preserva o preço do slot quando o item é o mesmo
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    And o jogador "Alex" sincroniza a prateleira nativa da versão 3 com os itens:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 32  |
    Then o status do sync é 200
    And a prateleira de "Alex" tem preço "5" no slot "0"

  Scenario: sincronizar a prateleira limpa o preço quando o item muda
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    And o jogador "Alex" sincroniza a prateleira nativa da versão 3 com os itens:
      | slot | material | name    | qty |
      | 0    | emerald  | Esmeralda| 32 |
    Then o status do sync é 200
    And a prateleira de "Alex" não tem preço no slot "0"

  Scenario: sincronizar a prateleira com versão desatualizada é rejeitado
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" sincroniza a prateleira nativa da versão 2 com os itens:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
    And o jogador "Alex" tenta sincronizar a prateleira nativa da versão antiga 2 com os itens:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then o status do sync é 409
    And a resposta menciona "versão desatualizada"
    And a prateleira de "Alex" mantém 32 unidades de "emerald"
    And o log de auditoria do baú de "Alex" tem 1 registro de "SHELF_SYNC_CONFLICT"

  Scenario: sincronizar slots inválidos da prateleira faz rollback total
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" sincroniza a prateleira nativa da versão 2 com os itens inválidos:
      | slot | material | name     | qty |
      | 0    | emerald  | Esmeralda| 32  |
      | 0    | gold     | Ouro     | 10  |
    Then o status do sync é 400
    And a prateleira de "Alex" mantém 64 unidades de "diamond"
    And a versão da prateleira de "Alex" continua 2

  # O fluxo novo de vender: a prateleira é um baú nativo (mover ali), e "Minha
  # loja" é onde o item aparece, recebe preço e vira anúncio.
  Scenario: minha loja mostra a prateleira, precifica e anuncia
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" na prateleira
    And o jogador "Alex" abre a loja de "Alex"
    Then o menu aberto tem o item "diamond"
    And o lore do item "diamond" menciona "Sem preço"
    When o jogador "Alex" clica no item "diamond"
    Then o menu aberto é a tela "shop_price"
    And o jogador "Alex" define o preço do slot "0" da prateleira em "5"
    Then o menu aberto é a loja de "Alex"
    And o lore do item "diamond" menciona "5 NDSC"
    When o jogador "Alex" clica no item "diamond"
    Then a resposta é ok
    And o jogador "Alex" tem 1 anúncio
    And a prateleira de "Alex" está vazia
    And o menu aberto é a loja de "Alex"

  # O seed agora abre loja e baú DE VEZ: o fechamento de lançamento é coisa do
  # plugin (configmap `shop-enabled`), não do banco — um restart nunca mais
  # re-tranca os botões. A tabela continua virando tela; o plugin decide se
  # responde.
  Scenario: os botões do menu principal abrem as telas de vez
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Loja"
    Then o menu aberto é "nds_shop"
    And o menu aberto tem o item "Minha Loja"
    When o jogador "Alex" abre o menu "nds"
    And o jogador "Alex" clica no item "Baú virtual"
    Then o menu aberto é "storage"
