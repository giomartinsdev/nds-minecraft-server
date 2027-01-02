package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.ClickEvent;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextDecoration;
import org.bukkit.Bukkit;
import org.bukkit.OfflinePlayer;
import org.bukkit.command.Command;
import org.bukkit.command.CommandExecutor;
import org.bukkit.command.CommandSender;
import org.bukkit.command.PluginCommand;
import org.bukkit.command.TabCompleter;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;
import org.jetbrains.annotations.NotNull;

/**
 * The player and staff doors: {@code /nds} and {@code /ndsa}. Every screen is
 * rendered by the API; the plugin only owns the permission rule and dispatches
 * module capabilities registered through {@link NdsServices}.
 */
public final class NdsUiPlugin extends JavaPlugin implements CommandExecutor, TabCompleter {

    private static final String ADMIN_PERMISSION = ApiClient.ADMIN_PERMISSION;
    private static final String AI_PERMISSION = "nascerdosol.craude";

    private MenuSession session;

    @Override
    public void onEnable() {
        ApiClient api = NdsRuntime.api();
        PluginSettings settings = NdsRuntime.settings();
        StatsPort stats = NdsServices.get(StatsPort.class);
        VoiceSource voice = NdsServices.get(VoiceSource.class);
        session = new MenuSession(this, api, voice == null ? VoiceSource.none() : voice,
                settings, stats);
        NdsServices.register(SessionBridge.class, session);

        StoragePort storage = NdsServices.get(StoragePort.class);
        if (storage != null) {
            session.chest(storage);
            storage.backOpener(session::open);
        }
        DepositPort deposit = NdsServices.get(DepositPort.class);
        if (deposit != null) {
            session.tempChest(deposit);
        }

        getServer().getPluginManager().registerEvents(new MenuListener(session), this);
        getServer().getPluginManager().registerEvents(session.prompts(), this);

        PluginCommand nds = getCommand("nds");
        if (nds != null) {
            nds.setExecutor(this);
            nds.setTabCompleter(this);
        }
        PluginCommand ndsa = getCommand("ndsa");
        if (ndsa != null) {
            ndsa.setExecutor(this);
        }
        NdsRuntime.onReload(session::settings);
        getLogger().info("NDSUI ready; root menu = " + settings.rootScreen() + "; api = " + api);
    }

    @Override
    public void onDisable() {
        for (Player player : Bukkit.getOnlinePlayers()) {
            MenuHolder holder = MenuHolder.of(player.getOpenInventory().getTopInventory());
            if (holder != null) {
                player.closeInventory();
            }
            if (session != null) {
                session.forget(player.getUniqueId());
            }
        }
        if (session != null) {
            NdsServices.unregister(SessionBridge.class, session);
        }
        getServer().getScheduler().cancelTasks(this);
    }

    @Override
    public boolean onCommand(@NotNull CommandSender sender, @NotNull Command command,
                             @NotNull String label, @NotNull String[] args) {
        try {
            return run(sender, command.getName(), args);
        } catch (RuntimeException e) {
            getLogger().warning(command.getName() + " command failed: " + e);
            reply(sender, Component.text("Ocorreu um erro. Veja o log do servidor."));
            return true;
        }
    }

    @Override
    public List<String> onTabComplete(@NotNull CommandSender sender, @NotNull Command command,
                                     @NotNull String alias, @NotNull String[] args) {
        if (command.getName().equalsIgnoreCase("ndsa")) {
            return completeAdmin(sender, args);
        }
        if (!command.getName().equalsIgnoreCase("nds")) {
            return List.of();
        }
        if (args.length == 1) {
            String prefix = args[0].toLowerCase(Locale.ROOT);
            List<String> out = new ArrayList<>();
            for (String option : List.of("ai", "guild", "site", "web", "portal",
                    "refresh_chest", "refresh_shelf")) {
                if (option.startsWith(prefix)) {
                    out.add(option);
                }
            }
            return out;
        }
        if (args.length == 2 && args[0].equalsIgnoreCase("guild")) {
            GuildPort guild = NdsServices.get(GuildPort.class);
            return guild == null ? List.of() : guild.completions(args[1]);
        }
        return List.of();
    }

