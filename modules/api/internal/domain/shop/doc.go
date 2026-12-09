// Package shop owns the NDSCoin economy: wallets, the player market and the
// Forbes.
//
// ## The one rule: money and item move together
//
// Every operation that touches custody runs inside a single Postgres
// transaction. A purchase decrements the listing, debits the buyer, credits the
// seller and writes the sale row — or does none of it. There is no state in
// which an item left the shop without the money moving, and the database
// refuses a negative balance (`CHECK (balance >= 0)`) even if a future bug
// forgets to check.
//
// ## The API does not touch the world
//
// It cannot open a chest or read an inventory. So the item travels as an opaque
// payload the plugin serialized, and the delivery travels back in the click
// result (`item`). Only the plugin knows whether the player has room; the API's
// job is to make sure that, once the payload left custody, there is a `sale` row
// to compensate against if delivery fails.
//
// ## The one gap that needs compensation
//
// Delivering the item happens AFTER the purchase commits, in the plugin. If the
// delivery fails there (the player disconnected between the click and the item,
// an inventory plugin refused the slot), the money moved and the item left the
// shelf without reaching anybody. That is what `RefundSale` is for: it puts the
// money back, returns the payload to the seller's shelf and marks the sale
// refunded, in one transaction, idempotently — a retried refund never pays the
// buyer twice.
package shop
