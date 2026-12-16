package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import com.google.gson.JsonSyntaxException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Collection;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;

/**
 * The only place that speaks HTTP.
 *
 * <p>The API is the source of truth: there is no cache, no menu fallback and no
 * offline mode. A menu drawn from cache is worse than an honest error, because
 * the player clicks and the vote is silently lost.
 *
 * <p>{@link HttpClient} is thread-safe and owns its connection pool, so one
 * instance per plugin is created on enable and reused for every request.
 */
public final class ApiClient {

    /** Permission that marks a player as a menu administrator. */
    static final String ADMIN_PERMISSION = "nascerdosol.admin";

    private static final int MAX_ERROR_BODY = 200;
    private static final Gson GSON = new Gson();

    private final HttpClient http;
    private final String baseUrl;
    private final String apiKey;
    private final Duration timeout;
    /** AI gateway (9router), used only by {@code /craude}. */
    private final String aiUrl;
    private final String aiKey;
    private final String aiModel;
    private final int aiMaxTokens;
    private final Duration aiTimeout;

    ApiClient(PluginSettings settings) {
        this.baseUrl = settings.normalizedApiUrl();
        this.apiKey = settings.apiKey();
        this.timeout = Duration.ofSeconds(settings.timeoutSeconds());
        this.aiUrl = settings.craudeUrl();
        this.aiKey = settings.craudeKey();
        this.aiModel = settings.craudeModel();
        this.aiMaxTokens = settings.craudeMaxTokens();
        this.aiTimeout = Duration.ofSeconds(settings.craudeTimeoutSeconds());
        this.http = HttpClient.newBuilder()
                .connectTimeout(this.timeout)
                .followRedirects(HttpClient.Redirect.NORMAL)
                .build();
    }

    /** The reporting player, when known. Absent is valid: older plugins send none. */
    private static String callerQuery(String callerUUID) {
        return callerUUID == null || callerUUID.isBlank()
                ? ""
                : "?caller=" + encode(callerUUID);
    }

    /**
     * Renders one screen.
     *
     * <p>The URL carries the player because the content is personal: a glow on
     * their own vote, votes received, a lore with their name. {@code admin}
     * unlocks the admin screens.
     *
     * <p>Stats and the voice snapshot ride along in the same request on purpose:
     * the profile needs the number from the instant the player opened it, and
     * two calls open a window where the render uses a stale reading — or where
     * the first call fails and the profile waits forever.
     */
    CompletableFuture<Dto.Render> screen(String screenId, Dto.Player player, boolean admin,
                                         Dto.Stats stats, Dto.Voice voice,
                                         java.util.Map<String, Object> professions,
                                         java.util.Map<String, Object> hearts) {
        String url = baseUrl + "/v1/screens/" + encode(screenId)
                + "?uuid=" + encode(player.uuid())
                + "&name=" + encode(player.name())
                + (admin ? "&admin=true" : "")
                + statsQuery(stats)
                + voiceQuery(voice)
                + professionsQuery(professions)
                + heartsQuery(hearts);
        return send(request(url).GET().build(), Dto.Render.class);
    }

    /**
     * Reports a first join. The API decides whether this is really the first
     * time and credits the 100 NDSCoins exactly once; the answer says whether
     * it did.
     *
     * <p>It is fire-and-forget from the plugin's point of view: a timeout is
     * logged, never retried in a loop, because a retry storm on every join is
     * worse than a bonus credited on the next session.
     */
    CompletableFuture<Dto.Joined> joined(Dto.Player player) {
        String body = GSON.toJson(java.util.Map.of("player", player));
        return send(request(baseUrl + "/v1/players/joined")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build(), Dto.Joined.class);
    }