    private List<String> completeAdmin(CommandSender sender, String[] args) {
        if (args.length == 1) {
            String prefix = args[0].toLowerCase(Locale.ROOT);
            List<String> out = new ArrayList<>();
            for (String option : List.of("recarregar", "stats", "teste", "pendentes",
                    "destravar", "coracoes", "pets", "codec", "profissao", "dimensoes", "baus",
                    "site", "web", "portal")) {
                if (option.startsWith(prefix)) {
                    out.add(option);
                }
            }
            return out;
        }
        if (args.length >= 2
                && (args[0].equalsIgnoreCase("dimensoes") || args[0].equalsIgnoreCase("dimensions")
                        || args[0].equalsIgnoreCase("dim"))) {
            DimensionsPort dimensions = NdsServices.get(DimensionsPort.class);
            return dimensions == null ? List.of()
                    : dimensions.complete(sender, java.util.Arrays.copyOfRange(args, 1, args.length));
        }
        if (args.length >= 2
                && (args[0].equalsIgnoreCase("baus") || args[0].equalsIgnoreCase("chest")
                        || args[0].equalsIgnoreCase("chestsim"))) {
            ChestLockPort chestLock = NdsServices.get(ChestLockPort.class);
            return chestLock == null ? List.of()
                    : chestLock.complete(sender, java.util.Arrays.copyOfRange(args, 1, args.length));
        }
        return List.of();
    }

    private void reply(CommandSender sender, Component component) {
        if (sender instanceof Player player) {
            ActionBar.send(this, player, component);
        } else {
            sender.sendMessage(component);
        }
    }

    private boolean requireAdmin(CommandSender sender) {
        if (sender.hasPermission(ADMIN_PERMISSION)) {
            return true;
        }
        reply(sender, Component.text("Sem permissão."));
        return false;
    }

    private boolean run(CommandSender sender, String commandName, String[] args) {
        if (commandName.equals("ndsa")) {
            if (!requireAdmin(sender)) {
                return true;
            }
            return runAdmin(sender, args);
        }
        if (!sender.hasPermission("nascerdosol.use")) {
            reply(sender, Component.text("Sem permissão."));
            return true;
        }

        if (args.length > 0) {
            String sub = args[0].toLowerCase(Locale.ROOT);
            if (sub.equals("ai")) {
                if (!(sender instanceof Player player)) {
                    reply(sender, Component.text(
                            "O /nds ai responde no chat: use dentro do jogo."));
                    return true;
                }
                if (!player.hasPermission(AI_PERMISSION)) {
                    reply(sender, Component.text("O /nds ai está desligado para você."));
                    return true;
                }
                AiPort ai = NdsServices.get(AiPort.class);
                if (ai == null) {
                    reply(sender, Component.text("O assistente não está disponível agora."));
                    return true;
                }
                String[] question = args.length > 1
                        ? java.util.Arrays.copyOfRange(args, 1, args.length)
                        : new String[0];
                ai.run(player, question);
                return true;
            }
            if (sub.equals("guild")) {
                if (!(sender instanceof Player player)) {
                    reply(sender, Component.text(
                            "O chat da guilda é para jogadores: use dentro do jogo."));
                    return true;
                }
                if (args.length < 3) {
                    reply(sender, Component.text("Uso: /nds guild <tag> <mensagem>"));
                    return true;
                }
                GuildPort guild = NdsServices.get(GuildPort.class);
                if (guild == null) {
                    reply(sender, Component.text("O chat de guildas não está disponível agora."));
                    return true;
                }
                String tag = args[1];
                String text = String.join(" ", java.util.Arrays.copyOfRange(args, 2, args.length));
                guild.say(player, tag, text);
                return true;
            }
            if (sub.equals("site") || sub.equals("web") || sub.equals("portal")) {
                portalSite(sender, sender.hasPermission(ADMIN_PERMISSION));
                return true;
            }
            ContainerKind kind = switch (sub) {
                case "refresh_chest", "refreshchest" -> ContainerKind.STORAGE;
                case "refresh_shelf", "refreshshelf" -> ContainerKind.SHELF;
                default -> null;
            };
            if (kind == null) {
                reply(sender, Component.text(
                        "Uso: /nds [ai <pergunta>|guild <tag> <mensagem>|site|web|portal"
                                + "|refresh_chest|refresh_shelf]"));
                return true;
            }
            if (!(sender instanceof Player player)) {
                reply(sender, Component.text("Só um jogador recarrega o " + kind.label + "."));
                return true;
            }
            StoragePort storage = NdsServices.get(StoragePort.class);
            if (storage == null) {
                reply(sender, Component.text("O " + kind.label + " não está disponível agora."));
                return true;
            }
            ActionBar.send(this, player, storage.refresh(player, kind));
            return true;
        }

        if (!(sender instanceof Player player)) {
            reply(sender, Component.text(
                    "Só um jogador abre o menu. Do console: /ndsa teste"));
            return true;
        }
        PluginSettings current = NdsRuntime.settings();
        session.settings(current);
        session.openPortal(player, current.rootScreen());
        return true;
    }

