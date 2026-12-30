package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import org.bukkit.command.CommandSender;

/**
 * Administrative and diagnostic operations of the container-lock module,
 * exposed through {@code /ndsa} instead of a standalone top-level command.
 */
public interface ChestLockPort {

    boolean handle(CommandSender sender, String[] args);

    List<String> complete(CommandSender sender, String[] args);
}
