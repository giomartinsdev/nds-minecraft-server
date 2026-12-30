package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * {@code /nds ai} — the game's bridge to the server-aware assistant.
 *
 * <p>## Why a command instead of a menu button
 *
 * <p>The answer arrives seconds later, and a menu would have to stay open and
 * survive an inventory refresh. A command takes the sentence in the same line
 * the player is already typing in and closes nothing.
 *
 * <p>## Who owns the answer
 *
 * <p>The API owns the prompt, the read-only sources, the model loop and the
 * audit log. The plugin only charges NDSCoins, calls {@code /v1/craude/ask} and
 * broadcasts the neutral line it gets back in chat. The action bar is only one
 * short line and breaks long answers, so {@code /nds ai} keeps to chat. It holds
 * no AI key and no server panel token.
 *
 * <p>## Why it costs coins
 *
 * <p>Every question is a model call, and a model call costs money. Charging
 * before the call is the only order that cannot be abused: a player with an
 * empty wallet is refused before anything is generated, and the charge is
 * refunded automatically when the API fails — paying for an unpaid answer would
 * be the only unfair outcome.
 */
public final class Craude implements AiPort {

    /** Public chat prefix. Neutral, the same for every answer. */
    private static final String PREFIX = "&b&lAssistente &8» &f";

    /** Prompt cap: a wall of text costs tokens and was never the point. */
    private static final int MAX_PROMPT = 280;
    /** Question cap in the public line so the answer stays readable. */
    private static final int MAX_QUESTION = 180;
    /** Chat cap: Minecraft wraps around 60 characters; anything past this is noise. */
    private static final int MAX_ANSWER = 300;

    private final Plugin plugin;
    private final ApiClient api;
    private final Set<UUID> busy = ConcurrentHashMap.newKeySet();
    private final Map<UUID, Long> lastUsed = new ConcurrentHashMap<>();