    private boolean runAdmin(CommandSender sender, String[] args) {
        String sub = args.length > 0 ? args[0].toLowerCase(Locale.ROOT) : "";
        PluginSettings current = NdsRuntime.settings();
        if (sub.equals("site") || sub.equals("web") || sub.equals("portal")) {
            portalSite(sender, true);
            return true;
        }
        if (sub.equals("recarregar")) {
            NdsRuntime.reload();
            PluginSettings updated = NdsRuntime.settings();
            reply(sender, Component.text("Config recarregada. Menu raiz: "
                    + updated.rootScreen()));
            return true;
        }
        if (sub.equals("stats")) {
            statsCommand(sender, args);
            return true;
        }
        if (sub.equals("teste")) {
            session.selftest(line -> reply(sender, Component.text(line)));
            return true;
        }
        if (sub.equals("pendentes")) {
            pendingCommand(sender, args);
            return true;
        }
        if (sub.equals("destravar")) {
            unlockCommand(sender, args);
            return true;
        }
        if (sub.equals("coracoes") || sub.equals("hearts")) {
            heartsCommand(sender, args);
            return true;
        }
        if (sub.equals("pets")) {
            petsCommand(sender, args);
            return true;
        }
        if (sub.equals("codec")) {
            codecCheck(line -> reply(sender, Component.text(line)));
            return true;
        }
        if (sub.equals("profissao")) {
            String verb = args.length > 1 ? args[1] : "";
            String[] rest = args.length > 2
                    ? java.util.Arrays.copyOfRange(args, 2, args.length)
                    : new String[0];
            for (String text : session.professions().admin(sender, verb, rest)) {
                reply(sender, Renderer.text(text));
            }
            return true;
        }
        if (sub.equals("dimensoes") || sub.equals("dimensions") || sub.equals("dim")) {
            DimensionsPort dimensions = NdsServices.get(DimensionsPort.class);
            if (dimensions == null) {
                reply(sender, Component.text("O módulo de dimensões não está disponível agora."));
                return true;
            }
            String[] rest = args.length > 1
                    ? java.util.Arrays.copyOfRange(args, 1, args.length)
                    : new String[0];
            dimensions.handle(sender, rest);
            return true;
        }
        if (sub.equals("baus") || sub.equals("chest") || sub.equals("chestsim")) {
            ChestLockPort chestLock = NdsServices.get(ChestLockPort.class);
            if (chestLock == null) {
                reply(sender, Component.text("O módulo de baús não está disponível agora."));
                return true;
            }
            String[] rest = args.length > 1
                    ? java.util.Arrays.copyOfRange(args, 1, args.length)
                    : new String[0];
            chestLock.handle(sender, rest);
            return true;
        }
        if (!(sender instanceof Player player)) {
            reply(sender, Component.text(
                    "Só um jogador abre o painel. Do console: /ndsa teste"));
            return true;
        }
        session.settings(current);
        session.openPortal(player, Portal.ADMIN);
        return true;
    }

    /**
     * Sends the one-click portal link to the player.
     *
     * <p>Only a player can use the code (it is tied to their UUID and name), so
     * the console gets the same friendly refusal as the other in-game-only
     * commands. The request is async; messages are sent on the main thread and
     * never include the code in the log.
     *
     * <p>The code travels inside the link fragment, so the player clicks once and
     * lands logged in. Nothing to type, and the code never reaches the server
     * logs.
     */
    private void portalSite(CommandSender sender, boolean admin) {
        if (!(sender instanceof Player player)) {
            reply(sender, Component.text(
                    "O código do portal é para jogadores: use dentro do jogo."));
            return;
        }
        ApiClient api = NdsRuntime.api();
        if (api == null) {
            player.sendMessage(Component.text(
                    "Não consegui gerar o link agora. Tente de novo em instantes."));
            return;
        }
        Dto.Player who = new Dto.Player(player.getUniqueId().toString(), player.getName());
        api.portalLinkCode(who, admin).whenComplete((link, error) ->
                Bukkit.getScheduler().runTask(this, () -> {
                    if (!player.isOnline()) {
                        return;
                    }
                    if (error != null || link == null || link.loginUrl() == null
                            || link.loginUrl().isBlank()) {
                        getLogger().warning("Link do portal não gerado para "
                                + player.getName() + ": "
                                + (error == null ? "resposta vazia" : error.getMessage()));
                        player.sendMessage(Component.text(
                                "Não consegui gerar o link agora. Tente de novo em instantes."));
                        return;
                    }
                    player.sendMessage(portalLinkMessage(link.loginUrl(), player.getName()));
                }));
    }

