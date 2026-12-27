package dev.giomartins.minecraft.nascerdosol;

import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicBoolean;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.entity.Display;
import org.bukkit.entity.TextDisplay;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * O mural de avisos do servidor: um {@link TextDisplay} fixo no mundo que
 * desenha a entrada mais recente do changelog da API.
 *
 * <p>O plugin não guarda cópia: a cada minuto pergunta {@code GET /v1/changelog}
 * e regrava o texto da MESMA entidade. A entidade é marcada por PDC e
 * persistente, então um reload ou restart do plugin reencontra o mural em vez
 * de criar um segundo. Publicar continua sendo ato de admin pelo {@code /ndsa};
 * aqui só se lê.
 *
 * <p>Desligado no config = nenhum pedido à API e nenhuma entidade criada.
 */
final class ChangelogBoard {

    private static final String TAG = "changelog_board_v1";
    /** Cadência de atualização: publicar um aviso aparece no mural em até 1 minuto. */
    private static final long REFRESH_TICKS = 20L * 60;

    private static final Key GUI_FONT = Key.key("nascerdosol", "gui");
    /** Logo do servidor no resource pack (bitmap {@code U+E011}). */
    private static final String LOGO_GLYPH = "\uE011";

    private static final ZoneId BRAZIL = ZoneId.of("America/Sao_Paulo");
    private static final DateTimeFormatter DATE =
            DateTimeFormatter.ofPattern("dd/MM/yyyy 'às' HH:mm").withZone(BRAZIL);

    /** Fundo escuro suave (ARGB 0x66 ≈ 40%), legível sem parecer uma caixa sólida. */
    private static final Color BACKGROUND = Color.fromARGB(0x66, 0x0E, 0x11, 0x17);

    private final Plugin plugin;
    private final ApiClient api;
    private final NamespacedKey key;
    private final AtomicBoolean busy = new AtomicBoolean(false);

    private volatile PluginSettings settings;
    private BukkitTask pollTask;
    /** Última entrada recebida da API; null = nenhuma publicada. */
    private Dto.ChangelogEntry latest;
    /** false até a primeira resposta da API (mostra "Carregando..."). */
    private boolean loaded;
    /** true depois de ensure() nesta sessão, para só limpar o que existiu. */
    private boolean hadBoard;

    ChangelogBoard(Plugin plugin, ApiClient api, PluginSettings settings) {
        this.plugin = plugin;
        this.api = api;
        this.settings = settings;
        this.key = new NamespacedKey(plugin, TAG);
    }

    /** Aplica o config novo: liga/desliga o mural e reposiciona sem restart. */
    void settings(PluginSettings next) {
        this.settings = next;
        applySettings(next);
    }

    /** Primeiro acerto de config; roda no thread principal (onEnable). */
    void start() {
        applySettings(settings);
    }

    /** Cancela o timer no disable/reload do plugin. */
    void stop() {
        cancelPoll();
    }

    private void applySettings(PluginSettings current) {
        if (current == null || !current.changelogBoardEnabled()) {
            cancelPoll();
            removeBoard();
            return;
        }
        // The entity must exist before the first answer arrives; if the config
        // changes the spot, ensure() teleports the same tagged entity.
        ensure();
        if (pollTask == null) {
            poll();
            pollTask = Bukkit.getScheduler().runTaskTimerAsynchronously(
                    plugin, this::poll, REFRESH_TICKS, REFRESH_TICKS);
        } else {
            poll();
        }
    }

    /** Busca a entrada mais recente sem bloquear o tick. */
    private void poll() {
        PluginSettings current = settings;
        if (current == null || !current.changelogBoardEnabled() || !current.hasApi()) {
            return;
        }
        if (!busy.compareAndSet(false, true)) {
            return;
        }
        api.changelog().whenComplete((snapshot, error) -> {
            if (error != null || snapshot == null) {
                // Um erro de rede não apaga o que já está no mural: o próximo
                // minuto tenta de novo.
                busy.set(false);
                return;
            }
            try {
                Bukkit.getScheduler().runTask(plugin, () -> {
                    try {
                        apply(snapshot);
                    } finally {
                        busy.set(false);
                    }
                });
            } catch (RuntimeException disabled) {
                // Plugin desligando entre a resposta e o agendamento.
                busy.set(false);
            }
        });
    }

    private void apply(Dto.ChangelogSnapshot snapshot) {
        this.latest = snapshot == null ? null : snapshot.latest();
        this.loaded = true;
        ensure();
    }