    public Craude(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    @Override
    public boolean enabled() {
        return NdsRuntime.settings().craudeEnabled();
    }

    /**
     * Handles one {@code /nds ai <text>}. Everything after the first word is the
     * question, so the player does not need quotes.
     */
    @Override
    public void run(Player player, String[] args) {
        PluginSettings settings = NdsRuntime.settings();
        if (!settings.craudeEnabled()) {
            send(player, "&cO assistente está desligado neste servidor.");
            return;
        }
        if (args.length == 0) {
            send(player, "&eUso: &f/nds ai &7<sua pergunta> &8(custa "
                    + settings.craudeCost() + " NDSCoins)");
            return;
        }
        String text = String.join(" ", args).trim();
        if (text.length() > MAX_PROMPT) {
            text = text.substring(0, MAX_PROMPT);
        }
        final String question = text;

        UUID id = player.getUniqueId();
        long now = System.currentTimeMillis();
        long cooldownMs = settings.craudeCooldownSeconds() * 1000L;
        Long previous = lastUsed.get(id);
        if (previous != null && now - previous < cooldownMs) {
            long wait = (cooldownMs - (now - previous) + 999) / 1000;
            send(player, "&eO assistente responde de novo em &f" + wait + "s&e.");
            return;
        }
        if (!busy.add(id)) {
            send(player, "&eO assistente já está respondendo você. Espere a resposta.");
            return;
        }
        lastUsed.put(id, now);

        Dto.Player who = Players.dtoOf(player);
        long cost = settings.craudeCost();
        if (cost > 0) {
            send(player, "&7Buscando a resposta... &8(-" + cost + " NDSCoins)");
        } else {
            send(player, "&7Buscando a resposta...");
        }
        BukkitTask thinking = Bukkit.getScheduler().runTaskTimer(plugin, () -> {
            Player online = Bukkit.getPlayer(id);
            if (online != null) {
                online.sendMessage(Renderer.text("&7O assistente ainda está pensando..."));
            }
        }, 100L, 100L);

        api.charge(who, cost, "craude")
                .thenCompose(charged -> {
                    if (!charged.ok()) {
                        busy.remove(id);
                        send(player, "&cVocê precisa de &f" + cost
                                + " NDSCoins. &7Saldo: &f" + charged.balance() + "&7.");
                        return CompletableFuture.completedFuture("");
                    }
                    return api.craudeAsk(who, question)
                            .handle((answer, error) -> {
                                if (error != null) {
                                    refund(who, cost);
                                    plugin.getLogger().warning("/nds ai falhou para "
                                            + who.name() + ": " + rootCause(error));
                                    send(player, "&cNão foi possível responder agora."
                                            + (cost > 0 ? " Seus " + cost + " NDSCoins voltaram." : ""));
                                    return "";
                                }
                                if (answer == null || answer.answer() == null
                                        || answer.answer().isBlank()) {
                                    refund(who, cost);
                                    send(player, "&cO assistente não conseguiu responder agora."
                                            + (cost > 0 ? " Seus " + cost + " NDSCoins voltaram." : ""));
                                    return "";
                                }
                                return answer.answer();
                            });
                })
                .whenComplete((answer, error) -> {
                    busy.remove(id);
                    thinking.cancel();
                    if (error != null) {
                        send(player, "&cFalha inesperada no assistente. Tente de novo.");
                        return;
                    }
                    if (answer != null && !answer.isBlank()) {
                        String line = publicAnswer(who.name(), question, answer);
                        if (!line.isBlank()) {
                            broadcast(line);
                        }
                    }
                });
    }

    private void refund(Dto.Player player, long cost) {
        if (cost > 0) {
            api.refund(player, cost, "craude-falhou");
        }
    }

    /**
     * The public line: neutral prefix, the player's question and the answer on
     * one line, capped. Showing the question keeps the broadcast readable when
     * several players are talking. The API already returns neutral text; the
     * label stripping here is a safety net for an older or misbehaving gateway,
     * never a second voice.
     */
    static String publicAnswer(String playerName, String question, String answer) {
        String text = cleanText(answer);
        if (text.isEmpty()) {
            return "";
        }
        for (String prefix : new String[]{"Craude:", "Assistente:"}) {
            if (text.regionMatches(true, 0, prefix, 0, prefix.length())) {
                text = text.substring(prefix.length()).trim();
                break;
            }
        }
        if (text.isEmpty()) {
            return "";
        }
        String who = cleanText(playerName);
        String ask = shorten(cleanText(question), MAX_QUESTION);
        StringBuilder line = new StringBuilder(PREFIX);
        if (!who.isEmpty()) {
            line.append("&e&l@").append(who).append(" &7perguntou:");
            if (!ask.isEmpty()) {
                line.append(" &f").append(ask);
            }
            line.append(" &8— &f");
        } else if (!ask.isEmpty()) {
            line.append("&7").append(ask).append(" &8— &f");
        }
        line.append(shorten(text, MAX_ANSWER));
        return line.toString();
    }

    private static String cleanText(String value) {
        return value == null ? "" : value.replace("\r", "").replace('\n', ' ').replaceAll("\\s+", " ").trim();
    }

    /**
     * The answer goes to chat through the server audience (Adventure), not the
     * {@code say} command — the panel console rejects {@code §}, and a command
     * would also re-route through the chat formatter (SIR), which is exactly
     * what we do NOT want for a raw model line.
     */
    private void broadcast(String legacy) {
        Bukkit.getScheduler().runTask(plugin,
                () -> Bukkit.getServer().broadcast(Renderer.text(legacy)));
    }

    private static String shorten(String text, int max) {
        return text.length() > max ? text.substring(0, max) + "…" : text;
    }

    /** Chat is a main-thread surface: the HTTP callback lands on a pool thread. */
    private void send(Player player, String legacy) {
        UUID id = player.getUniqueId();
        Bukkit.getScheduler().runTask(plugin, () -> {
            Player online = Bukkit.getPlayer(id);
            if (online != null) {
                online.sendMessage(Renderer.text(legacy));
            }
        });
    }

    private static String rootCause(Throwable error) {
        Throwable cursor = error;
        while (cursor instanceof CompletionException && cursor.getCause() != null) {
            cursor = cursor.getCause();
        }
        return cursor.getMessage() == null ? cursor.toString() : cursor.getMessage();
    }
}
