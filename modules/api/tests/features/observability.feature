# API observability — what happened when the player clicked
#
# The API recorded NOTHING: no line per request, no counter. A
# menu that did not open left as its only trace the absence of a response — no
# status, no route, no duration, no player. This file covers the minimum to
# answer "who is calling what, and with what result".
#
# The test runs against the REAL router, with real Postgres (testcontainers): what is
# proven is the effect in the HTTP handler, not an isolated formatting function.

Feature: The API exposes what was called

  Background:
    Given a test server with the seed applied

  # The Grafana dashboard reads `/metrics` through the Service, inside the cluster. Without this
  # route, "requests per route" would only exist by making up numbers.
  Scenario: the called routes appear in /metrics
    When the player "Alex" opens the menu "nds"
    And I read the API metrics
    Then the metrics have the route "GET /v1/screens/{id}" with at least 1 requests

  Scenario: the click is counted separately from the GET
    When the player "Alex" opens the menu "nds"
    And the player "Alex" clicks the item "Perfil"
    And I read the API metrics
    Then the metrics have the route "GET /v1/screens/{id}" with at least 1 requests
    And the metrics have the route "POST /v1/click" with at least 1 requests

  # The status code is what separates "the menu opened" from "the player got a 401".
  # A counter only per route would show both things the same.
  Scenario: an error response is counted by status
    When I call the API without the key
    And I read the API metrics
    Then the metrics have the route "GET /v1/screens/{id}" with status "401"

  # `healthz` cannot pollute the dashboard: the kubelet calls it every 15s,
  # forever, and the menu line would vanish in the scale.
  Scenario: healthz does not enter the route count
    When I call healthz
    And I read the API metrics
    Then the metrics do not have the route "/healthz"

  # The log is what survives after the pod restarts: the counter goes back to zero,
  # the log line does not. Without this, yesterday's error is invisible.
  Scenario: every request becomes a log line
    When the player "Alex" opens the menu "nds"
    Then there is a request log line with method "GET" and status 200

  # The player's UUID is personal data and is not useful to operate: the log keeps the
  # route path, not the query. The API key also never appears — a log
  # with the key is a leaked key.
  Scenario: the log does not keep the query or the key
    When the player "Alex" opens the menu "nds"
    Then the request log does not contain the API key
    And the request log does not contain the player's uuid
