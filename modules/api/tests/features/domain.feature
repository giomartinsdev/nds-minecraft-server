Feature: Central domain settings in /ndsa
  The domain panel is a screen derived from `/ndsa`. Economy, currency, heart
  and profession rules live in `server_settings` under the keys in the Go
  catalogue; the admin edits them through prompts and the game plugins read
  the resolved values from `GET /v1/nds-domain/config`. A value outside the
  catalogue bounds is refused before any write.

  Background:
    Given a test server with the seed applied

  Scenario: a regular player does not open the domain panel
    When the player "Alex" opens the menu "admin_domain"
    Then the response is 403

  Scenario: a regular player cannot use a domain prompt
    When the player "Alex" opens the menu "ndsa"
    Then the response is 403
    When the player "Alex" tries to click the key "domain.set.shop.tax_percent" of the menu "admin_domain"
    Then the response is not ok

  Scenario: the admin central leads to the domain panel
    When the player "PedroDkk" opens the menu "ndsa"
    Then the response is 200
    And the open menu has the item "Central de domínio"
    When the player "PedroDkk" clicks the item "Central de domínio"
    Then the response is ok
    And the open menu is "admin_domain"
    And the open menu has the item "Central de domínio"
    And the open menu has the item "Taxa de imposto"
    And the open menu has the item "Bônus de boas-vindas"
    And the open menu has the item "Dimensões"
    And the open menu has the item "Montarias"
    And the lore of the item "Taxa de imposto" mentions "Hoje: 5%"
    And the lore of the item "Bônus de boas-vindas" mentions "Hoje: 100 NDSCoins"
    And the lore of the item "Taxa de imposto" mentions "Faixa: 0 a 100"
    And the lore of the item "Taxa de imposto" mentions "Padrão: 5%"

  Scenario: the domain panel links to the specialist panels
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Dimensões"
    Then the response is ok
    And the open menu is "admin_dimensions"

  Scenario: the domain panel opens the mount settings
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Montarias"
    Then the response is ok
    And the open menu is "admin_mounts"

  Scenario: the admin changes the tax rate from the domain panel
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Taxa de imposto"
    Then the response is ok
    And the response asks for text in chat
    And the prompt expects the text "5"
    When the player "PedroDkk" types "12" at the prompt "domain_edit:shop.tax_percent"
    Then the response is ok
    And the message mentions "Taxa de imposto agora é 12%"
    And the lore of the item "Taxa de imposto" mentions "Hoje: 12%"
    And the configured tax rate is "12"
    And the domain API resolves "shop.tax_percent" as "12"
    And the domain API exposes "shop.tax_percent" as override "12"

  Scenario: the admin changes the welcome bonus and the next join receives it
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Bônus de boas-vindas"
    Then the response is ok
    And the prompt expects the text "100"
    When the player "PedroDkk" types "250" at the prompt "domain_edit:ndscoin.welcome_amount"
    Then the response is ok
    And the message mentions "Bônus de boas-vindas agora é 250 NDSCoins"
    And the lore of the item "Bônus de boas-vindas" mentions "Hoje: 250 NDSCoins"
    And the domain API resolves "ndscoin.welcome_amount" as "250"
    When the player "Alex" joins the server for the first time
    Then the response is ok
    And the join granted "250" NDSCoins as a bonus
    And the wallet of "Alex" has 250 NDSCoins
    And the bonus of "Alex" has 250 NDSCoins in the database

  Scenario: a decimal setting accepts a comma and stores its canonical value
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Aumento do preço por retorno"
    Then the response is ok
    And the prompt expects the text "0.2"
    When the player "PedroDkk" types "0,25" at the prompt "domain_edit:hearts.price_step"
    Then the response is ok
    And the message mentions "Aumento do preço por retorno agora é 0.25x"
    And the lore of the item "Aumento do preço por retorno" mentions "Hoje: 0.25x"
    And the domain API resolves "hearts.price_step" as "0.25"
    And the domain API exposes "hearts.price_step" as override "0.25"

  Scenario: a boolean setting accepts Portuguese words and stores canonical text
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Corações brilhantes"
    Then the response is ok
    And the prompt expects the text "true"
    When the player "PedroDkk" types "nao" at the prompt "domain_edit:hearts.shiny_enabled"
    Then the response is ok
    And the message mentions "Corações brilhantes agora é Desligado"
    And the lore of the item "Corações brilhantes" mentions "Hoje: Desligado"
    And the domain API resolves "hearts.shiny_enabled" as "false"
    And the domain API exposes "hearts.shiny_enabled" as override "false"

  Scenario: an out-of-range value is refused without writing
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Taxa de imposto"
    Then the response is ok
    When the player "PedroDkk" types "-1" at the prompt "domain_edit:shop.tax_percent"
    Then the response is not ok
    And the message mentions "Valor inválido"
    And the message mentions "0 a 100"
    And the lore of the item "Taxa de imposto" mentions "Hoje: 5%"
    And the configured tax rate is "5"
    And the domain API resolves "shop.tax_percent" as "5"
    And the domain API has no override for "shop.tax_percent"

  Scenario: an invalid boolean is refused without writing
    When the player "PedroDkk" opens the menu "admin_domain"
    And the player "PedroDkk" clicks the item "Corações brilhantes"
    Then the response is ok
    When the player "PedroDkk" types "talvez" at the prompt "domain_edit:hearts.shiny_enabled"
    Then the response is not ok
    And the message mentions "Valor inválido"
    And the message mentions "sim ou nao"
    And the lore of the item "Corações brilhantes" mentions "Hoje: Ligado"
    And the domain API resolves "hearts.shiny_enabled" as "true"
    And the domain API has no override for "hearts.shiny_enabled"

  Scenario: the domain catalogue pages like the other admin panels
    When the player "PedroDkk" opens the menu "admin_domain"
    Then the open menu has the item "Taxa de imposto"
    And the open menu does not have the item "Custo do Craude"
    And the open menu has the item "Próxima página"
    When the player "PedroDkk" clicks the item "Próxima página"
    Then the response is ok
    And the open menu is "admin_domain:2"
    And the open menu has the item "Custo do Craude"
    And the open menu does not have the item "Taxa de imposto"
    And the open menu has the item "Página anterior"
    When the player "PedroDkk" clicks the item "Página anterior"
    Then the response is ok
    And the open menu is "admin_domain"
    And the open menu has the item "Taxa de imposto"
