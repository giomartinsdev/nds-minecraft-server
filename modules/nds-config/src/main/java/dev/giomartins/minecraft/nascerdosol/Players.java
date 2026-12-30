package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.entity.Player;

/** Player identity helpers shared by every module that speaks to the API. */
public final class Players {

    private Players() { }

    /** The player as the API knows it. */
    public static Dto.Player dtoOf(Player player) {
        return new Dto.Player(player.getUniqueId().toString(), player.getName());
    }

    /** The only business rule that lives in the plugin: who is an admin. */
    public static boolean isAdmin(Player player) {
        return player.hasPermission(ApiClient.ADMIN_PERMISSION);
    }
}
