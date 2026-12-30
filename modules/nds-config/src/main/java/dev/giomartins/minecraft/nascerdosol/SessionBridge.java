package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.Map;
import org.bukkit.entity.Player;

/**
 * The small surface of the menu session that other modules need while a flow
 * is in flight (temporary deposit chest, NPC doors). Declared here so those
 * modules never link against the UI implementation class.
 */
public interface SessionBridge {

    long beginRequest(Player player);

    void apply(Player player, Dto.Result result, Dto.ItemPayload requestHeld, long token);

    void fail(Player player, Throwable error);

    Dto.Voice voiceIfNeeded(Player player, String screen);

    Map<String, Object> professionsClickPayload(Player player, String screen);

    Map<String, Object> heartsClickPayload(Player player, String screen);

    Map<String, Object> petsClickPayload(Player player, String screen);

    Dto.ItemPayload heldItem(Player player);

    List<Dto.Material> materialsClickPayload(String screen);

    Dto.Stats freshStats(Player player);

    void open(Player player, String screen);
}
