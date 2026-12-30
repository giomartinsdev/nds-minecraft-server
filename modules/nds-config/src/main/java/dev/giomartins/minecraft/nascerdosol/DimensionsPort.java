package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import org.bukkit.command.CommandSender;

/**
 * Administrative operations of the dimension-ticket module, exposed through
 * {@code /ndsa} instead of a standalone top-level command.
 */
public interface DimensionsPort {

    boolean handle(CommandSender sender, String[] args);

    List<String> complete(CommandSender sender, String[] args);
}
