package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.entity.Player;

/** In-memory temporary deposit chest for shop/order flows, owned by {@code nds-economy}. */
public interface DepositPort {

    void open(Player player, Dto.Chest chest);

    void flushAll();
}
