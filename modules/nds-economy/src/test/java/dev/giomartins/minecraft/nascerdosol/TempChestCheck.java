package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;

/**
 * Self-check for the temporary chest contract and slot layout. No server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.TempChestCheck
 * </pre>
 */
public final class TempChestCheck {

    public static void main(String[] args) {
        // Content size defaults to 36 and is clamped to the 36-slot grid.
        eq(36, TempChestService.contentLimit(0), "absent slots -> 36");
        eq(36, TempChestService.contentLimit(-5), "negative slots -> 36");
        eq(36, TempChestService.contentLimit(40), "too big -> 36");
        eq(12, TempChestService.contentLimit(12), "explicit slots kept");
        eq(36, TempChestService.contentLimit(36), "36 kept");

        // Content transmits; every other top slot is plugin furniture.
        for (int slot = 0; slot < 36; slot++) {
            reject(TempChestService.isFurniture(slot, 36), "content slot " + slot);
        }
        for (int slot = 36; slot < 54; slot++) {
            check(TempChestService.isFurniture(slot, 36), "furniture slot " + slot);
        }
        check(TempChestService.isFurniture(TempChestService.CANCEL_SLOT, 36), "cancel button");
        check(TempChestService.isFurniture(TempChestService.CONFIRM_SLOT, 36), "confirm button");
        reject(TempChestService.isFurniture(54, 36), "player inventory slot is not chest furniture");
        reject(TempChestService.isFurniture(9, 10), "custom content last slot");
        check(TempChestService.isFurniture(10, 10), "custom content boundary");

        // Wire contract: snake_case keys exactly as the API sends/expects.
        Gson gson = new Gson();
        JsonObject chest = JsonParser.parseString(gson.toJson(
                new Dto.Chest("shop_order_sell", "&6Baú", "confirm", "cancel", 36)))
                .getAsJsonObject();
        eq("shop_order_sell", chest.get("screen").getAsString(), "screen");
        eq("&6Baú", chest.get("title").getAsString(), "title");
        eq("confirm", chest.get("confirm_key").getAsString(), "confirm_key");
        eq("cancel", chest.get("cancel_key").getAsString(), "cancel_key");
        eq(36, chest.get("slots").getAsInt(), "slots");

        JsonObject item = JsonParser.parseString(gson.toJson(
                new Dto.ChestItem(3, "DIAMOND", "Diamond", "ZGF0YQ==", 12)))
                .getAsJsonObject();
        eq(3, item.get("slot").getAsInt(), "item slot");
        eq("DIAMOND", item.get("material").getAsString(), "item material");
        eq("Diamond", item.get("name").getAsString(), "item name");
        eq("ZGF0YQ==", item.get("data").getAsString(), "item data");
        eq(12, item.get("amount").getAsInt(), "item amount");

        Dto.Result result = gson.fromJson("""
                {"ok":true,"close":true,"chest":{"screen":"s","title":"T",
                 "confirm_key":"c","cancel_key":"x","slots":18}}
                """, Dto.Result.class);
        check(result.chest() != null, "result chest deserialized");
        eq("c", result.chest().confirmKey(), "result confirm key");
        eq("x", result.chest().cancelKey(), "result cancel key");
        eq(18, result.chest().slots(), "result slots");

        System.out.println("TempChestCheck ok");
    }

    private static void eq(Object want, Object got, String what) {
        if (want == null ? got != null : !want.equals(got)) {
            fail(what + ": expected <" + want + ">, got <" + got + ">");
        }
    }

    private static void check(boolean ok, String what) {
        if (!ok) {
            fail(what);
        }
    }

    private static void reject(boolean ok, String what) {
        if (ok) {
            fail(what);
        }
    }

    private static void fail(String message) {
        throw new AssertionError("TempChestCheck: " + message);
    }
}