    /**
     * Sends a click. The body carries slot AND key: the key is the stable
     * identifier.
     */
    CompletableFuture<Dto.Result> click(Dto.ClickRequest body) {
        HttpRequest request = request(baseUrl + "/v1/click")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.Result.class);
    }

    /**
     * Reports a sale whose item could not be delivered, so the purchase is
     * reversed.
     *
     * <p>It is not a click: the player may be long gone (disconnected between
     * the purchase and the delivery). The sale id is the idempotency key, so a
     * network retry is safe and cannot pay the buyer twice.
     */
    CompletableFuture<Dto.Result> refund(String saleId) {
        return send(request(baseUrl + "/v1/sales/" + encode(saleId) + "/refund")
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /**
     * Reports a removal whose item could not be delivered, so the listing goes
     * back to the shelf.
     *
     * <p>Same shape as {@link #refund}, without money: the owner took the item
     * back, the inventory had no room, and the item must not be destroyed.
     */
    CompletableFuture<Dto.Result> restore(String listingId, String callerUUID) {
        return send(request(baseUrl + "/v1/listings/" + encode(listingId) + "/restore"
                + callerQuery(callerUUID))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /**
     * Reports a chest withdrawal whose item could not be delivered, so the row
     * goes back into the chest.
     *
     * <p>Same shape and same reasoning as {@link #restore}: no money, one
     * idempotency key (the storage id), and the item must never be destroyed
     * because the inventory was full.
     */
    CompletableFuture<Dto.Result> restoreStorage(String storageId, String callerUUID) {
        return send(request(baseUrl + "/v1/storage/" + encode(storageId) + "/restore"
                + callerQuery(callerUUID))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /**
     * Reports a bench withdrawal whose item could not be delivered, so the row
     * goes back onto the selling bench.
     */
    CompletableFuture<Dto.Result> restoreShelf(String shelfId, String callerUUID) {
        return send(request(baseUrl + "/v1/shelf/" + encode(shelfId) + "/restore"
                + callerQuery(callerUUID))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /**
     * Reports that a listing was created but fewer units than agreed actually
     * left the inventory (dropped, stored in a chest, death during the round
     * trip), so the shop is trimmed to what really entered custody.
     *
     * <p>{@code taken} is a NUMBER because a partial outcome is real: the player
     * can split the stack while typing the price. Zero removes the listing.
     *
     * <p>{@code callerUUID} tells the API who is reporting. The route refuses a
     * report about somebody else's listing, so a bug here can never shrink or
     * delete another player's item.
     */
    CompletableFuture<Dto.Result> cancel(String listingId, int taken, String callerUUID) {
        String body = "{\"taken\":" + Math.max(0, taken) + "}";
        return send(request(baseUrl + "/v1/listings/" + encode(listingId) + "/cancel"
                + callerQuery(callerUUID))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build(), Dto.Result.class);
    }

    /**
     * Reports that a chest deposit removed fewer units than the row promises
     * (the stack was dropped, stored or lost in a death between the commit and
     * the removal).
     *
     * <p>{@code taken} is a NUMBER because a partial outcome is real. Zero
     * removes the row: the item never left the hand.
     */
    CompletableFuture<Dto.Result> trimStorage(String storageId, int taken, String callerUUID) {
        return send(request(baseUrl + "/v1/storage/" + encode(storageId) + "/trim"
                + callerQuery(callerUUID))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString("{\"taken\":" + Math.max(0, taken) + "}"))
                .build(), Dto.Result.class);
    }

    /** The same correction for a selling-bench deposit. */
    CompletableFuture<Dto.Result> trimShelf(String shelfId, int taken, String callerUUID) {
        return send(request(baseUrl + "/v1/shelf/" + encode(shelfId) + "/trim"
                + callerQuery(callerUUID))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString("{\"taken\":" + Math.max(0, taken) + "}"))
                .build(), Dto.Result.class);
    }

    /**
     * The same correction for an order fulfillment: reports how many units
     * really left the provider's inventory. Zero reverses the whole fulfillment
     * (escrow reopens, provider payment is reversed, requester custody rows are
     * removed).
     */
    CompletableFuture<Dto.Result> trimOrderFulfillment(String fulfillmentId, int taken, String callerUUID) {
        return send(request(baseUrl + "/v1/orders/fulfillments/" + encode(fulfillmentId) + "/trim"
                + callerQuery(callerUUID))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString("{\"taken\":" + Math.max(0, taken) + "}"))
                .build(), Dto.Result.class);
    }

    /**
     * Puts a claimed order delivery back into the pending list when the item did
     * not fit in the requester's inventory. Idempotent, like every restore.
     */
    CompletableFuture<Dto.Result> restoreOrderClaim(String claimId, String callerUUID) {
        return send(request(baseUrl + "/v1/orders/claims/" + encode(claimId) + "/restore"
                + callerQuery(callerUUID))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /**
     * The runtime icon overrides, for the native chest.
     *
     * <p>The chest draws its own control row in Java, outside any menu render,
     * so the overrides must travel in a route of their own. The plugin caches
     * them; a failed fetch keeps the previous map.
     */
    CompletableFuture<Dto.Icons> icons() {
        return send(request(baseUrl + "/v1/icons").GET().build(), Dto.Icons.class);
    }

    /**
     * The poll results the server still owes the players.
     *
     * <p>A route of its own because the end of a poll is a CLOCK event: it must
     * reach the server even when nobody is holding a menu open.
     */
    CompletableFuture<Dto.Announcements> announcements() {
        return send(request(baseUrl + "/v1/announcements").GET().build(),
                Dto.Announcements.class);
    }

    /** The tag each player chose to show, for {@code %ndsguilds_tag%}. */
    CompletableFuture<Dto.GuildTags> guildTags() {
        // `colors=1` pede a tag com o código de cor (`&cLOB`). É um pedido
        // explícito para que um plugin antigo, que não traduz o código, continue
        // recebendo a tag crua em vez de desenhar "&c" no TAB.
        return send(request(baseUrl + "/v1/guilds/tags?colors=1").GET().build(), Dto.GuildTags.class);
    }

    /**
     * Sends one line to a guild chat by TAG — the `/guild <tag> <mensagem>`
     * command.
     *
     * <p>Not a click: the player has no chest open. The API validates the
     * membership and answers with the same echo the menu flow produces, so the
     * author sees the line immediately while the other members receive it
     * through the live feed.
     */
    CompletableFuture<Dto.Result> guildSay(Dto.Player player, String tag, String text, boolean admin) {
        String body = GSON.toJson(java.util.Map.of(
                "tag", tag,
                "text", text,
                "admin", admin,
                "player", player));
        return send(request(baseUrl + "/v1/guilds/say")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build(), Dto.Result.class);
    }

    /**
     * The live feed: what happened to each online player since the last notice
     * the plugin showed.
     *
     * <p>POST and a batch because the cursor is per player and travels in the
     * body. A request per player would be one round trip every few seconds for
     * each person online; one body carries the whole roster.
     */
    CompletableFuture<Dto.Notifications> notifications(Dto.NotificationRequest body) {
        HttpRequest request = request(baseUrl + "/v1/notifications")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.Notifications.class);
    }

    /**
     * Tells the API the line went out, so the same result is not broadcast again
     * after a restart.
     */
    CompletableFuture<Dto.Result> markAnnounced(String slug) {
        HttpRequest request = request(baseUrl + "/v1/announcements/" + encode(slug))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build();
        return send(request, Dto.Result.class);
    }

    /**
     * The coin balance of every player asked for, in ONE request.
     *
     * <p>The UUIDs go as repeated {@code uuid} parameters, the same shape the
     * API reads. The order of the answer matches the query, and a player with
     * no wallet row comes back with zero — the sidebar draws one line per
     * online player without needing a fallback of its own.
     *
     * <p>The API caches the aggregate for a few seconds and drops it on every
     * coin movement, so a once-a-second redraw does not become a query a second.
     */
    CompletableFuture<Dto.Wallets> wallets(Collection<String> uuids) {
        StringBuilder url = new StringBuilder(baseUrl).append("/v1/wallets");
        char separator = '?';
        for (String uuid : uuids) {
            url.append(separator).append("uuid=").append(encode(uuid));
            separator = '&';
        }
        return send(request(url.toString()).GET().build(), Dto.Wallets.class);
    }

    /**
     * Sends the sweep's batch: the portrait of every player in one request.
     *
     * <p>One request so the API can write one transaction. A route per player would
     * be fifty transactions for a single instant of the server, and a failure
     * halfway would leave the ranking describing two different moments.
     */
    CompletableFuture<Dto.StatsBatchAnswer> statsBatch(Dto.StatsBatch body) {
        HttpRequest request = request(baseUrl + "/v1/stats/batch")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.StatsBatchAnswer.class);
    }

    /**
     * Reads the native chest: the whole slot list plus the version the plugin
     * must present when saving.
     */
    CompletableFuture<Dto.NativeChest> nativeStorage(Dto.Player player) {
        String url = baseUrl + "/v1/storage"
                + "?uuid=" + encode(player.uuid())
                + "&name=" + encode(player.name());
        return send(request(url).GET().build(), Dto.NativeChest.class);
    }

    /**
     * Saves the native chest in ONE transaction.
     *
     * <p>{@code version} is the optimistic lock read by {@link #nativeStorage}:
     * a stale version is refused with 409, which is exactly how a replayed or
     * duplicated session is stopped from overwriting a newer chest.
     */
    CompletableFuture<Dto.SyncResult> syncNativeStorage(Dto.NativeSync body) {
        HttpRequest request = request(baseUrl + "/v1/storage/sync")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.SyncResult.class);
    }

    /**
     * The native container contents (chest OR selling bench) and its version.
     */
    CompletableFuture<Dto.NativeChest> nativeContainer(ChestService.Kind kind, Dto.Player player) {
        String url = baseUrl + kind.getPath
                + "?uuid=" + encode(player.uuid())
                + "&name=" + encode(player.name());
        HttpRequest request = request(url).GET().build();
        return send(request, Dto.NativeChest.class);
    }

    /**
     * Saves the native container (chest OR bench) in ONE transaction.
     *
     * <p>{@code version} is the optimistic lock read by
     * {@link #nativeContainer}: a stale version is refused with 409, which is
     * exactly how a replayed or duplicated session is stopped from overwriting
     * a newer state.
     */
    CompletableFuture<Dto.SyncResult> syncNativeContainer(ChestService.Kind kind, Dto.NativeSync body) {
        HttpRequest request = request(baseUrl + kind.syncPath)
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.SyncResult.class);
    }

    /**
     * The voice snapshot as ONE query key.
     *
     * <p>{@code null} sends nothing: an older plugin that does not know about
     * voice keeps opening the menu, and the voice screen treats absence as
     * "unavailable". A list of groups with members does not fit flat keys, and
     * a positional schema would break on the first empty group — so the object
     * is serialized whole, exactly as it arrived.
     */
    /**
     * The professions portrait as ONE query key, the same shape {@code voice}
     * uses.
     *
     * <p>{@code null} is a screen that draws no professions: nothing is sent, and
     * an older API ignores nothing. The map is serialized whole because the
     * catalog alone is twelve rows — flat keys would be a schema, and a schema
     * breaks on the first empty bonus list.
     */
    static String professionsQuery(java.util.Map<String, Object> professions) {
        if (professions == null || professions.isEmpty()) {
            return "";
        }
        return "&professions=" + encode(GSON.toJson(professions));
    }

    /**
     * The hearts portrait. Same one-object rule as professions, but it only
     * rides screens that draw hearts: thirty hearts of lore would blow the
     * ingress buffer for a menu URL. The click body (64 KB) carries it.
     */
    static String heartsQuery(java.util.Map<String, Object> hearts) {
        if (hearts == null || hearts.isEmpty()) {
            return "";
        }
        return "&hearts=" + encode(GSON.toJson(hearts));
    }

    static String voiceQuery(Dto.Voice voice) {
        if (voice == null) {
            return "";
        }
        return "&voice=" + encode(GSON.toJson(voice));
    }

    /**
     * Stats become query parameters because a menu GET has no body. The field
     * names are repeated here and in the API router: that is the contract.
     *
     * <p>Zero is OMITTED: a new player sends few fields, and the API reads a
     * missing one as 0 anyway. An empty highlight is omitted too — a blank
     * {@code top_mob} would only make the service filter an empty string.
     */
    static String statsQuery(Dto.Stats s) {
        if (s == null) {
            return "";
        }
        StringBuilder q = new StringBuilder();
        add(q, "st_play_seconds", s.playSeconds());
        add(q, "st_mobs_killed", s.mobsKilled());
        add(q, "st_blocks_mined", s.blocksMined());
        add(q, "st_items_used", s.itemsUsed());
        add(q, "st_deaths", s.deaths());
        add(q, "st_distance_cm", s.distanceCm());
        add(q, "st_players_killed", s.playersKilled());
        add(q, "st_fish_caught", s.fishCaught());
        addText(q, "st_top_mob", s.topMob(), s.topMobCount());
        addText(q, "st_top_block", s.topBlock(), s.topBlockCount());
        return q.toString();
    }

    private static void add(StringBuilder q, String key, int value) {
        if (value != 0) {
            q.append('&').append(key).append('=').append(value);
        }
    }

    private static void addText(StringBuilder q, String key, String value, int count) {
        if (value == null || value.isBlank()) {
            return;
        }
        q.append('&').append(key).append('=').append(encode(value));
        q.append('&').append(key).append("_count=").append(count);
    }

    /**
     * Moves a wallet by a SIGNED amount: positive credits, negative charges.
     *
     * <p>One route for both directions and not two endpoints: {@code /craude}
     * charges and, when the gateway fails, refunds. Two routes would be two
     * chances to send the wrong sign. The API refuses a charge the player cannot
     * pay with {@code ok:false} (HTTP 200), so the caller always gets a balance
     * to show.
     */
    CompletableFuture<Dto.Adjust> adjust(Dto.Player player, long amount, String reason) {
        String body = GSON.toJson(java.util.Map.of(
                "uuid", player.uuid(),
                "name", player.name(),
                "amount", amount,
                "reason", reason == null ? "" : reason));
        HttpRequest request = request(baseUrl + "/v1/wallets/adjust")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, Dto.Adjust.class);
    }

    /**
     * Takes {@code cost} out of the wallet. A POSITIVE {@code cost} means money
     * LEAVING the player: this method owns the minus sign.
     *
     * <p>It exists because the first version of {@code /craude} called
     * {@link #adjust} with the cost as-is and CREDITED five coins per question —
     * the route's amount is signed, so "5" is a credit. Measured on 2026-12-09
     * against the dev API: balance went 5 → 10 → 15 on two questions. A named
     * call site is what prevents the next feature from repeating it.
     */
    CompletableFuture<Dto.Adjust> charge(Dto.Player player, long cost, String reason) {
        return adjust(player, -cost, reason);
    }

    /** Gives {@code cost} back — the compensation half of {@link #charge}. */
    CompletableFuture<Dto.Adjust> refund(Dto.Player player, long cost, String reason) {
        return adjust(player, cost, reason);
    }

    /**
     * One chat completion from the AI gateway, with the persona already in the
     * system message.
     *
     * <p>It lives in this class because this is the only place that speaks HTTP:
     * one {@link HttpClient} and one place to log a failure. The timeout is
     * separate from the menu API's — a model takes seconds, and reusing the
     * five-second menu timeout would abort every answer.
     */
    CompletableFuture<String> craude(String system, String user) {
        com.google.gson.JsonObject payload = new com.google.gson.JsonObject();
        payload.addProperty("model", aiModel);
        payload.addProperty("max_tokens", aiMaxTokens);
        payload.addProperty("temperature", 0.8);
        com.google.gson.JsonArray messages = new com.google.gson.JsonArray();
        messages.add(chatMessage("system", system));
        messages.add(chatMessage("user", user));
        payload.add("messages", messages);

        HttpRequest request = HttpRequest.newBuilder(
                        URI.create(aiUrl + "/v1/chat/completions"))
                .timeout(aiTimeout)
                .header("Authorization", "Bearer " + aiKey)
                .header("Content-Type", "application/json")
                .header("Accept", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(payload)))
                .build();
        return http.sendAsync(request, HttpResponse.BodyHandlers.ofString())
                .thenApply(response -> {
                    if (response.statusCode() != 200) {
                        throw new CompletionException(new ApiException(
                                "IA respondeu " + response.statusCode(), response.statusCode()));
                    }
                    Dto.ChatAnswer answer;
                    try {
                        answer = GSON.fromJson(response.body(), Dto.ChatAnswer.class);
                    } catch (JsonSyntaxException e) {
                        throw new CompletionException(
                                new ApiException("resposta inválida da IA", e));
                    }
                    if (answer == null) {
                        throw new CompletionException(new ApiException("IA sem resposta", 502));
                    }
                    // The gateway answers 200 with an error object when the
                    // upstream provider refuses. Reading only `choices` would turn
                    // that into a silent empty answer.
                    if (answer.error() != null && answer.error().message() != null) {
                        throw new CompletionException(
                                new ApiException(answer.error().message(), 502));
                    }
                    if (answer.choices() == null || answer.choices().isEmpty()
                            || answer.choices().get(0).message() == null
                            || answer.choices().get(0).message().content() == null
                            || answer.choices().get(0).message().content().isBlank()) {
                        throw new CompletionException(new ApiException("IA sem conteúdo", 502));
                    }
                    return answer.choices().get(0).message().content().trim();
                });
    }

    private static com.google.gson.JsonObject chatMessage(String role, String content) {
        com.google.gson.JsonObject message = new com.google.gson.JsonObject();
        message.addProperty("role", role);
        message.addProperty("content", content);
        return message;
    }

    private HttpRequest.Builder request(String url) {
        return HttpRequest.newBuilder(URI.create(url))
                .timeout(timeout)
                .header("X-Api-Key", apiKey)
                .header("Accept", "application/json");
    }

    private <T> CompletableFuture<T> send(HttpRequest request, Class<T> type) {
        return http.sendAsync(request, HttpResponse.BodyHandlers.ofString())
                .thenApply(response -> {
                    String body = response.body();
                    if (response.statusCode() != 200) {
                        throw new CompletionException(new ApiException(
                                "API answered " + response.statusCode() + ": " + errorText(body),
                                response.statusCode()));
                    }
                    try {
                        return GSON.fromJson(body, type);
                    } catch (JsonSyntaxException e) {
                        throw new CompletionException(new ApiException("invalid API response", e));
                    }
                });
    }

    private String errorText(String body) {
        try {
            Dto.ApiError error = GSON.fromJson(body, Dto.ApiError.class);
            if (error != null && error.error() != null && !error.error().isBlank()) {
                return error.error();
            }
        } catch (JsonSyntaxException ignored) {
            // Non-JSON body (proxy, ingress 502): show the raw beginning.
        }
        if (body == null) {
            return "";
        }
        return body.length() > MAX_ERROR_BODY ? body.substring(0, MAX_ERROR_BODY) : body;
    }

    /** Minimal percent-encoding for query values: a screen id cannot break the URL. */
    private static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    /** Only for the log: says where the failure came from without leaking the key. */
    @Override
    public String toString() {
        return "ApiClient[" + baseUrl + "]";
    }
}
