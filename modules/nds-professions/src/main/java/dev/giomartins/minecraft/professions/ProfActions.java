package dev.giomartins.minecraft.professions;

import java.nio.file.Files;
import java.nio.file.Path;
import java.sql.SQLException;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.OfflinePlayer;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;

/**
 * Everything the menu and the staff door need, with no command of its own.
 *
 * <p>Why the command is gone: Bukkit exposes every registered command as
 * {@code <plugin>:<label>} in tab-complete, so {@code prof} showed up as
 * {@code ndsprofessions:prof} — a word nobody asked for, visible to every
 * player. The menu is the only interface a player needs, and it reaches this
 * class through {@link NdsProfessionsPlugin#professionApply}.
 *
 * <p>Two doors, and the split is the permission split:
 * <ul>
 *   <li>{@link #player} — what a menu click can do: choose, and change (which
 *       loses the level). The menu asks for typed confirmation before the
 *       change, so there is no second "confirmar" step here.</li>
 *   <li>{@link #admin} — the ops that have no screen and belong to staff:
 *       define and reset another player's profession, import the old plugin's
 *       database, reload. Reached only through {@code /ndsa profissao}.</li>
 * </ul>
 *
 * <p>Both return the message lines instead of sending them: this jar does not
 * own the chat. The caller decides what to do with the text.
 */
final class ProfActions {

    private final NdsProfessionsPlugin plugin;
    private final Professions professions;

    ProfActions(NdsProfessionsPlugin plugin, Professions professions) {
        this.plugin = plugin;
        this.professions = professions;
    }

    /* --------------------------------------------------------------- player */

    /**
     * A menu click that changes a profession. Returns the lines to show.
     *
     * <p>{@code action} is the verb the menu sends ({@code escolher},
     * {@code trocar}) and {@code ref} is the profession id. An unknown verb
     * returns nothing: the menu never sends one, and inventing a message for it
     * would be noise.
     */
    List<String> player(Player player, String action, String ref) {
        return switch (action.toLowerCase(Locale.ROOT)) {
            case "escolher" -> escolher(player, ref);
            case "trocar" -> trocar(player, ref);
            default -> List.of();
        };
    }

    private List<String> escolher(Player player, String ref) {
        if (ref == null || ref.isBlank()) {
            return List.of("§eEscolha uma: §f" + ids() + "§e.");
        }
        PlayerData data = professions.get(player.getUniqueId(), player.getName());
        if (data.mainProfId() != null) {
            // Choosing twice is a change, and a change loses the level. Saying so
            // here is what keeps "trocar" the ONLY destructive path.
            return List.of(
                    "§7Você já é §f" + Professions.nameOf(data.mainProfId())
                            + "§7 nível §f" + data.mainLevel() + "§7.",
                    "§7Para mudar (e perder o progresso), use §fTrocar de profissão§7 no menu.");
        }
        String applied = professions.setMain(player.getUniqueId(), player.getName(), ref);
        if (applied == null) {
            return List.of("§cNão existe a profissão §f" + ref + "§c. Opções: §f" + ids() + "§c.");
        }
        return List.of(
                "§aPronto! Você agora é §f" + Professions.nameOf(applied) + "§a.",
                "§7Trabalhe para subir de nível: as habilidades abrem nos níveis 10, 15 e 25.");
    }

    /**
     * The destructive change.
     *
     * <p>No confirmation step here on purpose: the menu asks in chat first (the
     * API's prompt), and the click that carries the answer is already the "sim".
     * A second "confirmar" would be the same question twice.
     */
    private List<String> trocar(Player player, String ref) {
        Catalog.Profession target = ref == null ? null : Catalog.mainProfession(ref);
        if (target == null) {
            return List.of("§cNão existe a profissão §f" + ref + "§c. Opções: §f" + ids() + "§c.");
        }
        professions.reset(player.getUniqueId(), player.getName());
        professions.setMain(player.getUniqueId(), player.getName(), target.id());
        return List.of("§aPronto: §f" + target.name()
                + "§a, nível 1. O progresso anterior foi apagado.");
    }

