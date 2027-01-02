package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonSyntaxException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;

/**
 * The only place that speaks HTTP.
 *
 * <p>The API is the source of truth: there is no cache, no menu fallback and no
 * offline mode. A menu drawn from cache is worse than an honest error, because
 * the player clicks and the poll answer is silently lost.
 *
 * <p>{@link HttpClient} is thread-safe and owns its connection pool, so one
 * instance per plugin is created on enable and reused for every request.
 */
public final class ApiClient {

    /** Permission that marks a player as a menu administrator. */
    public static final String ADMIN_PERMISSION = "nascerdosol.admin";

    private static final int MAX_ERROR_BODY = 200;
    /** The API runs a bounded model loop behind `/nds ai`; menus stay at 5s. */
    private static final Duration CRAUDE_TIMEOUT = Duration.ofSeconds(90);
    private static final Gson GSON = new Gson();

    private final HttpClient http;
    private final String baseUrl;
    private final String apiKey;
    private final Duration timeout;

    public ApiClient(PluginSettings settings) {
        this.baseUrl = settings.normalizedApiUrl();
        this.apiKey = settings.apiKey();
        this.timeout = Duration.ofSeconds(settings.timeoutSeconds());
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
     * their own poll answers, a lore with their name. {@code admin}
     * unlocks the admin screens.
     *
     * <p>Stats and the voice snapshot ride along in the same request on purpose:
     * the profile needs the number from the instant the player opened it, and
     * two calls open a window where the render uses a stale reading — or where
     * the first call fails and the profile waits forever.
     */
    public CompletableFuture<Dto.Render> screen(String screenId, Dto.Player player, boolean admin,
                                         Dto.Stats stats, Dto.Voice voice,
                                         java.util.Map<String, Object> professions,
                                         java.util.Map<String, Object> hearts,
                                         java.util.Map<String, Object> pets) {
        String url = baseUrl + "/v1/screens/" + encode(screenId)
                + "?uuid=" + encode(player.uuid())
                + "&name=" + encode(player.name())
                + (admin ? "&admin=true" : "")
                + statsQuery(stats)
                + voiceQuery(voice)
                + professionsQuery(professions)
                + heartsQuery(hearts)
                + petsQuery(pets);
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
    public CompletableFuture<Dto.Joined> joined(Dto.Player player) {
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
    public CompletableFuture<Dto.Result> click(Dto.ClickRequest body) {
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
    public CompletableFuture<Dto.Result> refund(String saleId) {
        return send(request(baseUrl + "/v1/sales/" + encode(saleId) + "/refund")
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /** Confirms that a charged pet purchase was granted by the FMM bridge. */
    public CompletableFuture<Dto.Result> petPurchaseDeliver(String purchaseId) {
        return send(request(baseUrl + "/v1/pets/purchases/" + encode(purchaseId) + "/deliver")
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /** Reverses a charged pet purchase whose FMM grant failed. Idempotent. */
    public CompletableFuture<Dto.Result> petPurchaseRefund(String purchaseId) {
        return send(request(baseUrl + "/v1/pets/purchases/" + encode(purchaseId) + "/refund")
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
    public CompletableFuture<Dto.Result> restore(String listingId, String callerUUID) {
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
    public CompletableFuture<Dto.Result> restoreStorage(String storageId, String callerUUID) {
        return send(request(baseUrl + "/v1/storage/" + encode(storageId) + "/restore"
                + callerQuery(callerUUID))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build(), Dto.Result.class);
    }

    /**
     * Reports a bench withdrawal whose item could not be delivered, so the row
     * goes back onto the selling bench.
     */
    public CompletableFuture<Dto.Result> restoreShelf(String shelfId, String callerUUID) {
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
    public CompletableFuture<Dto.Result> cancel(String listingId, int taken, String callerUUID) {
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
    public CompletableFuture<Dto.Result> trimStorage(String storageId, int taken, String callerUUID) {
        return send(request(baseUrl + "/v1/storage/" + encode(storageId) + "/trim"
                + callerQuery(callerUUID))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString("{\"taken\":" + Math.max(0, taken) + "}"))
                .build(), Dto.Result.class);
    }

    /** The same correction for a selling-bench deposit. */
    public CompletableFuture<Dto.Result> trimShelf(String shelfId, int taken, String callerUUID) {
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
    public CompletableFuture<Dto.Result> trimOrderFulfillment(String fulfillmentId, int taken, String callerUUID) {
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
    public CompletableFuture<Dto.Result> restoreOrderClaim(String claimId, String callerUUID) {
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
    public CompletableFuture<Dto.Icons> icons() {
        return send(request(baseUrl + "/v1/icons").GET().build(), Dto.Icons.class);
    }

    /**
     * Explicit central-domain overrides. Only the {@code overrides} map is
     * consumed: rows the admin never edited in {@code /ndsa} keep the local
     * {@code config.yml} values as fallback.
     */
    public CompletableFuture<Map<String, String>> domainOverrides() {
        return send(request(baseUrl + "/v1/nds-domain/config").GET().build(), JsonObject.class)
                .thenApply(root -> {
                    Map<String, String> out = new LinkedHashMap<>();
                    if (root == null) {
                        return out;
                    }
                    JsonElement overrides = root.get("overrides");
                    if (overrides == null || !overrides.isJsonObject()) {
                        return out;
                    }
                    for (Map.Entry<String, JsonElement> entry
                            : overrides.getAsJsonObject().entrySet()) {
                        JsonElement value = entry.getValue();
                        if (value != null && value.isJsonPrimitive()) {
                            out.put(entry.getKey(), value.getAsString());
                        }
                    }
                    return out;
                });
    }

    /**
     * The poll results the server still owes the players.
     *
     * <p>A route of its own because the end of a poll is a CLOCK event: it must
     * reach the server even when nobody is holding a menu open.
     */
    public CompletableFuture<Dto.Announcements> announcements() {
        return send(request(baseUrl + "/v1/announcements").GET().build(),
                Dto.Announcements.class);
    }

    /** The tag each player chose to show, for {@code %ndsguilds_tag%}. */
    public CompletableFuture<Dto.GuildTags> guildTags() {
        // `colors=1` asks for the tag with the color code (`&cLOB`). It is an explicit
        // request so that an old plugin, which does not translate the code, keeps
        // receiving the raw tag instead of drawing "&c" in TAB.
        return send(request(baseUrl + "/v1/guilds/tags?colors=1").GET().build(), Dto.GuildTags.class);
    }

    /**
     * Sends one line to a guild chat by TAG — the `/nds guild <tag> <mensagem>`
     * command.
     *
     * <p>Not a click: the player has no chest open. The API validates the
     * membership and answers with the same echo the menu flow produces, so the
     * author sees the line immediately while the other members receive it
     * through the live feed.
     */
    public CompletableFuture<Dto.Result> guildSay(Dto.Player player, String tag, String text, boolean admin) {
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
    public CompletableFuture<Dto.Notifications> notifications(Dto.NotificationRequest body) {
        HttpRequest request = request(baseUrl + "/v1/notifications")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.Notifications.class);
    }

    /**
     * The newest published changelog entry, which the world board draws.
     *
     * <p>Read-only on purpose: publishing happens only through the admin screen
     * in {@code /ndsa}, so this route has no write sibling.
     */
    public CompletableFuture<Dto.ChangelogSnapshot> changelog() {
        return send(request(baseUrl + "/v1/changelog").GET().build(),
                Dto.ChangelogSnapshot.class);
    }

    /**
     * Tells the API the line went out, so the same result is not broadcast again
     * after a restart.
     */
    public CompletableFuture<Dto.Result> markAnnounced(String slug) {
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
    public CompletableFuture<Dto.Wallets> wallets(Collection<String> uuids) {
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
    public CompletableFuture<Dto.StatsBatchAnswer> statsBatch(Dto.StatsBatch body) {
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
    public CompletableFuture<Dto.NativeChest> nativeStorage(Dto.Player player) {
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
    public CompletableFuture<Dto.SyncResult> syncNativeStorage(Dto.NativeSync body) {
        HttpRequest request = request(baseUrl + "/v1/storage/sync")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.SyncResult.class);
    }

    /**
     * The native container contents (chest OR selling bench) and its version.
     */
    public CompletableFuture<Dto.NativeChest> nativeContainer(ContainerKind kind, Dto.Player player) {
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
    public CompletableFuture<Dto.SyncResult> syncNativeContainer(ContainerKind kind, Dto.NativeSync body) {
        HttpRequest request = request(baseUrl + kind.syncPath)
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(GSON.toJson(body)))
                .build();
        return send(request, Dto.SyncResult.class);
    }

    /**
     * Issues a one-time login code for the web portal.
     *
     * <p>{@code admin} is trusted because the route sits behind the API key and
     * the plugin only sends {@code true} after checking the permission itself.
     * The code is short-lived and one-time; callers must not log it.
     */
    public CompletableFuture<Dto.PortalLink> portalLinkCode(Dto.Player player, boolean admin) {
        String body = GSON.toJson(java.util.Map.of(
                "uuid", player.uuid(),
                "name", player.name(),
                "admin", admin));
        HttpRequest request = request(baseUrl + "/v1/portal/link-codes")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, Dto.PortalLink.class);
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
    public static String professionsQuery(java.util.Map<String, Object> professions) {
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
    public static String heartsQuery(java.util.Map<String, Object> hearts) {
        if (hearts == null || hearts.isEmpty()) {
            return "";
        }
        return "&hearts=" + encode(GSON.toJson(hearts));
    }

    /** The pets portrait: one object, same rule as hearts/professions. */
    public static String petsQuery(java.util.Map<String, Object> pets) {
        if (pets == null || pets.isEmpty()) {
            return "";
        }
        return "&pets=" + encode(GSON.toJson(pets));
    }

    public static String voiceQuery(Dto.Voice voice) {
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
    public static String statsQuery(Dto.Stats s) {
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
     * <p>One route for both directions and not two endpoints: {@code /nds ai}
     * charges and, when the gateway fails, refunds. Two routes would be two
     * chances to send the wrong sign. The API refuses a charge the player cannot
     * pay with {@code ok:false} (HTTP 200), so the caller always gets a balance
     * to show.
     */
    public CompletableFuture<Dto.Adjust> adjust(Dto.Player player, long amount, String reason) {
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
     * <p>It exists because the first version of {@code /nds ai} called
     * {@link #adjust} with the cost as-is and CREDITED five coins per question —
     * the route's amount is signed, so "5" is a credit. Measured on 2026-12-09
     * against the dev API: balance went 5 → 10 → 15 on two questions. A named
     * call site is what prevents the next feature from repeating it.
     */
    public CompletableFuture<Dto.Adjust> charge(Dto.Player player, long cost, String reason) {
        return adjust(player, -cost, reason);
    }

    /** Gives {@code cost} back — the compensation half of {@link #charge}. */
    public CompletableFuture<Dto.Adjust> refund(Dto.Player player, long cost, String reason) {
        return adjust(player, cost, reason);
    }

    /**
     * Asks the API's server-aware assistant.
     *
     * <p>The plugin no longer holds an AI key or a prompt: the API reads the
     * current server sources, runs the bounded read-only tool loop and returns
     * a neutral answer with its sources. The timeout is longer than a menu
     * call because the model may take several seconds.
     */
    public CompletableFuture<Dto.CraudeAnswer> craudeAsk(Dto.Player player, String question) {
        String body = GSON.toJson(java.util.Map.of(
                "uuid", player.uuid(),
                "name", player.name(),
                "question", question == null ? "" : question));
        HttpRequest request = request(baseUrl + "/v1/craude/ask")
                .timeout(CRAUDE_TIMEOUT)
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, Dto.CraudeAnswer.class);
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
