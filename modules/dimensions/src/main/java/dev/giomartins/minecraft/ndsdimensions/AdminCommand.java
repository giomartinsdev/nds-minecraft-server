package dev.giomartins.minecraft.ndsdimensions;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.command.Command;
import org.bukkit.command.CommandExecutor;
import org.bukkit.command.CommandSender;
import org.bukkit.command.TabCompleter;
import org.bukkit.entity.Player;
import org.jetbrains.annotations.NotNull;

/** /ndsdim setnpc|setspawn|reload|kick. */
final class AdminCommand implements CommandExecutor, TabCompleter {

    private static final String ADMIN = "ndsdimensions.admin";

    private final NdsDimensionsPlugin plugin;

    AdminCommand(NdsDimensionsPlugin plugin) {
        this.plugin = plugin;
    }

    @Override
    public boolean onCommand(@NotNull CommandSender sender, @NotNull Command command,
                             @NotNull String label, String @NotNull [] args) {
        if (!sender.hasPermission(ADMIN)) {
            sender.sendMessage(Text.component("&cVocê não tem permissão para isso."));
            return true;
        }
        if (args.length == 0) {
            usage(sender);
            return true;
        }
        switch (args[0].toLowerCase(Locale.ROOT)) {
            case "setnpc" -> setNpc(sender);
            case "setspawn" -> setSpawn(sender, args);
            case "reload" -> plugin.reloadDimensionsConfig(message -> reply(sender, message));
            case "kick" -> kick(sender, args);
            default -> usage(sender);
        }
        return true;
    }

    private void setNpc(CommandSender sender) {
        if (!(sender instanceof Player player)) {
            reply(sender, "&cUse este comando em jogo.");
            return;
        }
        Location location = player.getLocation();
        DimensionSettings settings = plugin.settings();
        DimensionSettings.Npc npc = new DimensionSettings.Npc(
                location.getWorld().getName(),
                location.getX(), location.getY(), location.getZ(),
                location.getYaw(), location.getPitch(),
                settings.npc().name());
        plugin.moveNpc(npc);
        reply(sender, String.format(Locale.ROOT,
                "&aGuardião das Dimensões posicionado em %s (%.2f, %.2f, %.2f), yaw %.1f.",
                location.getWorld().getName(), location.getX(), location.getY(),
                location.getZ(), location.getYaw()));
    }

    private void setSpawn(CommandSender sender, String[] args) {
        if (!(sender instanceof Player player)) {
            reply(sender, "&cUse este comando em jogo.");
            return;
        }
        if (args.length < 2) {
            reply(sender, "&cUso: /ndsdim setspawn <nether|end|main>");
            return;
        }
        String dimension = args[1].toLowerCase(Locale.ROOT);
        if (!dimension.equals(DimensionSettings.MAIN)
                && !dimension.equals(DimensionSettings.NETHER)
                && !dimension.equals(DimensionSettings.END)) {
            reply(sender, "&cDimensão inválida. Use main, nether ou end.");
            return;
        }
        Location location = player.getLocation();
        DimensionSettings.Spawn spawn = new DimensionSettings.Spawn(
                location.getWorld().getName(),
                location.getX(), location.getY(), location.getZ(),
                location.getYaw(), location.getPitch());
        plugin.setSpawn(dimension, spawn, message -> reply(sender, message));
    }

    private void kick(CommandSender sender, String[] args) {
        if (args.length < 2) {
            reply(sender, "&cUso: /ndsdim kick <jogador>");
            return;
        }
        Player target = findOnlinePlayer(args[1]);
        if (target == null) {
            reply(sender, "&cJogador não encontrado online.");
            return;
        }
        if (!plugin.sessions().kick(target)) {
            reply(sender, "&eEsse jogador não tem ingresso ativo nem está no Nether/The End.");
            return;
        }
        reply(sender, "&aSessão encerrada e " + target.getName() + " enviado ao spawn.");
    }

    private static Player findOnlinePlayer(String query) {
        Player exact = Bukkit.getPlayerExact(query);
        if (exact != null) {
            return exact;
        }
        try {
            Player byId = Bukkit.getPlayer(UUID.fromString(query));
            if (byId != null) {
                return byId;
            }
        } catch (IllegalArgumentException ignored) {
            // Not a UUID; fall through to name match.
        }
        for (Player online : Bukkit.getOnlinePlayers()) {
            if (online.getName().equalsIgnoreCase(query)) {
                return online;
            }
        }
        return null;
    }

    private void usage(CommandSender sender) {
        reply(sender, "&eUso: /ndsdim <setnpc|setspawn <nether|end|main>|reload|kick <jogador>>");
    }

    private static void reply(CommandSender sender, String message) {
        if (sender == null) {
            return;
        }
        if (Bukkit.isPrimaryThread()) {
            sender.sendMessage(Text.component(message));
            return;
        }
        Bukkit.getScheduler().runTask(
                Bukkit.getPluginManager().getPlugin("NDSDimensions"),
                () -> sender.sendMessage(Text.component(message)));
    }

    @Override
    public List<String> onTabComplete(@NotNull CommandSender sender, @NotNull Command command,
                                      @NotNull String alias, String @NotNull [] args) {
        if (!sender.hasPermission(ADMIN)) {
            return List.of();
        }
        if (args.length == 1) {
            return filter(List.of("setnpc", "setspawn", "reload", "kick"), args[0]);
        }
        if (args.length == 2 && args[0].equalsIgnoreCase("setspawn")) {
            return filter(List.of("main", "nether", "end"), args[1]);
        }
        if (args.length == 2 && args[0].equalsIgnoreCase("kick")) {
            List<String> names = new ArrayList<>();
            for (Player online : Bukkit.getOnlinePlayers()) {
                names.add(online.getName());
            }
            return filter(names, args[1]);
        }
        return List.of();
    }

    private static List<String> filter(List<String> options, String prefix) {
        String needle = prefix == null ? "" : prefix.toLowerCase(Locale.ROOT);
        List<String> out = new ArrayList<>();
        for (String option : options) {
            if (option.toLowerCase(Locale.ROOT).startsWith(needle)) {
                out.add(option);
            }
        }
        return out;
    }
}