    /**
     * The chat message: one gold, clickable line plus a hover hint.
     *
     * <p>The URL is the only thing that matters; printing the raw code next to it
     * was noise, because the code is already inside the link.
     */
    private static Component portalLinkMessage(String url, String nick) {
        return Component.text()
                .append(Component.text("Portal do Nascer do Sol: "))
                .append(Component.text("clique aqui para entrar")
                        .color(NamedTextColor.GOLD)
                        .decorate(TextDecoration.BOLD, TextDecoration.UNDERLINED)
                        .clickEvent(ClickEvent.openUrl(url))
                        .hoverEvent(HoverEvent.showText(Component.text()
                                .append(Component.text("Abrir o portal como " + nick + "\n"))
                                .append(Component.text("Link válido por 10 minutos, uso único.")
                                        .color(NamedTextColor.GRAY))
                                .build())))
                .append(Component.text(" (expira em 10 minutos)."))
                .build();
    }

    private void petsCommand(CommandSender sender, String[] args) {
        if (args.length < 3) {
            reply(sender, Component.text(
                    "Uso: /ndsa pets listar <jogador> | /ndsa pets soltar <jogador> <petID>"));
            return;
        }
        Player target = Bukkit.getPlayerExact(args[2]);
        if (target == null) {
            reply(sender, Component.text("Esse jogador precisa estar online."));
            return;
        }
        String verb = args[1].toLowerCase(Locale.ROOT);
        if (verb.equals("listar") || verb.equals("lista")) {
            for (String line : session.pets().ownedSummary(target)) {
                reply(sender, Renderer.text(line));
            }
            return;
        }
        if (verb.equals("soltar")) {
            if (args.length < 4) {
                reply(sender, Component.text("Qual pet? Use o id de /ndsa pets listar."));
                return;
            }
            for (String line : session.pets().adminRelease(target, args[3])) {
                reply(sender, Renderer.text(line));
            }
            return;
        }
        reply(sender, Component.text(
                "Uso: /ndsa pets listar <jogador> | /ndsa pets soltar <jogador> <petID>"));
    }

    private void heartsCommand(CommandSender sender, String[] args) {
        HeartsBridge hearts = session.hearts();
        if (!hearts.available()) {
            reply(sender, Component.text(
                    "O plugin NDSHearts não está instalado — não há corações neste servidor."));
            return;
        }
        String verb = args.length > 1 ? args[1].toLowerCase(Locale.ROOT) : "";
        if (verb.equals("recarregar") || verb.equals("reload")) {
            if (hearts.reload()) {
                reply(sender, Component.text(
                        "NDSHearts recarregado: catálogo, vida, passivos, receitas e preços."));
            } else {
                reply(sender, Component.text(
                        "O NDSHearts não respondeu ao reload. Veja o log do servidor."));
            }
            return;
        }
        if (verb.isEmpty()) {
            if (!(sender instanceof Player player)) {
                reply(sender, Component.text(
                        "Uso: /ndsa coracoes dar|tirar <jogador> <kind|tudo> | abrir <jogador> | recarregar"));
                return;
            }
            session.openAdminHearts(player);
            return;
        }
        if (verb.equals("dar") && args.length >= 4) {
            Player target = Bukkit.getPlayerExact(args[2]);
            if (target == null) {
                reply(sender, Component.text("Jogador online não encontrado: " + args[2]));
                return;
            }
            if (hearts.give(target, args[3])) {
                reply(sender, Component.text("Coração " + args[3] + " entregue a "
                        + target.getName() + "."));
            } else {
                reply(sender, Component.text("Coração desconhecido: " + args[3]
                        + ". Os kinds estão no config.yml do NDSHearts."));
            }
            return;
        }
        if ((verb.equals("tirar") || verb.equals("remover")) && args.length >= 4) {
            Player target = Bukkit.getPlayerExact(args[2]);
            if (target == null) {
                reply(sender, Component.text("Jogador online não encontrado: " + args[2]));
                return;
            }
            String kind = args[3].toLowerCase(Locale.ROOT);
            if (kind.equals("tudo") || kind.equals("todos") || kind.equals("all")) {
                int removed = hearts.takeAll(target);
                reply(sender, Component.text("Removidos " + Math.max(0, removed)
                        + " corações de " + target.getName() + "."));
                return;
            }
            if (hearts.take(target, kind)) {
                reply(sender, Component.text("Coração " + kind + " removido de "
                        + target.getName() + "."));
            } else {
                reply(sender, Component.text("O jogador não tem " + kind + " (ou o kind "
                        + "não existe)."));
            }
            return;
        }
        if (verb.equals("abrir") && args.length >= 3) {
            Player target = Bukkit.getPlayerExact(args[2]);
            if (target == null) {
                reply(sender, Component.text("Jogador online não encontrado: " + args[2]));
                return;
            }
            if (!(sender instanceof Player staff)) {
                reply(sender, Component.text(
                        "Só um jogador abre uma tela. Use dar|tirar do console."));
                return;
            }
            session.refreshHearts(staff, "hearts_admin:" + target.getName());
            return;
        }
        reply(sender, Component.text(
                "Uso: /ndsa coracoes [dar|tirar <jogador> <kind|tudo>] | abrir <jogador> | recarregar"));
    }