    /* ---------------------------------------------------------------- admin */

    /**
     * The staff operations. {@code verbs}: {@code definir <jogador> <profissão>
     * [nível]}, {@code nivel <jogador> <nível>}, {@code resetar <jogador>},
     * {@code ver [jogador]}, {@code trilha [jogador]}, {@code efeitos
     * [jogador]}, {@code ranking}, {@code xp ...}, {@code importar},
     * {@code recarregar}, and no verb for the help.
     *
     * <p>{@code CommandSender}, not {@code Player}: the console has no player and
     * fixing an offline player's profession is exactly the case that needs it.
     * {@code ver} without an argument is the only verb that requires one.
     */
    List<String> admin(CommandSender staff, String verb, String... args) {
        if (verb == null || verb.isBlank()) {
            return help();
        }
        return switch (verb.toLowerCase(Locale.ROOT)) {
            case "ver" -> ver(staff, args);
            case "trilha" -> trilha(staff, args);
            case "efeitos" -> efeitos(staff, args);
            case "ranking" -> ranking();
            case "definir" -> definir(args);
            case "nivel", "nível", "level" -> nivel(args);
            case "resetar" -> resetar(args);
            case "darxp", "addxp" -> xp(args, true);
            case "tirarxp", "removexp" -> xp(args, false);
            case "cap", "limite" -> cap(args);
            case "xp", "taxa", "rate" -> xpCommand(args);
            case "importar" -> importar();
            case "recarregar" -> recarregar();
            default -> help();
        };
    }

    private List<String> ver(CommandSender staff, String[] args) {
        String target = args.length > 0 ? args[0]
                : staff instanceof Player player ? player.getName() : null;
        if (target == null) {
            return List.of("§cUse §f/ndsa profissao ver <jogador> §cno console.");
        }
        Map<String, Object> snapshot = professions.snapshotByName(target);
        if (snapshot == null) {
            snapshot = fromDisk(target);
        }
        if (snapshot == null) {
            return List.of("§cNão achei a profissão de §f" + target + "§c.");
        }
        return List.of(describe(snapshot));
    }

    /** The trail of an ONLINE player: which nodes are unlocked right now. */
    private List<String> trilha(CommandSender staff, String[] args) {
        Player target = args.length > 0 ? Bukkit.getPlayerExact(args[0])
                : staff instanceof Player player ? player : null;
        if (target == null) {
            return List.of("§cA trilha só mostra jogador online: §f/ndsa profissao trilha <jogador>");
        }
        Catalog.Profession profession = professions.mainOf(target.getUniqueId());
        if (profession == null) {
            return List.of("§7" + target.getName() + " não tem profissão.");
        }
        int level = professions.mainLevel(target.getUniqueId());
        List<String> out = new ArrayList<>();
        out.add("§6§lTrilha de " + target.getName() + " §8— §f" + profession.name()
                + " §7nível §f" + level);
        for (Ability ability : profession.trail()) {
            out.add((ability.level() <= level ? "§a✔ " : "§8✖ ")
                    + "§7nível " + ability.level() + " §f" + ability.name()
                    + " §8— §7" + ability.description());
        }
        return out;
    }

    private List<String> ranking() {
        List<String> out = new ArrayList<>();
        out.add("§6§lProfissões do servidor");
        List<Map<String, Object>> rows = professions.ranking();
        if (rows.isEmpty()) {
            out.add("§7Ninguém escolheu uma profissão ainda.");
            return out;
        }
        int position = 1;
        for (Map<String, Object> row : rows) {
            out.add("§e" + position++ + ". §f" + row.get("name")
                    + " §7" + Professions.nameOf(String.valueOf(row.get("main_id")))
                    + " §8nível §f" + row.get("main_level"));
        }
        return out;
    }

