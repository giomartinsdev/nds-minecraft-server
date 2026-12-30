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
 * The server notice board: a fixed {@link TextDisplay} in the world that draws
 * the latest entry from the API changelog.
 *
 * <p>The plugin keeps no copy: every minute it asks {@code GET /v1/changelog}
 * and rewrites the text of the SAME entity. The entity is tagged by PDC and
 * persistent, so a plugin reload or restart finds the board again instead of
 * creating a second one. Publishing remains an admin action through {@code /ndsa};
 * here it only reads.
 *
 * <p>Disabled in config = no API request and no entity created.
 */
public final class ChangelogBoard {

    private static final String TAG = "changelog_board_v1";
    /** Refresh interval: publishing a notice makes it appear on the board within 1 minute. */
    private static final long REFRESH_TICKS = 20L * 60;

    private static final Key GUI_FONT = Key.key("nascerdosol", "gui");
    /** Server logo in the resource pack (bitmap {@code U+E011}). */
    private static final String LOGO_GLYPH = "\uE011";

    private static final ZoneId BRAZIL = ZoneId.of("America/Sao_Paulo");
    private static final DateTimeFormatter DATE =
            DateTimeFormatter.ofPattern("dd/MM/yyyy 'às' HH:mm").withZone(BRAZIL);

    /** Soft dark background (ARGB 0x66 ≈ 40%), readable without looking like a solid box. */
    private static final Color BACKGROUND = Color.fromARGB(0x66, 0x0E, 0x11, 0x17);

    private final Plugin plugin;
    private final ApiClient api;
    private final NamespacedKey key;
    private final AtomicBoolean busy = new AtomicBoolean(false);

    private volatile PluginSettings settings;
    private BukkitTask pollTask;
    /** Latest entry received from the API; null = none published. */
    private Dto.ChangelogEntry latest;
    /** false until the first API response (shows "Carregando..."). */
    private boolean loaded;
    /** true after ensure() in this session, so only what existed is cleaned up. */
    private boolean hadBoard;

    public ChangelogBoard(Plugin plugin, ApiClient api, PluginSettings settings) {
        this.plugin = plugin;
        this.api = api;
        this.settings = settings;
        this.key = NdsKeys.of(TAG);
    }

    /** Applies the new config: enables/disables the board and repositions without restart. */
    public void settings(PluginSettings next) {
        this.settings = next;
        applySettings(next);
    }

    /** First config sync; runs on the main thread (onEnable). */
    public void start() {
        applySettings(settings);
    }

    /** Cancela o timer no disable/reload do plugin. */
    public void stop() {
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

    /** Fetches the latest entry without blocking the tick. */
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
                // A network error does not erase what is already on the board: the next
                // minute tries again.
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
                // Plugin shutting down between the response and the scheduling.
                busy.set(false);
            }
        });
    }

    private void apply(Dto.ChangelogSnapshot snapshot) {
        this.latest = snapshot == null ? null : snapshot.latest();
        this.loaded = true;
        ensure();
    }

    /** Creates or reuses the single tagged entity and redraws the text. */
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
        // Loads the target chunk before searching: the persistent entity lives
        // in it, and searching only loaded chunks would create a duplicate.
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
     * Builds the board text: fixed header with the logo, the date, the title and
     * the body of the latest entry. No clickable links, like every TAB/sidebar.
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
