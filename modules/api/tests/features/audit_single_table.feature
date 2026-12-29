# Uma trilha só
#
# Antes havia QUATRO tabelas de auditoria: `audit_journal` (o trigger, com
# before/after), `event_journal` (o evento, com autor e intenção),
# `storage_audit_log` (só SYNC/SYNC_CONFLICT) e `ui_icons_audit` (troca de
# ícone). Quatro respostas para "o que aconteceu" é uma a mais do que alguém
# consegue reconciliar: no dia em que duas discordarem, ninguém sabe qual vale.
#
# ## A coluna que separa
#
# Sobrou `audit_journal` com uma coluna `source`:
#
#   trigger  a linha da tabela mudou (before/after completos, escritos pelo banco)
#   event    o jogador FEZ algo (payload do evento, escrito pelo observador do bus)
#   app      um fluxo que não é nem linha nem evento (SYNC, troca de ícone)
#
# As três continuam respondendo perguntas diferentes — é o MESMO livro, com
# páginas de tipos diferentes. `entity` diz sobre o quê: a tabela (trigger), o
# nome do evento (event) ou o fluxo (app).
#
# ## O que este arquivo protege
#
# 1. Toda escrita nova cai na tabela única, com a origem certa.
# 2. As tabelas antigas não voltam.
# 3. A trilha continua append-only, inclusive para as linhas de evento.

Feature: Trilha de auditoria única

  Background:
    Given um servidor de teste com o seed aplicado

  # ------------------------------------------------------------------ trigger

  Scenario: o depósito grava com origem "trigger"
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then a trilha tem 1 registro com origem "trigger" em "storage_slots"
    And o registro de trigger guarda o "before" e o "after"

  # -------------------------------------------------------------------- event

  Scenario: o evento do depósito cai na MESMA tabela, com origem "event"
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    When o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    Then a trilha tem 1 registro com origem "event" em "storage.item_stored"
    And o registro de evento "storage.item_stored" guarda o payload
    And o registro de evento "storage.item_stored" tem o autor "Alex"

  # ---------------------------------------------------------------------- app

  Scenario: o sync do baú grava na mesma tabela, com origem "app"
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" sincroniza o baú nativo da versão 1 com os itens:
      | slot | material | name      | qty |
      | 0    | emerald  | Esmeralda | 32  |
    Then o status do sync é 200
    And a trilha tem 1 registro com origem "app" em "SYNC"
    And o registro de app guarda a versão anterior e a nova

  Scenario: o sync recusado por versão velha também registra, com origem "app"
    Given o jogador "Alex" guardou 64 unidades de "diamond" no baú
    When o jogador "Alex" sincroniza o baú nativo da versão 1 com os itens:
      | slot | material | name      | qty |
      | 0    | emerald  | Esmeralda | 32  |
    And o jogador "Alex" tenta sincronizar o baú nativo da versão antiga 1 com os itens:
      | slot | material | name     | qty |
      | 0    | diamond  | Diamante | 64  |
    Then o status do sync é 409
    And a trilha tem 1 registro com origem "app" em "SYNC_CONFLICT"

  Scenario: a troca de ícone grava na mesma tabela, com origem "app"
    When o admin "PedroDkk" segura um "GOLD_INGOT"
    And o admin "PedroDkk" clica no ícone "back"
    Then a resposta é ok
    And a trilha tem 1 registro com origem "app" em "set"
    And o registro de app guarda o ícone "back"

  # ------------------------------------------------------------------ imutável

  Scenario: a linha de evento também é imutável
    Given o jogador "Alex" tem 64 unidades de "diamond" na mochila
    And o jogador "Alex" deposita as "64" unidades de "diamond" no baú
    When o banco tenta apagar a linha de evento da trilha
    Then a remoção da linha de evento é recusada

  # -------------------------------------------------------------------- schema

  Scenario: só existe uma tabela de trilha
    Then só existe "audit_journal" como tabela de trilha

  Scenario: as tabelas antigas de trilha não existem mais
    Then a tabela "event_journal" não existe
    And a tabela "storage_audit_log" não existe
    And a tabela "ui_icons_audit" não existe

  Scenario: as tabelas legadas aposentadas não existem mais
    Then a tabela "notification_prefs" não existe
    And a tabela "special_shop_items" não existe
    And a tabela "special_shop_overrides" não existe
    And a tabela "special_shop_balance" não existe
    And a tabela "special_purchases" não existe
    And a tabela "treasury" não existe
    And a tabela "treasury_payouts" não existe
    And a tabela "votes" não existe
    And a tabela "candidates" não existe
    And a tabela "elections" não existe