    private void pendingCommand(CommandSender sender, String[] args) {
        StoragePort storage = NdsServices.get(StoragePort.class);
        if (storage == null) {
            reply(sender, Component.text("O módulo de armazenamento não está disponível."));
            return;
        }
        String filter = args.length > 1 ? args[1].toLowerCase(Locale.ROOT) : "";
        List<String> lines = storage.pending();
        List<String> shown = lines.stream()
                .filter(line -> filter.isEmpty() || line.toLowerCase(Locale.ROOT).contains(filter))
                .toList();
        if (shown.isEmpty()) {
            reply(sender, Component.text(lines.isEmpty()
                    ? "Nenhum snapshot pendente: nenhum container está travado."
                    : "Nenhum snapshot pendente para \"" + args[1] + "\". " + lines.size()
                            + " no total; veja /ndsa pendentes."));
            return;
        }
        reply(sender, Component.text("Snapshots pendentes (" + shown.size() + "):"));
        for (String line : shown) {
            reply(sender, Component.text(" - " + line));
        }
        reply(sender, Component.text(
                "Para descartar um: /ndsa destravar <jogador> [bau|prateleira] confirmar"));
    }

    private void unlockCommand(CommandSender sender, String[] args) {
        StoragePort storage = NdsServices.get(StoragePort.class);
        if (storage == null) {
            reply(sender, Component.text("O módulo de armazenamento não está disponível."));
            return;
        }
        if (args.length < 2) {
            reply(sender, Component.text(
                    "Uso: /ndsa destravar <jogador|uuid> [bau|prateleira] confirmar"));
            return;
        }
        String target = args[1];
        boolean confirmed = false;
        ContainerKind kind = null;
        for (int i = 2; i < args.length; i++) {
            if (args[i].equalsIgnoreCase("confirmar")) {
                confirmed = true;
                continue;
            }
            ContainerKind parsed = ContainerKind.kindOf(args[i]);
            if (parsed == null) {
                reply(sender, Component.text("Container desconhecido: " + args[i]
                        + ". Use bau ou prateleira."));
                return;
            }
            kind = parsed;
        }
        if (kind == null) {
            kind = ContainerKind.STORAGE;
        }
        if (!confirmed) {
            String needle = target.toLowerCase(Locale.ROOT);
            List<String> affected = storage.pending().stream()
                    .filter(line -> line.toLowerCase(Locale.ROOT).contains(needle))
                    .toList();
            if (affected.isEmpty()) {
                reply(sender, Component.text("Nenhum snapshot pendente para \"" + target
                        + "\". Confirme mesmo assim para liberar o bloqueio (container: "
                        + kind.label + "). Confirme com: /ndsa destravar " + target + " "
                        + kindLabel(kind) + " confirmar"));
                return;
            }
            reply(sender, Component.text("Vai DESCARTAR o " + kind.label + " pendente de \""
                    + target + "\" — as alterações não salvas daquela sessão serão perdidas:"));
            for (String line : affected) {
                reply(sender, Component.text(" - " + line));
            }
            reply(sender, Component.text("Confirme com: /ndsa destravar " + target + " "
                    + kindLabel(kind) + " confirmar"));
            return;
        }
        reply(sender, Renderer.text(storage.unlock(target, kind)));
    }

