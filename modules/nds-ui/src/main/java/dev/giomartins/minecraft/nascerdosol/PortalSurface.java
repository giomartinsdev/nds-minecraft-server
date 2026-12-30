package dev.giomartins.minecraft.nascerdosol;

import java.util.function.Consumer;
import org.bukkit.entity.Player;

/**
 * How a {@link Portal} screen reaches a Bedrock player.
 *
 * <p>Only the Bedrock form implements this today ({@code BedrockPortal}, via
 * Floodgate/Cumulus); Java is the resource-pack chest, drawn by the same
 * renderer as every other screen. Keeping the surface behind an interface is
 * what lets the plugin compile and run on a server WITHOUT Floodgate: the
 * Bedrock class is only loaded when a Bedrock player actually opens the menu.
 */
interface PortalSurface {

    /**
     * Shows the portal. {@code choose} receives the KEY of the clicked item —
     * the same key the chest menu sends to {@code POST /v1/click}.
     */
    void open(Player player, Dto.Render render, Consumer<String> choose);
}
