package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.entity.Player;

/** Server assistant exposed to {@code /nds ai}, implemented by {@code nds-ai}. */
public interface AiPort {

    boolean enabled();

    void run(Player player, String[] args);
}
