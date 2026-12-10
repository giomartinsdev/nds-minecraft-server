package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Deque;
import java.util.HashMap;
import java.util.Iterator;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Sound;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * The live notices: what happened to each online player, pushed to the action
 * bar every few seconds.
 *
 * <p>This is the "SSE for Minecraft" the API cannot reach by itself: Paper has
 * no server-push channel, so the plugin asks. The cursor — "the last instant I
 * already showed" — lives HERE, in memory, not in Postgres. The feed route is a
 * pure read: reading it never marks the inbox as read, and a restart replays at
 * most a few seconds of notices.
 *
 * <p>One poll, one batch: the whole online roster travels together, exactly like
 * the wallet aggregate the sidebar drains. A request per player would multiply
 * the round trip by how many people are connected.
 *
 * <p>The answer is drawn on the MAIN thread (an action bar is a client packet),
 * and the queue is per player so three things that happened at once do not
 * overwrite each other in the same tick.
 */
final class NotificationFeed {

    /**
     * Three seconds: fast enough to feel live, slow enough to be a cheap poll —
     * and long enough that each notice stays on the action bar before the next
     * one replaces it (one notice per poll).
     */
    private static final long POLL_TICKS = 60L;

    /** How many event ids one player's dedupe ring remembers. */
    private static final int SEEN_LIMIT = 256;

    /** The action bar is one line; beyond this the detail is cut with an ellipsis. */
    private static final int LINE_LIMIT = 64;

    /**
     * O tipo do chat de guilda. Ele não é um aviso de tela: a linha vai para o
     * chat de verdade, e só para quem é membro (o API já filtrou).
     */
    static final String KIND_GUILD_CHAT = "guild_chat";

    private final Plugin plugin;
    private final ApiClient api;
    /**
     * The same portrait the menu sends. The mission on the action bar has to be
     * the mission of the screen — re-reading Paper with another TTL here would
     * let the two disagree on the same tick.
     */
    private final StatsCache stats;
    /** Guards against two overlapping ticks: a slow answer must not stack. */
    private boolean busy;

    /** Per player: the instant of the last notice shown, as the API sent it. */
    private final Map<UUID, String> cursors = new HashMap<>();
    /** Per player: notices waiting their three seconds on the action bar. */
    private final Map<UUID, Deque<Dto.NotificationEvent>> queues = new HashMap<>();
    /** Per player: ids already queued, so a boundary event is not shown twice. */
    private final Map<UUID, Set<String>> seen = new HashMap<>();
    /** Per player: the inbox badge, read by the sidebar. */
    private final Map<UUID, Integer> unread = new HashMap<>();

    NotificationFeed(Plugin plugin, ApiClient api, StatsCache stats) {
        this.plugin = plugin;
        this.api = api;
        this.stats = stats;
    }

    /** Polls once now and every three seconds after. */
    void start() {
        poll();
        // Main thread on purpose: the online list is Bukkit state, and the HTTP
        // round trip inside ApiClient is already asynchronous.
        Bukkit.getScheduler().runTaskTimer(plugin, this::poll, POLL_TICKS, POLL_TICKS);
    }

    /** The inbox badge of one player; zero until the first answer. */
    int unreadOf(UUID player) {
        Integer count = unread.get(player);
        return count == null ? 0 : count;
    }

    private void poll() {
        if (busy) {
            return;
        }
        List<Player> online = new ArrayList<>(Bukkit.getOnlinePlayers());
        if (online.isEmpty()) {
            cursors.clear();
            queues.clear();
            seen.clear();
            unread.clear();
            return;
        }
        List<Dto.NotificationPlayer> players = new ArrayList<>(online.size());
        for (Player player : online) {
            players.add(new Dto.NotificationPlayer(
                    player.getUniqueId().toString(),
                    player.getName(),
                    cursors.get(player.getUniqueId()),
                    missionOf(stats == null ? null : stats.get(player))));
        }

        busy = true;
        api.notifications(new Dto.NotificationRequest(players)).whenComplete((answer, error) -> {
            if (error != null || answer == null || answer.feeds() == null) {
                // A dead API says nothing instead of inventing news; the previous
                // badge stays and the next tick tries again.
                busy = false;
                return;
            }
            Bukkit.getScheduler().runTask(plugin, () -> {
                try {
                    apply(answer);
                } finally {
                    busy = false;
                }
            });
        });
    }

    private void apply(Dto.Notifications answer) {
        String now = answer.now();
        for (Dto.NotificationFeed feed : answer.feeds()) {
            UUID uuid = uuidOf(feed);
            if (uuid == null) {
                continue;
            }
            unread.put(uuid, Math.max(0, feed.unread()));
            Player player = Bukkit.getPlayer(uuid);
            if (player == null || !player.isOnline()) {
                continue;
            }
            // First contact: this player may have joined after the previous
            // poll. Adopt the server clock as the cursor and say nothing — a
            // fresh join must not replay the month the inbox already holds.
            boolean first = !cursors.containsKey(uuid);
            if (!first && feed.events() != null) {
                enqueue(uuid, feed.events());
            }
            if (now != null && !now.isBlank()) {
                cursors.put(uuid, now);
            }
            // O chat primeiro: ele é uma conversa, não um aviso de tela. Vai
            // tudo de uma vez e em ordem, para não pingar uma linha a cada
            // três segundos. Depois, o aviso da vez na action bar.
            drainChat(player);
            showNext(player);
        }
    }

