package dev.giomartins.minecraft.ndscommon;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.CommandExecutor;
import org.bukkit.command.CommandSender;
import org.bukkit.command.TabCompleter;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;

/**
 * {@code /ndsgive} and {@code /ndscommon}: the test bench and diagnostics.
 *
 * <p>The real panel is the API's {@code /ndsa} — the same one that already edits the
 * shop rate. This command exists for the operator to check what the plugin
 * loaded and deliver an item without crafting, not to duplicate the panel.
 */
public final class NdsCommonCommand implements CommandExecutor, TabCompleter {

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private final NdsCommonPlugin plugin;

    public NdsCommonCommand(NdsCommonPlugin plugin) {
        this.plugin = plugin;
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        if (command.getName().equalsIgnoreCase("ndsgive")) {
            return give(sender, args);
        }
        return admin(sender, args);
    }

    private boolean give(CommandSender sender, String[] args) {
        if (!sender.hasPermission("ndscommon.admin")) {
            sender.sendMessage(LEGACY.deserialize("&cSem permissão."));
            return true;
        }
        if (args.length < 2) {
            sender.sendMessage(LEGACY.deserialize(
                    "&eUso: /ndsgive <jogador> <item> [quantidade]"));
            sender.sendMessage(LEGACY.deserialize("&7Itens: " + String.join(", ", plugin.items().ids())));
            return true;
        }
        Player target = Bukkit.getPlayerExact(args[0]);
        if (target == null) {
            sender.sendMessage(LEGACY.deserialize("&cJogador online não encontrado: " + args[0]));
            return true;
        }
        String id = args[1].toLowerCase(Locale.ROOT);
        if (!plugin.items().exists(id)) {
            sender.sendMessage(LEGACY.deserialize("&cItem desconhecido: " + id));
            sender.sendMessage(LEGACY.deserialize("&7Itens: " + String.join(", ", plugin.items().ids())));
            return true;
        }
        int amount = 1;
        if (args.length >= 3) {
            try {
                amount = Math.max(1, Math.min(64, Integer.parseInt(args[2])));
            } catch (NumberFormatException e) {
                sender.sendMessage(LEGACY.deserialize("&cQuantidade inválida: " + args[2]));
                return true;
            }
        }
        ItemStack stack = plugin.items().create(id, amount);
        var left = target.getInventory().addItem(stack);
        for (ItemStack drop : left.values()) {
            target.getWorld().dropItemNaturally(target.getLocation(), drop);
        }
        sender.sendMessage(LEGACY.deserialize("&aEntreguei &f" + amount + "x " + id
                + " &apara &f" + target.getName() + "&a."));
        target.sendMessage(LEGACY.deserialize("&aVocê recebeu &f" + amount + "x " + id + "&a."));
        return true;
    }

    private boolean admin(CommandSender sender, String[] args) {
        if (!sender.hasPermission("ndscommon.admin")) {
            sender.sendMessage(LEGACY.deserialize("&cSem permissão."));
            return true;
        }
        String sub = args.length == 0 ? "status" : args[0].toLowerCase(Locale.ROOT);
        switch (sub) {
            case "recarregar", "reload", "sync" -> {
                sender.sendMessage(LEGACY.deserialize(
                        "&7Lendo a config do Postgres pela API..."));
                plugin.refreshSettings(message -> sender.sendMessage(LEGACY.deserialize(message)));
                return true;
            }
            case "itens" -> {
                sender.sendMessage(LEGACY.deserialize("&6Itens do NDSCommon:"));
                for (String id : plugin.items().ids()) {
                    sender.sendMessage(LEGACY.deserialize(" &8• &f" + id));
                }
                return true;
            }
            case "montarias" -> {
                Settings settings = plugin.settings();
                sender.sendMessage(LEGACY.deserialize("&6Montarias e doma:"));
                for (MountType type : MountType.values()) {
                    sender.sendMessage(LEGACY.deserialize(" &8• &f" + type.displayName()
                            + " &7— " + type.ability()
                            + " &8| &7base &f" + settings.chance(type, false) + "%"
                            + " &8| &6dourado &f" + settings.chance(type, true) + "%"));
                }
                sender.sendMessage(LEGACY.deserialize(" &8• &7cooldown &f"
                        + settings.cooldownMs() + "ms"));
                return true;
            }
            case "status" -> {
                sender.sendMessage(LEGACY.deserialize("&6NDSCommon &8— &7status"));
                sender.sendMessage(LEGACY.deserialize(" &8• &7API: &f"
                        + (plugin.settingsClient().configured() ? "configurada" : "desligada (config local)")
                        + " &8| &7última sync: &f" + plugin.lastSyncLabel()));
                if (!plugin.settingsClient().lastError().isBlank()) {
                    sender.sendMessage(LEGACY.deserialize(" &8• &cúltimo erro: &f"
                            + plugin.settingsClient().lastError()));
                }
                sender.sendMessage(LEGACY.deserialize(" &8• &7selas: &fnormal "
                        + plugin.settings().saddle(SaddleKind.NORMAL).speed() + "× &8/ &6ouro "
                        + plugin.settings().saddle(SaddleKind.GOLD).speed() + "× &8/ &b diamante "
                        + plugin.settings().saddle(SaddleKind.DIAMOND).speed() + "×"));
                return true;
            }
            default -> {
                sender.sendMessage(LEGACY.deserialize("&eUso: /ndscommon <recarregar|itens|montarias|status>"));
                return true;
            }
        }
    }

    @Override
    public List<String> onTabComplete(CommandSender sender, Command command, String alias, String[] args) {
        if (command.getName().equalsIgnoreCase("ndsgive")) {
            if (args.length == 1) {
                return filter(Bukkit.getOnlinePlayers().stream().map(Player::getName).toList(), args[0]);
            }
            if (args.length == 2) {
                return filter(plugin.items().ids(), args[1]);
            }
            if (args.length == 3) {
                return filter(List.of("1", "8", "16", "32", "64"), args[2]);
            }
            return List.of();
        }
        if (args.length == 1) {
            return filter(List.of("recarregar", "itens", "montarias", "status"), args[0]);
        }
        return List.of();
    }

    private static List<String> filter(List<String> options, String prefix) {
        String needle = prefix.toLowerCase(Locale.ROOT);
        List<String> out = new ArrayList<>();
        for (String option : options) {
            if (option.toLowerCase(Locale.ROOT).startsWith(needle)) {
                out.add(option);
            }
        }
        return out;
    }
}
