Feature: Módulos ligados e desligados pelo painel

  Nenhum deploy para desligar um módulo. O admin abre a central, entra em
  "Módulos" e o interruptor vale na próxima tela de qualquer jogador: as telas
  do módulo mostram um aviso no lugar das linhas e os cliques respondem uma
  frase. Nada é apagado — ligar de novo devolve tudo, com os dados no lugar.

  Background:
    Given um servidor de teste com o seed aplicado

  Scenario: jogador comum não abre o painel de módulos
    When o jogador "Alex" abre o menu "admin_modules"
    Then a resposta é 403

  Scenario: a central leva ao painel de módulos
    When o jogador "PedroDkk" abre o menu "admin"
    Then o menu aberto tem o item "Módulos"
    When o jogador "PedroDkk" clica no item "Módulos"
    Then o menu aberto é "admin_modules"
    And o menu aberto tem a chave "toggles.item.poll"
    And o menu aberto tem a chave "toggles.item.shop"
    And o menu aberto tem a chave "toggles.item.fixed.icon"
    And o lore do item "Enquetes" menciona "ligado"

  Scenario: desligar as enquetes fecha as telas sem deploy
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Enquetes"
    Then a resposta é ok
    And a mensagem menciona "desligado"
    And o lore do item "Enquetes" menciona "desligado"
    # A tela do módulo agora mostra o aviso, sem as linhas da lista.
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Módulo desligado"
    And o menu aberto não tem a chave "poll.item.mayor"
    # O clique que dependia do módulo é recusado com uma frase.
    When o jogador "PedroDkk" abre o menu "admin_polls"
    And o jogador "PedroDkk" clica no item "Nova enquete"
    Then a resposta não é ok
    And a mensagem menciona "desligado"

  Scenario: ligar de novo devolve o módulo, com os dados no lugar
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Enquetes"
    Then a resposta é ok
    And a mensagem menciona "desligado"
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Enquetes"
    Then a resposta é ok
    And a mensagem menciona "ligado"
    When o jogador "Alex" abre o menu "polls"
    Then o menu aberto tem o item "Melhor mob do servidor"
    And o menu aberto tem a chave "poll.item.mayor"

  Scenario: desligar a loja fecha o mercado sem perder anúncio
    Given o jogador "Bia" anunciou 2 unidades de "DIAMOND" a 50 NDSCoins cada
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Loja"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem o item "Módulo desligado"
    And o menu aberto tem "0" grupos
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Loja"
    Then a resposta é ok
    When o jogador "Alex" abre o menu "shop"
    Then o menu aberto tem "1" grupo

  # O módulo de profissões desligado não esconde o botão da home: a porta
  # continua ali e a tela responde "Módulo desligado". É melhor que sumir a
  # linha — quem clicou antes do desligamento vê a razão, e não um menu vazio.
  # A loja da prefeitura saiu do servidor com o subsídio, então não há mais uma
  # segunda porta para esconder junto.
  Scenario: profissões desligadas respondem na tela
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Profissões"
    Then a resposta é ok
    And a mensagem menciona "desligado"
    When o jogador "Alex" abre o menu "professions"
    Then o menu aberto tem o item "Módulo desligado"
    And o menu aberto não tem a chave "profession.card"

  Scenario: ligar as profissões devolve a tela
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Profissões"
    Then a resposta é ok
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Profissões"
    Then a resposta é ok
    And a mensagem menciona "ligado"
    When o jogador "Alex" abre o menu "professions" sem profissão
    Then o menu aberto tem a chave "profession.card"

  Scenario: a infraestrutura não tem interruptor
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Ícones"
    Then a resposta é ok
    And a mensagem menciona "sistema"

  # Corações nasceu DESLIGADO: o módulo aparecia no /nds de todo jogador e a
  # mecânica (posse única, conquista) nunca foi liberada. O interruptor existe
  # como o dos outros — o admin liga quando a feature for anunciada.
  Scenario: o painel de módulos lista os corações, desligados de fábrica
    When o jogador "PedroDkk" abre o menu "admin_modules"
    Then o menu aberto tem a chave "toggles.item.hearts"
    And o lore do item "Corações" menciona "desligado"

  Scenario: corações desligados somem do /nds de todo jogador
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem o item "Corações"
    And o menu aberto não tem a chave "main.hearts"
    # O slot fica com o vidro do rodapé: buraco no menu parece defeito.
    And o item do slot 23 é vidro

  Scenario: corações desligados somem do painel do admin
    When o jogador "PedroDkk" abre o menu "ndsa"
    Then a resposta é 200
    And o menu aberto não tem o item "Corações"
    And o menu aberto não tem a chave "admin.hearts"

  Scenario: um clique órfão de corações é recusado com frase
    # Um menu aberto ANTES do desligamento ainda manda a chave; o kernel não
    # pode deixar o clique virar "Slot vazio" e sumir sem explicação. A frase é
    # a mesma de QUALQUER módulo desligado: quem desligou foi o admin, e é lá
    # que se religa.
    When o jogador "Alex" tenta clicar na chave "main.hearts" do menu "nds"
    Then a resposta não é ok
    And a mensagem menciona "desligado"

  Scenario: ligar os corações devolve o botão do /nds
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Corações"
    Then a resposta é ok
    And a mensagem menciona "ligado"
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Corações"
    And o menu aberto tem a chave "main.hearts"
    # E desligar de novo volta ao estado de fábrica.
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "Corações"
    Then a resposta é ok
    And a mensagem menciona "desligado"
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto não tem a chave "main.hearts"


  # A PARADA do NDS inteiro: um botão acima dos módulos. Os jogadores veem uma
  # tela de manutenção em QUALQUER porta; o admin continua entrando porque o
  # painel é o caminho de volta — trancar o admin junto seria um outage que só
  # um console SQL desfaria.
  Scenario: o admin para o NDS e o jogador vê a manutenção
    When o jogador "PedroDkk" abre o menu "admin_modules"
    Then o menu aberto tem a chave "toggles.master"
    And o lore do item "NDS no ar" menciona "parar"
    When o jogador "PedroDkk" clica no item "NDS no ar"
    Then a resposta é ok
    And a mensagem menciona "parado"
    # Nenhuma tela de jogador sai: as duas portas mostram a manutenção.
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Voltamos em instantes"
    And o menu aberto não tem o item "Guildas"
    When o jogador "Alex" abre o menu "guilds"
    Then o menu aberto tem o item "Voltamos em instantes"
    # Um clique de menu aberto ANTES da parada não age.
    When o jogador "Alex" tenta clicar na chave "main.profile" do menu "nds"
    Then a resposta não é ok
    And a mensagem menciona "manutenção"
    # O admin entra e vê o interruptor dizendo que o NDS está parado.
    When o jogador "PedroDkk" abre o menu "admin_modules"
    Then a resposta é 200
    And o menu aberto tem o item "NDS PARADO"

  Scenario: o admin religa o NDS e as telas voltam na próxima abertura
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "NDS no ar"
    Then a resposta é ok
    When o jogador "PedroDkk" abre o menu "admin_modules"
    And o jogador "PedroDkk" clica no item "NDS PARADO"
    Then a resposta é ok
    And a mensagem menciona "de volta ao ar"
    When o jogador "Alex" abre o menu "nds"
    Then o menu aberto tem o item "Meu perfil"
    And o menu aberto não tem o item "Voltamos em instantes"
