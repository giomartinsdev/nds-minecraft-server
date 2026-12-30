Feature: Dimension ticket prices and duration in /ndsa
  The dimensions panel is a screen derived from `/ndsa`: price and duration of
  Nether and The End live in `server_settings` (`ndsdimensions.*`), the same
  rows that `GET /v1/nds-dimensions/config` delivers to the plugin. The admin edits
  via prompt; a number out of range is refused before any write.

  Background:
    Given a test server with the seed applied

  Scenario: a regular player does not open the dimensions panel
    When the player "Alex" opens the menu "admin_dimensions"
    Then the response is 403

  Scenario: the admin central leads to the dimensions panel
    When the player "PedroDkk" opens the menu "ndsa"
    Then the response is 200
    And the open menu has the item "Dimensões"
    When the player "PedroDkk" clicks the item "Dimensões"
    Then the response is ok
    And the open menu is "admin_dimensions"
    And the open menu has the item "Preço do Nether"
    And the open menu has the item "Preço do The End"
    And the open menu has the item "Duração do Nether"
    And the open menu has the item "Duração do The End"
    And the lore of the item "Preço do Nether" mentions "9999 NDSCoins"
    And the lore of the item "Duração do Nether" mentions "1800s"

  Scenario: the admin changes the Nether price from the panel
    When the player "PedroDkk" opens the menu "admin_dimensions"
    And the player "PedroDkk" clicks the item "Preço do Nether"
    Then the response is ok
    And the response asks for text in chat
    And the prompt expects the text "9999"
    When the player "PedroDkk" types "1234" at the prompt "dimensions_edit:price.nether"
    Then the response is ok
    And the message mentions "Preço do Nether agora é 1234 NDSCoins"
    And the lore of the item "Preço do Nether" mentions "1234 NDSCoins"
    And the dimensions API announces the price of "nether" as "1234"
    And the dimensions API announces the price of "end" as "9999"

  Scenario: the admin changes The End duration from the panel
    When the player "PedroDkk" opens the menu "admin_dimensions"
    And the player "PedroDkk" clicks the item "Duração do The End"
    Then the response is ok
    And the prompt expects the text "1800"
    When the player "PedroDkk" types "600" at the prompt "dimensions_edit:duration-seconds.end"
    Then the response is ok
    And the lore of the item "Duração do The End" mentions "600s"
    And the dimensions API announces the duration of "end" as "600"
    And the dimensions API announces the duration of "nether" as "1800"

  Scenario: an out-of-range value is refused without writing
    When the player "PedroDkk" opens the menu "admin_dimensions"
    And the player "PedroDkk" clicks the item "Preço do The End"
    Then the response is ok
    When the player "PedroDkk" types "-1" at the prompt "dimensions_edit:price.end"
    Then the response is not ok
    And the message mentions "Valor inválido"
    And the lore of the item "Preço do The End" mentions "9999 NDSCoins"
    And the dimensions API announces the price of "end" as "9999"

  Scenario: zero duration is refused without writing
    When the player "PedroDkk" opens the menu "admin_dimensions"
    And the player "PedroDkk" clicks the item "Duração do Nether"
    Then the response is ok
    When the player "PedroDkk" types "0" at the prompt "dimensions_edit:duration-seconds.nether"
    Then the response is not ok
    And the message mentions "Valor inválido"
    And the dimensions API announces the duration of "nether" as "1800"
