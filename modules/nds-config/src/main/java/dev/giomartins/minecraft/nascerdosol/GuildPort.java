package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import org.bukkit.entity.Player;

/** Guild chat and tag completion exposed to {@code /nds guild}, implemented by {@code nds-guilds}. */
public interface GuildPort {

    List<String> completions(String prefix);

    void say(Player player, String tag, String text);
}
