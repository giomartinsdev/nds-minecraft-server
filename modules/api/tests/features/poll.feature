Feature: Enquete por tópico
  Cada enquete tem opções e votos próprios. O DONO (quem criou) gerencia tudo
  dentro da própria enquete: adiciona opções, esconde a contagem e estende o
  prazo. Um voto por jogador POR enquete, trocável — trocar de ideia é clicar
  em outra opção; não existe botão de "remover voto". A contagem é derivada de
  `poll_votes` a cada leitura — não existe coluna de contador, então trocar o
  voto se corrige sozinho.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: a enquete vazia abre sem quebrar
    When o jogador "Alex" abre o menu "poll:mayor"
    Then a resposta é 200
    And o menu aberto tem o título "&e&lEnquete &8› &e&lEnquetes"
    And o lore do item "Enquete" menciona "Melhor mob do servidor"

  Scenario: o dono vê os controles dentro da enquete
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o menu aberto tem o item "Adicionar opção"
    And o menu aberto tem o item "Contagem visível"
    And o menu aberto tem o item "Prazo: +1 dia"
    And o menu aberto tem o item "Prazo: +7 dias"
    And o menu aberto tem o item "Apagar enquete"

  Scenario: quem não é o dono não vê os controles
    When o jogador "Bia" abre o menu "poll:mayor"
    Then a resposta é 200
    And o menu aberto não tem o controle de dono

  Scenario: o admin age como dono em qualquer enquete
    When o admin "PedroDkk" abre o menu "poll:mayor"
    Then o menu aberto tem o item "Adicionar opção"

  Scenario: qualquer jogador pode votar
    Given a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Bia" abre o menu "poll:mayor"
    And o jogador "Bia" clica na opção "Zumbi"
    Then a resposta é ok
    And a resposta toca o som "entity.arrow.hit_player"
    And a mensagem menciona "registrado"
    And a opção de "Zumbi" tem 1 voto
    And a opção de "Zumbi" está brilhando

  Scenario: votar duas vezes na mesma opção não conta duas vezes
    Given a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Bia" vota em "Zumbi"
    And o jogador "Bia" vota em "Zumbi"
    Then a resposta é ok
    And a mensagem menciona "já"
    And a opção de "Zumbi" tem 1 voto
    And a tabela de votos tem 1 linha de "Bia"

  Scenario: trocar o voto move o voto de opção
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    When o jogador "Bia" vota em "Zumbi"
    And o jogador "Bia" vota em "Esqueleto"
    Then a opção de "Zumbi" tem 0 votos
    And a opção de "Zumbi" não está brilhando
    And a opção de "Esqueleto" tem 1 voto
    And a opção de "Esqueleto" está brilhando
    And a tabela de votos tem 1 linha de "Bia"

  Scenario: o mais votado aparece primeiro
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    When o jogador "Bia" vota em "Esqueleto"
    Then "Esqueleto" aparece antes de "Zumbi"

  Scenario: opção repetida não entra duas vezes
    Given a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Adicionar opção"
    Then a resposta fecha o menu
    When o jogador "Alex" digita "Zumbi" na pergunta "poll_option"
    Then a resposta é ok
    And a mensagem menciona "já existia"
    And o menu aberto tem só uma opção de "Zumbi"

  Scenario: o dono adiciona uma opção pelo prompt do chat
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Adicionar opção"
    Then a resposta pede um texto no chat
    When o jogador "Alex" digita "Creeper" na pergunta "poll_option"
    Then a resposta é ok
    And a mensagem menciona "adicionada"
    And o menu aberto tem a opção de "Creeper"
    And a opção de "Creeper" tem 0 votos

  Scenario: opção longa demais é recusada
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Adicionar opção"
    And o jogador "Alex" digita "uma opção que passa do limite de trinta e dois caracteres" na pergunta "poll_option"
    Then a resposta não é ok
    And a mensagem menciona "longa demais"
    And a lista de enquetes tem 1 enquete

  Scenario: quem não é o dono não adiciona opção
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Adicionar opção"
    When o jogador "Bia" tenta clicar na chave "poll.add" do menu "poll:mayor"
    Then a resposta não é ok
    And a mensagem menciona "dono"

  Scenario: o dono esconde a contagem e os números somem
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    And o jogador "Bia" vota em "Esqueleto"
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Contagem visível"
    Then a resposta é ok
    And a mensagem menciona "escondida"
    And o resultado da enquete "mayor" está escondido no banco
    When o jogador "Bia" abre o menu "poll:mayor"
    Then a opção de "Zumbi" não mostra a contagem
    And a opção de "Esqueleto" não mostra a contagem

  Scenario: com suspense ligado o voto continua funcionando
    Given a enquete "mayor" está com os resultados escondidos
    And a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Bia" abre o menu "poll:mayor"
    And o jogador "Bia" clica na opção "Zumbi"
    Then a resposta é ok
    And a opção de "Zumbi" não mostra a contagem
    And a tabela de votos tem 1 linha de "Bia"

  Scenario: com suspense ligado a ordem não entrega o resultado
    Given a enquete "mayor" está com os resultados escondidos
    And a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    When o jogador "Bia" vota em "Esqueleto"
    Then "Zumbi" aparece antes de "Esqueleto"

  Scenario: o dono mostra a contagem de novo
    Given a enquete "mayor" está com os resultados escondidos
    And a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Contagem escondida"
    Then a resposta é ok
    And a mensagem menciona "visível"
    And o resultado da enquete "mayor" está visível no banco

  Scenario: estender soma prazo, não substitui
    Given a enquete "mayor" termina em 2 horas
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Prazo: +1 dia"
    Then a resposta é ok
    And a mensagem menciona "estendido"
    And o prazo da enquete "mayor" termina depois de 2 horas

  Scenario: estender uma enquete sem prazo define o prazo
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Prazo: +7 dias"
    Then a resposta é ok
    And o prazo da enquete "mayor" termina depois de 167 horas

  Scenario: depois do fim o voto é recusado
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" já terminou
    When o jogador "Bia" abre o menu "poll:mayor"
    And o jogador "Bia" clica na opção "Zumbi"
    Then a resposta não é ok
    And a mensagem menciona "encerrada"
    And a tabela de votos tem 0 linha de "Bia"

  Scenario: encerrada, a contagem fica pública
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" está com os resultados escondidos
    And a enquete "mayor" já terminou
    When o jogador "Bia" abre o menu "poll:mayor"
    Then a opção de "Zumbi" tem 0 votos

  Scenario: estender uma enquete encerrada a reabre
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" já terminou
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Prazo: +1 dia"
    Then a resposta é ok
    And a mensagem menciona "reaberta"
    When o jogador "Bia" abre o menu "poll:mayor"
    And o jogador "Bia" clica na opção "Zumbi"
    Then a resposta é ok
    And a opção de "Zumbi" tem 1 voto

  Scenario: enquetes diferentes não compartilham opções nem votos
    Given a enquete "mayor" tem a opção "Zumbi"
    And uma enquete "building" chamada "Melhor bloco do servidor"
    And a enquete "building" tem a opção "Zumbi"
    When o jogador "Bia" vota em "Zumbi"
    Then a opção de "Zumbi" tem 1 voto
    When o jogador "Bia" abre o menu "poll:building"
    Then a opção de "Zumbi" tem 0 votos

  Scenario: opção que não existe é recusada
    Given um menu "quebrado" com o item do slot 0 votando na opção 999
    When o jogador "Alex" abre o menu "quebrado"
    And o jogador "Alex" clica no slot 0
    Then a resposta não é ok
    And a mensagem menciona "não existe"

  Scenario: qualquer jogador cria a própria enquete
    When o jogador "Bia" abre o menu "polls"
    And o jogador "Bia" clica no item "Criar enquete"
    Then a resposta pede um texto no chat
    When o jogador "Bia" digita "Melhor comida do servidor" na pergunta "poll_title"
    Then a resposta é ok
    And a mensagem menciona "criada"
    And o menu aberto é "poll:melhor-comida-do-servidor"
    And o menu aberto tem o item "Adicionar opção"

  Scenario: responder "cancelar" não cria nada
    When o jogador "Bia" abre o menu "polls"
    And o jogador "Bia" clica no item "Criar enquete"
    And o jogador "Bia" digita "cancelar" na pergunta "poll_title"
    Then a resposta é ok
    And a mensagem menciona "Nada foi criado"
    And a lista de enquetes tem 1 enquete

  Scenario: nome longo demais é recusado
    When o jogador "Bia" abre o menu "polls"
    And o jogador "Bia" clica no item "Criar enquete"
    And o jogador "Bia" digita "um nome de enquete que definitivamente passa do limite de quarenta e oito caracteres permitidos" na pergunta "poll_title"
    Then a resposta não é ok
    And a mensagem menciona "longo demais"
    And a lista de enquetes tem 1 enquete

  Scenario: passar o mouse na opção mostra quem votou
    Given a enquete "mayor" tem a opção "Zumbi"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    And "Caio" já votou na opção "Zumbi" da enquete "mayor"
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o lore do item "Zumbi" menciona "Bia"
    And o lore do item "Zumbi" menciona "Caio"

  Scenario: opção sem voto nenhum diz que ninguém votou
    Given a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o lore do item "Zumbi" menciona "Ninguém votou"

  Scenario: com suspense ligado o lore não entrega quem votou
    Given a enquete "mayor" está com os resultados escondidos
    And a enquete "mayor" tem a opção "Zumbi"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o lore do item "Zumbi" não menciona "Bia"
    And o lore do item "Zumbi" não menciona "Quem votou"

  Scenario: encerrada, o lore mostra quem votou mesmo com suspense
    Given a enquete "mayor" está com os resultados escondidos
    And a enquete "mayor" tem a opção "Zumbi"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    And a enquete "mayor" já terminou
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o lore do item "Zumbi" menciona "Bia"

  Scenario: muita gente votando não estoura o lore
    Given a enquete "mayor" tem a opção "Zumbi"
    And 12 jogadores já votaram na opção "Zumbi" da enquete "mayor"
    When o jogador "Alex" abre o menu "poll:mayor"
    Then o lore do item "Zumbi" menciona "Votante01"
    And o lore do item "Zumbi" menciona "e mais 2"
    And o lore do item "Zumbi" não menciona "Votante12"

  Scenario: o dono apaga a enquete e os votos vão junto
    Given a enquete "mayor" tem a opção "Zumbi"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Apagar enquete"
    Then a resposta pede um texto no chat
    And a pergunta espera o texto "confirmar"
    When o jogador "Alex" digita "confirmar" na pergunta "poll_delete"
    Then a resposta é ok
    And a mensagem menciona "apagada"
    And a lista de enquetes tem 0 enquetes
    And a tabela de votos tem 0 linha de "Bia"

  Scenario: palavra diferente de confirmar cancela a exclusão
    Given a enquete "mayor" tem a opção "Zumbi"
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Apagar enquete"
    And o jogador "Alex" digita "talvez" na pergunta "poll_delete"
    Then a resposta é ok
    And a mensagem menciona "Cancelado"
    And a lista de enquetes tem 1 enquete
    And o menu aberto tem a opção de "Zumbi"

  Scenario: quem não é o dono não apaga
    When o jogador "Bia" tenta clicar na chave "poll.delete" do menu "poll:mayor"
    Then a resposta não é ok
    And a mensagem menciona "dono"
    And a lista de enquetes tem 1 enquete

  Scenario: o admin apaga qualquer enquete
    Given a enquete "mayor" tem a opção "Zumbi"
    When o admin "PedroDkk" abre o menu "poll:mayor"
    And o admin "PedroDkk" clica no item "Apagar enquete"
    And o jogador "PedroDkk" digita "confirmar" na pergunta "poll_delete"
    Then a resposta é ok
    And a lista de enquetes tem 0 enquetes

  Scenario: apagar uma enquete encerrada tira o anúncio pendente
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" já terminou
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Apagar enquete"
    And o jogador "Alex" digita "confirmar" na pergunta "poll_delete"
    Then a resposta é ok
    When o plugin busca os anúncios pendentes
    Then a fila de anúncios está vazia

  Scenario: apagar duas vezes diz que não existe mais
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Apagar enquete"
    And o jogador "Alex" digita "confirmar" na pergunta "poll_delete"
    Then a resposta é ok
    When o jogador "Alex" tenta clicar na chave "poll.delete" do menu "poll:mayor"
    Then a resposta não é ok
    And a mensagem menciona "não existe"

  Scenario: abrir uma enquete já apagada não quebra
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Apagar enquete"
    And o jogador "Alex" digita "confirmar" na pergunta "poll_delete"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "poll:mayor"
    Then a resposta é 200

  # O formulário é o desenho do botão que abre um prompt de texto (bigorna).
  Scenario: o botão de criar enquete usa o formulário do pack
    When o jogador "Alex" abre o menu "polls"
    Then o item chamado "Criar enquete" usa o modelo "icons/formulario"
    And o modelo "icons/formulario" existe no resource pack
