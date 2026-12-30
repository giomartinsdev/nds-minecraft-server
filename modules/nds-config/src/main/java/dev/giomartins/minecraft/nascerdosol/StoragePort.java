package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.function.BiConsumer;
import org.bukkit.entity.Player;

/** Native chest/shelf custody and journal recovery, implemented by {@code nds-storage}. */
public interface StoragePort {

    void open(Player player, ContainerKind kind);

    void backOpener(BiConsumer<Player, String> opener);

    String refresh(Player player, ContainerKind kind);

    List<String> pending();

    String unlock(String playerUUID, ContainerKind kind);

    void flushAll();
}
