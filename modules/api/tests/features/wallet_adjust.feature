# language: pt
Funcionalidade: Movimento assinado de carteira (cobrança e estorno)

  A rota `POST /v1/wallets/adjust` é o único caminho pelo qual o plugin move
  moeda sem ser uma compra. O `/craude` cobra antes de chamar o modelo e devolve
  quando o gateway falha — e as duas operações precisam ser atômicas e seguras
  ao mesmo tempo.

  ## Por que um valor assinado, e não duas rotas

  Cobrar e estornar são o mesmo movimento em sentidos opostos. Duas rotas seriam
  duas chances de mandar o sinal errado, e um estorno que credita duas vezes é
  pior do que um que falha alto. A rota recusa cobrança que o saldo não cobre e
  devolve o saldo ATUAL para o plugin dizer quanto falta.

  ## Por que o limite existe

  A rota é alcançável com a chave compartilhada do plugin. Um bug que mande um
  número enorme precisa ser recusado aqui, não drenar (ou sortear) uma carteira.

  Cenário: cobrar debita o saldo quando há moeda
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 20 coins
    Quando o plugin cobra 5 coins de "Alex" pelo motivo "craude"
    Então a resposta é 200
    E o ajuste foi aceito
    E o saldo na resposta do ajuste é 15
    E a carteira de "Alex" no banco tem 15 coins

  Cenário: cobrar recusa quando o saldo não cobre
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 3 coins
    Quando o plugin cobra 5 coins de "Alex" pelo motivo "craude"
    Então a resposta é 200
    E o ajuste foi recusado por saldo
    E o saldo na resposta do ajuste é 3
    E a carteira de "Alex" no banco tem 3 coins

  Cenário: estornar devolve a moeda
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 10 coins
    Quando o plugin estorna 5 coins de "Alex" pelo motivo "craude-falhou"
    Então a resposta é 200
    E o ajuste foi aceito
    E o saldo na resposta do ajuste é 15
    E a carteira de "Alex" no banco tem 15 coins

  Cenário: valor absurdo é recusado
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 20 coins
    Quando o plugin cobra 100000 coins de "Alex" pelo motivo "craude"
    Então a resposta é 400
    E a carteira de "Alex" no banco tem 20 coins

  Cenário: a rota exige a chave da API
    Dado um servidor de teste com o seed aplicado
    E a carteira de "Alex" tem 20 coins
    Quando o plugin cobra 5 coins de "Alex" sem a chave
    Então a resposta é 401
    E a carteira de "Alex" no banco tem 20 coins
