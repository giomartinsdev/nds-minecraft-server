package dev.giomartins.minecraft.chestsimprovements;

import java.util.ArrayList;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.CommandExecutor;
import org.bukkit.command.CommandSender;
import org.bukkit.command.TabCompleter;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;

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
                sender.sendMessage(ItemCatalog.text("&7Pipes em cache: &f" + store.pipes().size()));
            }
            case "give" -> {
                if (args.length < 3) {
                    usage(sender);
                    return true;
                }
                Player target = Bukkit.getPlayerExact(args[1]);
                if (target == null) {
                    sender.sendMessage(ItemCatalog.text("&cJogador não encontrado: " + args[1]));
                    return true;
                }
                String id = args[2];
                if (!plugin.items().exists(id)) {
                    sender.sendMessage(ItemCatalog.text("&cItem desconhecido: " + id));
                    return true;
                }
                int amount = 1;
                if (args.length >= 4) {
                    try {
                        amount = Math.max(1, Math.min(64, Integer.parseInt(args[3])));
                    } catch (NumberFormatException ignored) {
                    }
                }
                ItemStack stack = plugin.items().create(id, amount);
                target.getInventory().addItem(stack);
                sender.sendMessage(ItemCatalog.text("&aEntregue &f" + amount + "x " + id + " &apara " + target.getName() + "."));
            }
            default -> usage(sender);
        }
        return true;
    }

    private static void usage(CommandSender sender) {
        sender.sendMessage(ItemCatalog.text("&eUso: /ndschestsim <recarregar|sync|status|give <jogador> <item> [qtd]>"));
    }

    @Override
    public List<String> onTabComplete(CommandSender sender, Command command, String alias, String[] args) {
        List<String> out = new ArrayList<>();
        if (args.length == 1) {
            for (String s : List.of("recarregar", "sync", "status", "give")) {
                if (s.startsWith(args[0].toLowerCase())) {
                    out.add(s);
                }
            }
        } else if (args.length == 2 && args[0].equalsIgnoreCase("give")) {
            for (Player p : Bukkit.getOnlinePlayers()) {
                if (p.getName().toLowerCase().startsWith(args[1].toLowerCase())) {
                    out.add(p.getName());
                }
            }
        } else if (args.length == 3 && args[0].equalsIgnoreCase("give")) {
            for (String id : plugin.items().ids()) {
                if (id.startsWith(args[2].toLowerCase())) {
                    out.add(id);
                }
            }
        }
        return out;
    }
}
