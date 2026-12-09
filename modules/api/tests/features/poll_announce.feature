Feature: Anúncio do fim da enquete

  Uma enquete encerra em silêncio: o relógio passa de `ends_at`, a contagem vira
  pública, e só o dono descobre. Os votantes — que são a razão da enquete
  existir — nunca ficam sabendo do resultado, e o servidor inteiro perde o único
  evento coletivo que tem.

  O anúncio é o broadcast no chat, feito pelo plugin (só ele tem plateia). A API
  entrega a LINHA e guarda `announced_at`: o mesmo fim é anunciado uma vez só,
  mesmo com o plugin reiniciando no meio do caminho.

  O aviso na caixa de entrada é diferente do broadcast: o broadcast é para todos,
  o aviso é para quem votou. Ele continua sendo derivado do relógio — não há
  tabela de mensagens.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: enquete encerrada entra na fila de anúncio com o resultado
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    And "Caio" já votou na opção "Zumbi" da enquete "mayor"
    And a enquete "mayor" já terminou
    When o plugin busca os anúncios pendentes
    Then a resposta é 200
    And a fila de anúncios tem 1 linha
    And a linha do anúncio menciona "Melhor mob do servidor"
    And a linha do anúncio menciona "Zumbi"
    And a linha do anúncio menciona "2 votos"

  Scenario: enquete aberta não é anunciada
    Given a enquete "mayor" tem a opção "Zumbi"
    When o plugin busca os anúncios pendentes
    Then a resposta é 200
    And a fila de anúncios está vazia

  Scenario: enquete encerrada sem voto nenhum não inventa vencedor
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" já terminou
    When o plugin busca os anúncios pendentes
    Then a fila de anúncios tem 1 linha
    And a linha do anúncio menciona "sem votos"
    And a linha do anúncio não menciona "Vencedor"

  Scenario: empate diz que é empate, não escolhe um lado
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" tem a opção "Esqueleto"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    And "Caio" já votou na opção "Esqueleto" da enquete "mayor"
    And a enquete "mayor" já terminou
    When o plugin busca os anúncios pendentes
    Then a fila de anúncios tem 1 linha
    And a linha do anúncio menciona "Empate"
    And a linha do anúncio menciona "Zumbi"
    And a linha do anúncio menciona "Esqueleto"

  Scenario: o mesmo fim é anunciado uma vez só
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" já terminou
    When o plugin busca os anúncios pendentes
    And o plugin marca a enquete "mayor" como anunciada
    Then a resposta é ok
    When o plugin busca os anúncios pendentes
    Then a fila de anúncios está vazia

  Scenario: marcar como anunciada duas vezes não quebra
    Given a enquete "mayor" já terminou
    When o plugin marca a enquete "mayor" como anunciada
    And o plugin marca a enquete "mayor" como anunciada
    Then a resposta é ok

  Scenario: reabrir uma enquete já anunciada faz anunciar o novo fim
    Given a enquete "mayor" tem a opção "Zumbi"
    And a enquete "mayor" já terminou
    And o plugin marca a enquete "mayor" como anunciada
    When o plugin busca os anúncios pendentes
    Then a fila de anúncios está vazia
    When o jogador "Alex" abre o menu "poll:mayor"
    And o jogador "Alex" clica no item "Prazo: +1 dia"
    Then a resposta é ok
    And a enquete "mayor" já terminou
    When o plugin busca os anúncios pendentes
    Then a fila de anúncios tem 1 linha

  Scenario: anunciar uma enquete que não existe é recusado
    When o plugin marca a enquete "nao-existe" como anunciada
    Then a resposta não é ok

  Scenario: a fila de anúncio exige a chave da API
    Given a enquete "mayor" já terminou
    When o plugin busca os anúncios pendentes sem a chave
    Then a resposta é 401

  Scenario: quem votou é avisado na caixa mesmo sem nunca ter aberto
    Given a enquete "mayor" tem a opção "Zumbi"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    And a enquete "mayor" já terminou
    When o jogador "Bia" abre o menu "nds"
    Then o lore do item "Caixa de entrada" menciona "novidades"
    When o jogador "Bia" abre o menu "inbox"
    Then o menu aberto tem o item "Enquete encerrada"
    And o lore do item "Enquete encerrada" menciona "Zumbi"

  Scenario: quem votou e já leu a caixa depois do fim não é avisado de novo
    Given a enquete "mayor" tem a opção "Zumbi"
    And "Bia" já votou na opção "Zumbi" da enquete "mayor"
    And a enquete "mayor" já terminou
    When o jogador "Bia" abre o menu "inbox"
    And o jogador "Bia" clica no item "Marcar como lidas"
    Then a resposta é ok
    When o jogador "Bia" abre o menu "nds"
    Then o lore do item "Caixa de entrada" não menciona "novidades"

  Scenario: o dono continua sabendo do próprio fim
    Given a enquete "mayor" já terminou
    When o jogador "Alex" abre o menu "inbox"
    Then o menu aberto tem o item "Enquete encerrada"