    private List<String> definir(String[] args) {
        if (args.length < 2) {
            return List.of("§cUso: §f/ndsa profissao definir <jogador> <profissão> [nível]");
        }
        Integer level = null;
        if (args.length >= 3) {
            level = parseLevel(args[2]);
            if (level == null) {
                return List.of("§cNível inválido: §f" + args[2] + "§c. Use 1 a "
                        + NdsProfessionsPlugin.MAX_LEVEL + ".");
            }
        }
        OfflinePlayer target = Bukkit.getOfflinePlayer(args[0]);
        String applied = professions.setMain(target.getUniqueId(), args[0], args[1]);
        if (applied == null) {
            return List.of("§cNão existe a profissão §f" + args[1] + "§c. Opções: §f"
                    + ids() + "§c.");
        }
        int finalLevel = level == null
                ? professions.mainLevel(target.getUniqueId())
                : professions.setLevel(target.getUniqueId(), args[0], level);
        refresh(target);
        return List.of("§a" + args[0] + " agora é §f" + Professions.nameOf(applied)
                + "§a, nível §f" + finalLevel + "§a.");
    }

    /**
     * Sets the level of an existing profession: the staff way of putting someone
     * on a trail node without paying the curve. Separate from {@code definir}
     * because it must not change (or reset) the profession.
     */
    private List<String> nivel(String[] args) {
        if (args.length < 2) {
            return List.of("§cUso: §f/ndsa profissao nivel <jogador> <nível>");
        }
        Integer level = parseLevel(args[1]);
        if (level == null) {
            return List.of("§cNível inválido: §f" + args[1] + "§c. Use 1 a "
                    + NdsProfessionsPlugin.MAX_LEVEL + ".");
        }
        OfflinePlayer target = Bukkit.getOfflinePlayer(args[0]);
        int applied = professions.setLevel(target.getUniqueId(), args[0], level);
        if (applied == 0) {
            return List.of("§c" + args[0] + " não tem profissão. Use §f"
                    + "/ndsa profissao definir " + args[0] + " <profissão> <nível>§c.");
        }
        refresh(target);
        return List.of("§aNível de §f" + args[0] + "§a agora é §f" + applied
                + "§a (XP zerado).");
    }

    /** The effects a level currently unlocks — what the test agent asserts on. */
    private List<String> efeitos(CommandSender staff, String[] args) {
        Player target = args.length > 0 ? Bukkit.getPlayerExact(args[0])
                : staff instanceof Player player ? player : null;
        if (target == null) {
            return List.of("§cSó jogador online: §f/ndsa profissao efeitos <jogador>");
        }
        Catalog.Profession profession = professions.mainOf(target.getUniqueId());
        if (profession == null) {
            return List.of("§7" + target.getName() + " não tem profissão.");
        }
        int level = professions.mainLevel(target.getUniqueId());
        List<String> out = new ArrayList<>();
        out.add("§6§lEfeitos de " + target.getName() + " §8— §f" + profession.name()
                + " §7nível §f" + level);
        List<Ability> unlocked = profession.unlocked(level);
        if (unlocked.isEmpty()) {
            out.add("§8nenhum nó desbloqueado ainda");
        }
        for (Ability ability : unlocked) {
            out.add("§a✔ §7" + ability.level() + " §f" + ability.name()
                    + " §8[" + ability.effect() + "]");
        }
        return out;
    }

    private static Integer parseLevel(String raw) {
        try {
            int level = Integer.parseInt(raw);
            return level < 1 || level > NdsProfessionsPlugin.MAX_LEVEL ? null : level;
        } catch (NumberFormatException e) {
            return null;
        }
    }

    /** Re-derives attribute effects for a target that is online right now. */
    private void refresh(OfflinePlayer target) {
        Player online = target.getPlayer();
        if (online != null) {
            plugin.refreshAbilities(online);
        }
    }