    /** Cria ou reaproveita a única entidade marcada e redesenha o texto. */
    void ensure() {
        PluginSettings current = settings;
        if (current == null || !current.changelogBoardEnabled()) {
            return;
        }
        World world = Bukkit.getWorld(current.changelogBoardWorld());
        if (world == null) {
            plugin.getLogger().warning("Mural de avisos: mundo '"
                    + current.changelogBoardWorld() + "' não existe; mural não nasceu.");
            return;
        }
        Location target = new Location(world,
                current.changelogBoardX(), current.changelogBoardY(), current.changelogBoardZ(),
                current.changelogBoardYaw(), current.changelogBoardPitch());
        // Carrega o chunk alvo antes de procurar: a entidade persistente mora
        // nele e procurar só chunks carregados criaria uma duplicata.
        world.getChunkAt(target).load();

        List<TextDisplay> found = new ArrayList<>();
        for (World candidate : Bukkit.getWorlds()) {
            for (TextDisplay display : candidate.getEntitiesByClass(TextDisplay.class)) {
                if (isBoard(display)) {
                    found.add(display);
                }
            }
        }
        TextDisplay board;
        if (found.isEmpty()) {
            board = world.spawn(target, TextDisplay.class);
        } else {
            board = found.get(0);
            for (int i = 1; i < found.size(); i++) {
                found.get(i).remove();
            }
            if (!samePlace(board.getLocation(), target)) {
                board.teleport(target);
            }
        }
        configure(board);
        hadBoard = true;
        board.text(render(latest, loaded));
    }

    private void configure(TextDisplay board) {
        board.setPersistent(true);
        board.setInvulnerable(true);
        board.setGravity(false);
        board.setSilent(true);
        board.setBillboard(Display.Billboard.FIXED);
        board.setDefaultBackground(false);
        board.setBackgroundColor(BACKGROUND);
        board.setTextOpacity((byte) 255);
        board.setShadowed(false);
        board.setSeeThrough(false);
        board.setLineWidth(200);
        board.setAlignment(TextDisplay.TextAlignment.CENTER);
        board.getPersistentDataContainer().set(key, PersistentDataType.BYTE, (byte) 1);
    }

    private boolean isBoard(TextDisplay display) {
        return display.getPersistentDataContainer().has(key, PersistentDataType.BYTE);
    }

    private void removeBoard() {
        if (!hadBoard) {
            return;
        }
        for (World candidate : Bukkit.getWorlds()) {
            for (TextDisplay display : candidate.getEntitiesByClass(TextDisplay.class)) {
                if (isBoard(display)) {
                    display.remove();
                }
            }
        }
        hadBoard = false;
        loaded = false;
        latest = null;
    }

    private static boolean samePlace(Location a, Location b) {
        return a.getWorld() != null && a.getWorld().equals(b.getWorld())
                && a.getX() == b.getX() && a.getY() == b.getY() && a.getZ() == b.getZ()
                && a.getYaw() == b.getYaw() && a.getPitch() == b.getPitch();
    }

    private void cancelPoll() {
        if (pollTask != null) {
            pollTask.cancel();
            pollTask = null;
        }
    }

    /**
     * Monta o texto do mural: cabeçalho fixo com o logo, a data, o título e o
     * corpo da entrada mais recente. Sem links clicáveis, como todo TAB/placar.
     */
    static Component render(Dto.ChangelogEntry entry, boolean loaded) {
        List<Component> lines = new ArrayList<>();
        lines.add(Component.empty()
                .append(Component.text(LOGO_GLYPH).font(GUI_FONT).color(NamedTextColor.WHITE))
                .append(Renderer.text(" &6&lAVISOS&8/&f&lCHANGELOG")));
        lines.add(Renderer.text("&8&m--------------------"));
        if (!loaded) {
            lines.add(Renderer.text("&7Carregando avisos..."));
        } else if (entry == null) {
            lines.add(Renderer.text("&7Nenhum aviso no momento."));
        } else {
            String date = formatDate(entry.createdAt());
            if (!date.isBlank()) {
                lines.add(Renderer.text("&e" + date));
            }
            String title = entry.title() == null ? "" : entry.title().strip();
            if (!title.isEmpty()) {
                lines.add(Renderer.text("&f&l" + title));
            }
            String body = entry.body() == null ? "" : entry.body().strip();
            if (!body.isEmpty()) {
                lines.add(Component.empty());
                for (String raw : body.split("\\R", -1)) {
                    String line = raw.stripTrailing();
                    lines.add(line.isEmpty() ? Component.empty() : Renderer.text("&7" + line));
                }
            }
            String author = entry.authorName() == null ? "" : entry.authorName().strip();
            if (!author.isEmpty()) {
                lines.add(Component.empty());
                lines.add(Renderer.text("&8por &7" + author));
            }
        }
        Component text = Component.empty();
        for (int i = 0; i < lines.size(); i++) {
            if (i > 0) {
                text = text.append(Component.newline());
            }
            text = text.append(lines.get(i));
        }
        return text;
    }

    static String formatDate(String raw) {
        if (raw == null || raw.isBlank()) {
            return "";
        }
        String value = raw.trim();
        try {
            return DATE.format(OffsetDateTime.parse(value).atZoneSameInstant(BRAZIL));
        } catch (RuntimeException ignored) {
            try {
                return DATE.format(Instant.parse(value).atZone(BRAZIL));
            } catch (RuntimeException ignoredAgain) {
                return value;
            }
        }
    }
}
