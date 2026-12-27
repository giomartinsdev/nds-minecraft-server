package dev.giomartins.minecraft.chestsimprovements;

import java.util.ArrayList;
import java.util.List;
import org.bukkit.command.Command;
import org.bukkit.command.CommandExecutor;
import org.bukkit.command.CommandSender;
import org.bukkit.command.TabCompleter;

public final class ChestSimCommand implements CommandExecutor, TabCompleter {

    private final ChestSimPlugin plugin;

    public ChestSimCommand(ChestSimPlugin plugin) {
        this.plugin = plugin;
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        if (args.length == 0) {
            usage(sender);
            return true;
        }
        switch (args[0].toLowerCase()) {
            case "recarregar" -> {
                plugin.reloadPlugin();
                sender.sendMessage(ItemCatalog.text("&aNDSChestsImprovements recarregado."));
            }
            case "sync" -> {
                plugin.syncState();
                sender.sendMessage(ItemCatalog.text("&aSync solicitado."));
            }
            case "status" -> {
                StateStore store = plugin.store();
                sender.sendMessage(ItemCatalog.text("&eNDSChestsImprovements &7status:"));
                sender.sendMessage(ItemCatalog.text("&7API configurada: &f" + plugin.api().configured()));
                sender.sendMessage(ItemCatalog.text("&7Último sync OK: &f" + store.lastOk()));
                sender.sendMessage(ItemCatalog.text("&7Containers em cache: &f" + store.containers().size()));
            }
            default -> usage(sender);
        }
        return true;
    }

    private static void usage(CommandSender sender) {
        sender.sendMessage(ItemCatalog.text("&eUso: /ndschestsim <recarregar|sync|status>"));
    }

    @Override
    public List<String> onTabComplete(CommandSender sender, Command command, String alias, String[] args) {
        List<String> out = new ArrayList<>();
        if (args.length == 1) {
            for (String s : List.of("recarregar", "sync", "status")) {
                if (s.startsWith(args[0].toLowerCase())) {
                    out.add(s);
                }
            }
        }
        return out;
    }
}