    private List<String> resetar(String[] args) {
        if (args.length < 1) {
            return List.of("§cUso: §f/ndsa profissao resetar <jogador>");
        }
        OfflinePlayer target = Bukkit.getOfflinePlayer(args[0]);
        professions.reset(target.getUniqueId(), args[0]);
        refresh(target);
        return List.of("§aProfissão de §f" + args[0] + "§a apagada.");
    }

    /**
     * The XP table editor — the owner's "nerf a trade without recompiling".
     *
     * <p>Three shapes, one verb:
     * <ul>
     *   <li>{@code xp reset} — every override goes back to the table's default;</li>
     *   <li>{@code xp <profissão>} — the activities of that trade and what each
     *       pays today;</li>
     *   <li>{@code xp <profissão> <atividade> <valor|reset>} — change or reset
     *       one row.</li>
     * </ul>
     *
     * <p>The activity is the stable KEY ({@code tronco}, {@code ferro_ouro}),
     * not the sentence: the key survives a wording change, and the listing shows
     * both so the admin never has to guess.
     */
    private List<String> xpCommand(String[] args) {
        if (args.length == 1 && args[0].equalsIgnoreCase("reset")) {
            int removed = professions.resetAllXp();
            return List.of("§aTodas as taxas de XP voltaram ao padrão (§f"
                    + removed + "§a ajustes apagados).");
        }
        if (args.length < 1) {
            return List.of(
                    "§cUso: §f/ndsa profissao xp <profissão> §7— lista as atividades",
                    "§cUso: §f/ndsa profissao xp <profissão> <atividade> <valor|reset>",
                    "§cUso: §f/ndsa profissao xp reset §7— volta tudo ao padrão");
        }
        String professionId = Professions.normalize(args[0]);
        Catalog.Profession profession = Catalog.mainProfession(professionId);
        if (profession == null || XpTable.activities(professionId).isEmpty()) {
            return List.of("§cNão existe a profissão §f" + args[0] + "§c. Opções: §f"
                    + ids() + "§c.");
        }
        if (args.length == 1) {
            List<String> out = new ArrayList<>();
            out.add("§6§lXP de " + profession.name());
            for (XpTable.Activity activity : XpTable.activities(professionId)) {
                out.add("§e" + activity.key() + " §8— §f+"
                        + professions.xp(professionId, activity.key()) + " XP §7"
                        + activity.label() + " §8(padrão " + activity.xp() + ")");
            }
            return out;
        }
        XpTable.Activity activity = XpTable.find(professionId, args[1]);
        if (activity == null) {
            return List.of("§c" + profession.name() + " não tem a atividade §f" + args[1]
                    + "§c. Use §f/ndsa profissao xp " + professionId + "§c para ver as chaves.");
        }
        if (args.length == 2) {
            int current = professions.xp(professionId, activity.key());
            return List.of("§e" + profession.name() + " §8› §f" + activity.key()
                    + "§7: §f+" + current + " XP §7" + activity.label()
                    + " §8(padrão " + activity.xp() + ")");
        }
        if (args[2].equalsIgnoreCase("reset") || args[2].equalsIgnoreCase("padrao")
                || args[2].equalsIgnoreCase("padrão")) {
            int value = professions.resetXp(professionId, activity.key());
            return List.of("§a" + profession.name() + " §8› §f" + activity.key()
                    + "§a voltou ao padrão: §f+" + value + " XP§a.");
        }
        int value;
        try {
            value = Integer.parseInt(args[2]);
        } catch (NumberFormatException e) {
            return List.of("§cValor inválido: §f" + args[2] + "§c. Use um número de XP.");
        }
        if (value < 0) {
            return List.of("§cO valor não pode ser negativo.");
        }
        int applied = professions.setXp(professionId, activity.key(), value);
        return List.of("§a" + profession.name() + " §8› §f" + activity.key()
                + "§a agora paga §f+" + applied + " XP §7" + activity.label() + "§a.");
    }