    private void enqueue(UUID uuid, List<Dto.NotificationEvent> events) {
        Deque<Dto.NotificationEvent> queue =
                queues.computeIfAbsent(uuid, key -> new ArrayDeque<>());
        Set<String> ids = seen.computeIfAbsent(uuid, key -> new LinkedHashSet<>());
        for (Dto.NotificationEvent event : events) {
            if (event == null || event.id() == null || event.id().isBlank()) {
                continue;
            }
            if (!ids.add(event.id())) {
                continue;
            }
            queue.addLast(event);
            if (ids.size() > SEEN_LIMIT) {
                // Bounded memory: oldest id out. A notice this old is no longer
                // inside the cursor window anyway.
                var iterator = ids.iterator();
                if (iterator.hasNext()) {
                    iterator.next();
                    iterator.remove();
                }
            }
        }
    }

    /**
     * Tira da fila TODAS as linhas de guilda e as manda no chat, em ordem.
     *
     * <p>O API ordena os eventos do mais novo para o mais velho (a action bar
     * mostra o último primeiro), então a lista é invertida antes de imprimir:
     * uma conversa tem que ser lida de cima para baixo. Um lote com trinta
     * mensagens não vira uma linha por tick — o chat é uma conversa, não um
     * carrossel.
     */
    private void drainChat(Player player) {
        Deque<Dto.NotificationEvent> queue = queues.get(player.getUniqueId());
        if (queue == null || queue.isEmpty()) {
            return;
        }
        List<Dto.NotificationEvent> chat = new ArrayList<>();
        for (Iterator<Dto.NotificationEvent> iterator = queue.iterator(); iterator.hasNext(); ) {
            Dto.NotificationEvent event = iterator.next();
            if (event != null && KIND_GUILD_CHAT.equals(event.kind())) {
                chat.add(event);
                iterator.remove();
            }
        }
        if (chat.isEmpty()) {
            return;
        }
        Collections.reverse(chat);
        for (Dto.NotificationEvent event : chat) {
            String line = chatLine(event);
            if (line != null) {
                player.sendMessage(Renderer.text(line));
            }
        }
    }

    private void showNext(Player player) {
        Deque<Dto.NotificationEvent> queue = queues.get(player.getUniqueId());
        if (queue == null || queue.isEmpty()) {
            return;
        }
        Dto.NotificationEvent event = queue.removeFirst();
        String line = line(event);
        if (line == null) {
            return;
        }
        player.sendActionBar(Renderer.text(line));
        player.playSound(player.getLocation(), Sound.BLOCK_NOTE_BLOCK_BELL, 0.6f, 1.6f);
    }

    /**
     * The one line a notice becomes: title in gold, detail in grey, cut so the
     * action bar never wraps or loses the point in the middle.
     */
    static String line(Dto.NotificationEvent event) {
        if (event == null) {
            return null;
        }
        String title = event.title() == null ? "" : event.title().trim();
        String detail = event.detail() == null ? "" : event.detail().trim();
        if (title.isEmpty() && detail.isEmpty()) {
            return null;
        }
        String text = title.isEmpty() ? detail
                : detail.isEmpty() ? title
                : title + " &7" + detail;
        return "&8[&e✦&8] &e" + truncate(text, LINE_LIMIT);
    }

    /**
     * A linha do chat de guilda: {@code [LOB] Alex: oi time}.
     *
     * <p>Sem corte e sem o marcador de aviso: mensagem de chat é mensagem, o
     * cliente quebra a linha sozinho, e um "…" no meio de uma frase é pior do
     * que duas linhas.
     */
    static String chatLine(Dto.NotificationEvent event) {
        if (event == null) {
            return null;
        }
        String title = event.title() == null ? "" : event.title().trim();
        String detail = event.detail() == null ? "" : event.detail().trim();
        if (title.isEmpty() && detail.isEmpty()) {
            return null;
        }
        if (title.isEmpty()) {
            return "&f" + detail;
        }
        if (detail.isEmpty()) {
            return "&b" + title;
        }
        return "&b" + title + "&7: &f" + detail;
    }

    /** Cuts by CODE POINTS, so an accented name is never split mid-character. */
    static String truncate(String text, int limit) {
        if (text == null || text.codePointCount(0, text.length()) <= limit) {
            return text;
        }
        int end = text.offsetByCodePoints(0, limit - 1);
        return text.substring(0, end) + "…";
    }

    /**
     * The five numbers a mission measures, taken from the full portrait.
     *
     * <p>Null means "nothing to say": an older API without the field gets no
     * completion notice instead of a zero portrait, which would look like a
     * lifetime that never counted.
     */
    static Dto.NotificationMission missionOf(Dto.Stats stats) {
        if (stats == null) {
            return null;
        }
        return new Dto.NotificationMission(
                stats.playSeconds(),
                stats.mobsKilled(),
                stats.blocksMined(),
                stats.distanceCm(),
                stats.playersKilled(),
                stats.fishCaught());
    }

    private static UUID uuidOf(Dto.NotificationFeed feed) {
        if (feed == null || feed.uuid() == null) {
            return null;
        }
        try {
            return UUID.fromString(feed.uuid());
        } catch (IllegalArgumentException ignored) {
            return null;
        }
    }
}