    private static String kindLabel(ContainerKind kind) {
        return kind == ContainerKind.SHELF ? "prateleira" : "bau";
    }

    void codecCheck(java.util.function.Consumer<String> reply) {
        ItemStack original = new ItemStack(org.bukkit.Material.DIAMOND_SWORD, 1);
        var meta = original.getItemMeta();
        if (meta != null) {
            meta.displayName(Renderer.text("&6Espada do Alex"));
            meta.addEnchant(org.bukkit.enchantments.Enchantment.SHARPNESS, 5, true);
            original.setItemMeta(meta);
        }
        String data = ItemCodec.encode(original);
        if (data == null) {
            reply.accept("codec: encode devolveu null");
            return;
        }
        ItemStack decoded = ItemCodec.decode(data);
        if (decoded == null) {
            reply.accept("codec: decode devolveu null (payload " + data.length() + " bytes)");
            return;
        }
        int sharpness = decoded.getEnchantmentLevel(
                org.bukkit.enchantments.Enchantment.SHARPNESS);
        boolean sameType = decoded.getType() == original.getType();
        boolean sameName = ItemCodec.nameOf(decoded).equals(ItemCodec.nameOf(original));
        boolean sameAmount = decoded.getAmount() == 1;
        getLogger().info(String.format(
                "codec: payload=%dB type=%s(%s) name=%s(%s) sharpness=%d amount1=%s",
                data.length(), decoded.getType(), sameType, ItemCodec.nameOf(decoded),
                sameName, sharpness, sameAmount));
        reply.accept(sameType && sameName && sharpness == 5 && sameAmount
                ? "codec OK: tipo, nome, encantamento e 1 unidade sobreviveram."
                : "codec FALHOU: veja o log do servidor.");
    }

    private void statsCommand(CommandSender sender, String[] args) {
        OfflinePlayer target;
        if (args.length > 1) {
            target = Bukkit.getOfflinePlayer(args[1]);
            if (!target.hasPlayedBefore() && !target.isOnline()) {
                reply(sender, Component.text("Jogador desconhecido: " + args[1]));
                return;
            }
            if (!target.isOnline()) {
                getLogger().warning("/ndsa stats " + args[1]
                        + ": offline player, the read will block the main thread for some seconds.");
            }
        } else if (sender instanceof Player player) {
            target = player;
        } else {
            reply(sender, Component.text(
                    "Do console, informe o nome: /ndsa stats <jogador>"));
            return;
        }
        long started = System.nanoTime();
        Dto.Stats stats = session.readStats(target);
        long millis = (System.nanoTime() - started) / 1_000_000;
        getLogger().info(String.format(
                "stats %s (%dms, online=%s): time=%ds mobs=%d mined=%d used=%d deaths=%d pvp=%d dist=%dcm top_mob=%s(%d) top_block=%s(%d)",
                target.getName(), millis, target.isOnline(), stats.playSeconds(),
                stats.mobsKilled(), stats.blocksMined(), stats.itemsUsed(), stats.deaths(),
                stats.playersKilled(), stats.distanceCm(),
                stats.topMob(), stats.topMobCount(), stats.topBlock(), stats.topBlockCount()));
        getLogger().info(String.format(
                "stats %s rankings: mobs=%d %s | blocks=%d %s | items=%d %s",
                target.getName(), size(stats.mobs()), summarize(stats.mobs()),
                size(stats.blocks()), summarize(stats.blocks()),
                size(stats.items()), summarize(stats.items())));
        reply(sender, Component.text("Estatísticas de " + target.getName()
                + " no log do servidor (" + millis + "ms)."));
    }

    private static int size(List<Dto.StatLine> lines) {
        return lines == null ? 0 : lines.size();
    }

    private static String summarize(List<Dto.StatLine> lines) {
        if (lines == null || lines.isEmpty()) {
            return "(vazio)";
        }
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < Math.min(3, lines.size()); i++) {
            if (i > 0) {
                out.append(", ");
            }
            Dto.StatLine line = lines.get(i);
            out.append(line.name()).append('=').append(line.count())
                    .append(':').append(line.icon() == null ? "-" : line.icon());
        }
        return out.toString();
    }
}