    /**
     * Copies the old plugin's database. Idempotent: rows are re-saved by uuid, so
     * running it twice does not double anything.
     */
    private List<String> importar() {
        Path legacy = plugin.legacyDatabase();
        if (!Files.isRegularFile(legacy)) {
            return List.of(
                    "§cNão achei §f" + legacy + "§c.",
                    "§7O AdventureProfessions precisa ter rodado neste servidor.");
        }
        try {
            int imported = professions.importFrom(legacy);
            return List.of(
                    "§aImportados §f" + imported + "§a jogadores de §f"
                            + legacy.getFileName() + "§a.",
                    "§7Desligue o AdventureProfessions agora: dois plugins dando carisma "
                            + "dobram a progressão.");
        } catch (SQLException e) {
            return List.of("§cFalha ao importar: §f" + e.getMessage());
        }
    }

    private List<String> recarregar() {
        plugin.reloadConfig();
        plugin.loadProgressSettings();
        plugin.refreshDomainConfigNow();
        professions.flushAsync();
        return List.of("§aConfiguração recarregada e progresso gravado.");
    }

    private List<String> help() {
        return List.of(
                "§6§lProfissões §8— §7a interface do jogador é o §f/nds",
                "§e/ndsa profissao ver §7[§fjogador§7] §8— §7a profissão e o nível",
                "§e/ndsa profissao trilha §7[§fjogador§7] §8— §7as habilidades do nível",
                "§e/ndsa profissao efeitos §7[§fjogador§7] §8— §7só os efeitos ativos",
                "§e/ndsa profissao ranking §8— §7quem tem qual profissão",
                "§e/ndsa profissao definir §7<jogador> <profissão> [nível]",
                "§e/ndsa profissao nivel §7<jogador> <nível>",
                "§e/ndsa profissao darxp §7<jogador> <quantidade>",
                "§e/ndsa profissao tirarxp §7<jogador> <quantidade>",
                "§e/ndsa profissao xp §7<profissão> [atividade] [valor|reset]",
                "§e/ndsa profissao xp reset §8— §7todas as taxas ao padrão",
                "§e/ndsa profissao cap §7[0–" + NdsProfessionsPlugin.MAX_LEVEL
                        + "] §8— §70 desliga o limite",
                "§e/ndsa profissao resetar §7<jogador>",
                "§e/ndsa profissao importar §8— §7copia o banco do AdventureProfessions",
                "§e/ndsa profissao recarregar");
    }

    /* ----------------------------------------------------------------- text */

    private String describe(Map<String, Object> snapshot) {
        String mainId = String.valueOf(snapshot.get("main_id"));
        if (mainId.isEmpty() || mainId.equals("null")) {
            return "§7Sem profissão. Escolha no menu: §f/nds";
        }
        return "§f" + snapshot.get("name") + "§7: §e"
                + Professions.nameOf(mainId) + " §8nível §f"
                + snapshot.get("main_level") + " §8("
                + snapshot.get("main_xp") + "/"
                + snapshot.get("main_xp_required") + " XP)";
    }

    /**
     * The admin XP verbs. {@code give} adds, otherwise it takes.
     *
     * <p>Offline players are allowed on purpose: "controle de profissões de
     * todos" means the staff fixes someone who is not connected, and the store
     * already has the row. The name is resolved to the uuid on disk, never to
     * the synthetic uuid Bukkit invents for a name it has never seen.
     */
    private List<String> xp(String[] args, boolean give) {
        String verb = give ? "darxp" : "tirarxp";
        if (args.length < 2) {
            return List.of("§cUse §f/ndsa profissao " + verb
                    + " <jogador> <quantidade>§c.");
        }
        String name = args[0];
        int amount;
        try {
            amount = Integer.parseInt(args[1]);
        } catch (NumberFormatException e) {
            return List.of("§cQuantidade inválida: §f" + args[1] + "§c.");
        }
        if (amount <= 0) {
            return List.of("§cA quantidade precisa ser maior que zero.");
        }
        UUID uuid = resolveUuid(name);
        if (uuid == null) {
            return List.of("§cNão achei o jogador §f" + name + "§c.");
        }
        Map<String, Object> snapshot = professions.snapshot(uuid);
        if (snapshot == null) {
            snapshot = fromDisk(name);
        }
        if (snapshot == null || String.valueOf(snapshot.get("main_id")).isEmpty()) {
            return List.of("§7" + name + " ainda não tem profissão.");
        }
        int level = give
                ? professions.grantMainXp(uuid, name, amount)
                : professions.takeMainXp(uuid, name, amount);
        // The admin just moved the level: an attribute effect must follow now,
        // not on the next held-item change. The persistence write happens in
        // the background; blocking the tick to wait for the API/SQLite is what
        // the batched flush exists to avoid.
        Player online = Bukkit.getPlayer(uuid);
        if (online != null) {
            plugin.refreshAbilities(online);
        }
        professions.flushAsync();
        return List.of("§a" + (give ? "Dados" : "Removidos") + " §f" + amount
                + " de XP " + (give ? "para" : "de") + " §f" + name
                + "§a. Nível agora: §f" + level + "§a.");
    }

    /** The server-wide level ceiling; no argument just reports it. */
    private List<String> cap(String[] args) {
        if (args.length < 1) {
            int current = professions.capLevel();
            return List.of("§7Cap de nível: §f"
                    + (current <= 0 ? "desligado" : "nível " + current) + "§7.");
        }
        int value;
        try {
            value = Integer.parseInt(args[0]);
        } catch (NumberFormatException e) {
            return List.of("§cCap inválido: §f" + args[0] + "§c (0 a "
                    + NdsProfessionsPlugin.MAX_LEVEL + ").");
        }
        if (value < 0 || value > NdsProfessionsPlugin.MAX_LEVEL) {
            return List.of("§cO cap fica entre 0 e §f" + NdsProfessionsPlugin.MAX_LEVEL
                    + "§c (0 desliga).");
        }
        int applied = professions.setCap(value);
        if (professions.hasDomainCapOverride()) {
            String local = value <= 0 ? "desligado" : "nível " + value;
            String effective = applied <= 0 ? "desligado" : "nível " + applied;
            return List.of("§eCap local salvo em §f" + local
                    + "§e, mas a central de domínio está em §f" + effective + "§e.");
        }
        if (applied <= 0) {
            return List.of("§aCap desligado: o carisma volta a subir.");
        }
        return List.of("§aCap em §fnível " + applied
                + "§a: ninguém passa daí até você liberar.");
    }

    /** The uuid of a player, online or from the store, or null. */
    private UUID resolveUuid(String name) {
        Player online = Bukkit.getPlayerExact(name);
        if (online != null) {
            return online.getUniqueId();
        }
        try {
            for (PlayerData data : plugin.store().all()) {
                if (data.playerName() != null && data.playerName().equalsIgnoreCase(name)) {
                    return data.uuid();
                }
            }
        } catch (SQLException e) {
            plugin.getLogger().warning("professions: cannot resolve " + name + ": " + e);
        }
        OfflinePlayer offline = Bukkit.getOfflinePlayer(name);
        return offline.hasPlayedBefore() ? offline.getUniqueId() : null;
    }

    private Map<String, Object> fromDisk(String name) {
        try {
            for (PlayerData data : plugin.store().all()) {
                if (data.playerName().equalsIgnoreCase(name)) {
                    return data.snapshot();
                }
            }
        } catch (SQLException e) {
            plugin.getLogger().warning("professions: cannot read for " + name + ": " + e);
        }
        return null;
    }

    private static String ids() {
        List<String> out = new ArrayList<>();
        for (Catalog.Profession p : Catalog.mains().values()) {
            out.add(p.id());
        }
        return String.join(", ", out);
    }
}
