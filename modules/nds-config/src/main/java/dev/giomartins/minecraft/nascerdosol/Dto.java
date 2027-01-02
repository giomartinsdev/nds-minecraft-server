package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.annotations.SerializedName;
import java.util.List;

/**
 * The wire contract with the menu API.
 *
 * <p>Field names here are the other half of the API's JSON: renaming one side
 * breaks the other, which is exactly why JSON is the contract and not a custom
 * protocol. Records keep them immutable without getter boilerplate; Gson
 * deserializes records through the canonical constructor.
 */
public final class Dto {

    private Dto() {}

    /** One slot as the API rendered it. */
    public record Item(
            int slot,
            String key,
            String material,
            String name,
            List<String> lore,
            int amount,
            boolean glow,
            @SerializedName("banner_patterns") List<BannerPattern> bannerPatterns,
            Head head,
            /**
             * The opaque payload of the item this slot represents, when it
             * represents a PLAYER item (a listing, a bench row, a chest slot).
             *
             * <p>Material and name cannot tell an enchanted book from a plain
             * one — all of Sharpness V, Unbreaking III and Silk Touch are
             * {@code ENCHANTED_BOOK}. Only the bytes carry the enchantment, the
             * potion effect or the damage, so drawing them is what makes the
             * tooltip match the inventory.
             *
             * <p>Null on controls (buttons, glass, fillers): those are drawn
             * from the material as before. An older plugin ignores the field.
             */
            @SerializedName("item_data") String itemData,
            /**
             * The item-model id of the server resource pack
             * ({@code icons/coracao_zumbi}). The plugin resolves it in the
             * {@code nascerdosol} namespace; null keeps the vanilla material.
             *
             * <p>It is a LOOK, not a behaviour: the material still decides what
             * the slot IS, so an old API that omits the field and a client that
             * has not downloaded the pack both draw the same item as before.
             */
            String model) {}

    /** One vanilla banner layer sent by the menu API. */
    public record BannerPattern(String pattern, String color) {}

    /**
     * One runtime icon override: what replaces the default LOOK (material and
     * banner layers) of an icon id. Absent from the payload = "keep the default".
     */
    public record IconOverride(
            String material,
            @SerializedName("banner_patterns") List<BannerPattern> bannerPatterns) {}

    /** The override map {@code GET /v1/icons} delivers, for the native chest. */
    public record Icons(java.util.Map<String, IconOverride> icons) {}

    /**
     * The poll-result queue: one line per ended poll the server has not
     * broadcast yet.
     *
     * <p>{@code slug} comes back after the broadcast so the API knows the line
     * went out — the mark lives in Postgres, not in this plugin's memory, so a
     * restart does not replay every result the server ever had.
     */
    public record Announcements(java.util.List<Announcement> items) {}

    /** One finished poll waiting for its broadcast. */
    public record Announcement(String slug, String line) {}

    /**
     * The uuid → displayed tag map behind {@code %ndsguilds_tag%}, plus the
     * active guild tags the {@code /nds guild} command completes from.
     *
     * <p>The two travel together so the plugin keeps ONE guild poll: the TAB
     * map and the chat address book always describe the same instant.
     */
    public record GuildTags(
            @SerializedName("tags") java.util.Map<String, String> tags,
            @SerializedName("guild_tags") java.util.List<String> guildTags) {}

    /**
     * The wallet aggregate the sidebar draws: one row per player asked for.
     *
     * <p>The route answers ALL the UUIDs in one request on purpose. A sidebar
     * redraws once a second and a route per player would multiply the round
     * trip by how many are online, while letting two rows of the same screen
     * describe two different instants.
     *
     * <p>A player with no wallet row comes back with {@code balance: 0} — the
     * API never omits a player that was asked about, so the plugin can draw a
     * line for everyone online without a fallback.
     */
    public record Wallets(java.util.List<Wallet> wallets) {}

    /** One row of the aggregate: who, and how much. */
    public record Wallet(String uuid, String name, long balance) {}

    /**
     * Answer of the wallet adjustment: the signed amount landed (or not) and
     * the balance that resulted.
     *
     * <p>{@code ok=false} is a BUSINESS refusal — not enough coins — and comes
     * back with HTTP 200 on purpose: the caller needs the same shape whether
     * the charge went through or the player was one coin short.
     */
    public record Adjust(
            @SerializedName("ok") boolean ok,
            @SerializedName("balance") long balance,
            @SerializedName("message") String message) {}

    /**
     * One answer from the API's `/nds ai` assistant.
     *
     * <p>The plugin never calls the AI gateway directly: the API owns the
     * read-only server sources, the model loop and the audit log. {@code
     * sources} is what backed the answer; an answer with no source is the
     * documented "não encontrei" fallback.
     */
    public record CraudeAnswer(
            @SerializedName("answer") String answer,
            @SerializedName("sources") java.util.List<String> sources) {}

    /** Player skin. In offline mode the name is the visible identity. */
    public record Head(String name, String uuid) {}

    /** A whole menu: {@code screen} is the id, {@code title} already carries {@code &} codes. */
    public record Render(String screen, String title, int size, List<Item> items) {}

    /**
     * Text input request. The menu closes and the plugin listens for the next
     * line, returning it in a click with {@code prompt} = {@code id}. Exists
     * because a poll title does not fit in a chest slot.
     *
     * <p>{@code title} is the short label of what to type ("Preço em NDSC",
     * "Nome do item"). The Java anvil always paints "Repair & Name"; the plugin
     * replaces that title and names the empty field with this label.
     *
     * <p>{@code value} is the answer the API expects when there is exactly one
     * (the word that confirms a loss, the cap in force). The anvil's field opens
     * PRE-FILLED with it: the player takes the item instead of typing over a
     * placeholder — which is exactly how a typo turned a confirmation into a
     * cancel. Empty means free text.
     */
    public record Prompt(String id, String title, String text, String value) {}

    /** Outcome of a click. {@code open}, when present, is a whole menu. */
    public record Result(
            boolean ok,
            String message,
            boolean close,
            Render open,
            Prompt prompt,
            /**
             * Server command the plugin runs as the player, without the slash
             * ("dvc start"). The API does not talk to Minecraft: it knows the
             * menu, not the world.
             *
             * <p>The plugin dispatches through {@code Bukkit.dispatchCommand},
             * so the line passes through every permission and plugin exactly as
             * if the player had typed it. The voice chat validates the password
             * and the DVC decides whether a bot is free; duplicating those rules
             * here would keep them in two places.
             */
            String command,
            /**
             * A line for EVERY player on the server, not just the clicker. A
             * sale is public news and the API only says which line: broadcasting
             * is the plugin's job because only it has the audience.
             */
            String announce,
            /**
             * An item the player must receive from custody. The API has already
             * taken it out of the listing, so the plugin is the LAST step of the
             * delivery — and the only one that can fail (a full inventory).
             */
            DeliveredItem item,
            /**
             * The sale this item belongs to, when {@link #item} is a purchase.
             * The key the plugin sends back to {@code POST /v1/sales/{id}/refund}
             * when the delivery fails.
             */
            @SerializedName("sale_id") String saleId,
            /**
             * The listing this item belongs to, when {@link #item} is the owner
             * taking an item back. The key the plugin sends back to
             * {@code POST /v1/listings/{id}/restore} when the delivery fails.
             */
            @SerializedName("listing_id") String listingId,
            /**
             * The chest row a withdrawal took out. The key the plugin sends
             * back to {@code POST /v1/storage/{id}/restore} when the delivery
             * fails.
             *
             * <p>Same shape as {@link #saleId} and {@link #listingId}: the
             * withdrawal happens in the API, the DELIVERY happens here, and a
             * full inventory must be able to put the item back.
             */
            @SerializedName("storage_id") String storageId,
            /**
             * The selling bench row a withdrawal took off. The key the plugin
             * sends back to {@code POST /v1/shelf/{id}/restore}.
             */
            @SerializedName("shelf_id") String shelfId,
            /**
             * The name of a how-it-works book the player asked to read.
             *
             * <p>Only the NAME travels: the pages live in {@link Guides},
             * because a written book is a client-side item and the plugin is
             * the only side that can build one.
             */
            String guide,
            /**
             * Ask the plugin to REMOVE the item from the player's hand.
             *
             * <p>A created listing is custody: once the row exists the item
             * belongs to the shop, and the seller keeping a copy would create an
             * item from nothing. The API cannot touch the world, so it asks.
             */
            @SerializedName("take_held") boolean takeHeld,
            /**
             * How many units {@link #takeHeld} removes from the serialized
             * stack. Zero keeps the historical "whole stack" behavior; Order
             * fulfillment sets it to the ordered quantity, which can be smaller
             * than the stack the provider is holding.
             */
            @SerializedName("take_held_amount") int takeHeldAmount,
            /**
             * The order fulfillment this result recorded. When the provider's
             * inventory had fewer units than agreed, the plugin reports the real
             * amount to {@code POST /v1/orders/fulfillments/{id}/trim}.
             */
            @SerializedName("order_fulfillment_id") String orderFulfillmentId,
            /**
             * The pending order claim this result redeemed. When the inventory
             * has no room, the plugin sends it back to
             * {@code POST /v1/orders/claims/{id}/restore} so the requester can
             * try again after freeing space.
             */
            @SerializedName("order_claim_id") String orderClaimId,
            /**
             * The pet purchase this result charged. The plugin confirms
             * delivery through {@code POST /v1/pets/purchases/{id}/deliver}
             * or refunds through {@code .../refund} when the FMM grant fails.
             */
            @SerializedName("pet_purchase_id") String petPurchaseId,
            /**
             * A vanilla sound key the plugin plays at the clicker
             * ("entity.player.levelup"). The API knows WHEN a moment deserves
             * an ear mark — an icon applied, a reset — and this plugin owns the
             * speakers. Null on every quiet result.
             */
            String sound,
            /**
             * Temporary chest request: the plugin opens a real 54-slot
             * inventory for the player to deposit items, then sends them back
             * in {@link ClickRequest#chest()} under {@link #screen()} with
             * {@code confirm_key} / {@code cancel_key}.
             */
            Chest chest) {}

    /**
     * A temporary chest screen driven by the API: title, screen id and the
     * keys of the Cancel/Confirm buttons. {@code slots} is the content size
     * (0/absent = 36).
     */
    public record Chest(
            String screen,
            String title,
            @SerializedName("confirm_key") String confirmKey,
            @SerializedName("cancel_key") String cancelKey,
            int slots) {}

    /** One deposited item: display fields plus the opaque unit payload. */
    public record ChestItem(
            int slot,
            String material,
            String name,
            String data,
            int amount) {}

    /**
     * An item crossing the wire: what the seller deposits and what the buyer
     * receives.
     *
     * <p>{@code data} is OPAQUE. The API stores the bytes and hands them back;
     * only the plugin serializes and deserializes, so an enchantment, a custom
     * name or durability cannot be lost in translation. {@code amount} is how
     * many copies of the SAME serialized unit.
     */
    /**
     * The item the player offers: one unit serialized opaque ({@code data}) plus
     * the display fields. {@code bannerPatterns} carries the banner layers
     * extracted from {@link org.bukkit.inventory.meta.BannerMeta} — the API
     * cannot read them out of the opaque payload, and the icon editor needs
     * exactly these layers to remember what the admin held.
     */
    public record ItemPayload(
            String material,
            String name,
            String data,
            @SerializedName("banner_patterns") List<BannerPattern> bannerPatterns,
            int amount) {}

    /**
     * An item the API hands over: {@code data} OR a recipe.
     *
     * <p>Two shapes because there are two kinds of item, and they cannot be the
     * same bytes:
     *
     * <ul>
     *   <li>A <b>player</b> item (a purchase, a withdrawal) is {@code data}: the
     *       opaque base64 the seller's hand was serialized into. The API never
     *       parses it.</li>
     *   <li>A <b>city</b> item has no seller and no bytes — the API sends the
     *       RECIPE (material, {@code enchants}, {@code lore}) and this plugin
     *       builds the {@link ItemStack} with the Paper API. A base64 payload
     *       generated outside the game would break on the next server upgrade and
     *       would not exist for Bedrock at all.</li>
     * </ul>
     *
     * <p>{@code enchants} may exceed the vanilla maximum on purpose: Eficiência
     * VI is the reward for reaching level 25, and the client draws what it is
     * told.
     */
    public record DeliveredItem(
            String material,
            String name,
            /** The opaque payload of a PLAYER item. Empty for a city item. */
            String data,
            int amount,
            /** The recipe of a CITY item. Empty for a player item. */
            List<Enchant> enchants,
            List<String> lore) {}

    /** One enchantment of a city item: a vanilla id plus a level. */
    public record Enchant(String id, int level) {}

    /**
     * One player's Simple Voice Chat snapshot, sent with every request while
     * that player is on the voice screens — the same route the profile stats
     * take.
     *
     * <p>It is not persisted: session, groups and members live in the voice
     * plugin's memory, and a database copy would lie on the first restart.
     *
     * <p>{@code password} is a boolean because the Simple Voice Chat API does
     * not expose a group's password ({@code Group} only has
     * {@code hasPassword()}). The password is typed in chat and validated by
     * the voice plugin itself.
     */
    public record Voice(
            boolean available,
            boolean dvc,
            boolean session,
            /**
             * The mod is in the PLAYER'S client ({@code isInstalled()} on their
             * voice connection).
             *
             * <p>It is not the same as {@code available}: the server can have the
             * voice plugin while this particular client opened the menu without
             * the mod. Telling the two apart is what lets the screen recognise
             * somebody who already has audio — before this, a player with the mod
             * saw the same "start the Discord bridge" as a player without it.
             */
            boolean mod,
            /**
             * That mod already handshook with the voice server
             * ({@code isConnected()}).
             *
             * <p>Installed but not connected is a real state: the mod is there
             * and a blocked UDP port kept it from talking. The screen says which
             * of the two it is.
             */
            boolean connected,
            String group,
            List<VoiceGroup> groups) {}

    /** A voice group and who is in it. {@code dvcId} is the friendly integer id
     * the DVC's {@code /dvc group join} accepts, or 0 when the DVC has none for
     * this group. Simple Voice Chat's {@code /voicechat join} refuses a client
     * without the mod, so a Bedrock player can only enter through this id. */
    public record VoiceGroup(
            String id,
            String name,
            String type,
            boolean password,
            int dvcId,
            List<VoiceMember> members) {}

    /** A group member. The UUID is what draws the head. */
    public record VoiceMember(String name, String uuid) {}

    /**
     * Body of {@code POST /v1/click}.
     *
     * <p>{@code admin} is the assertion that the player holds
     * {@code nascerdosol.admin}; the plugin only sends {@code true} after
     * checking. {@code prompt}/{@code text} appear only when answering a
     * question the API asked.
     */
    public record ClickRequest(
            String screen,
            Integer slot,
            String key,
            boolean admin,
            String prompt,
            String text,
            Player player,
            Stats stats,
            Voice voice,
            /**
             * The professions portrait, on every click.
             *
             * <p>A click can OPEN a professions screen, and the API renders that
             * new menu inside the click itself — so the numbers must be the ones
             * from the instant of the click, not from a later read.
             */
            java.util.Map<String, Object> professions,
            /**
             * The hearts portrait, only on screens that can draw one.
             *
             * <p>It rides the click (64 KB body) and never the GET: the catalog
             * is thirty hearts of lore and effects, larger than the ingress
             * buffers for a menu URL.
             */
            java.util.Map<String, Object> hearts,
            /**
             * The pets portrait (owned collection, species catalog, online
             * roster). Same reason as hearts: it only rides screens that can
             * draw or open pets, and the click body carries the roster.
             */
            java.util.Map<String, Object> pets,
            /**
             * The item in the player's hand, serialized by the plugin.
             *
             * <p>It rides EVERY click, because a click is what deposits the
             * stack (chest, selling bench) and asking the plugin to know which
             * clicks need it would duplicate the menu's rules here. The API
             * ignores it on screens that do not read it, and a navigation click
             * that carries a stale hand changes nothing.
             */
            ItemPayload held,
            /**
             * The item catalog on Orders screens. Sent only there: it is a few
             * thousand Material entries, so every other click pays nothing and
             * an old API ignores the field.
             */
            java.util.List<Material> materials,
            /**
             * Items deposited in the temporary chest on a confirm click. Absent
             * on ordinary menu clicks.
             */
            @SerializedName("chest") java.util.List<ChestItem> chest) {}

    /** One item of the Orders catalog: the Bukkit Material id and its display name. */
    public record Material(String id, String name) {}

    /** Player identity. The UUID is the key; the name is only ever displayed. */
    public record Player(String uuid, String name) {}

    /**
     * The answer of {@code POST /v1/players/joined}: whether THIS call credited
     * the one-time bonus. A replayed join reports {@code granted=false}, which
     * is what keeps the companion message from promising coins that were not
     * paid now.
     */
    public record Joined(
            boolean ok,
            boolean granted,
            long amount,
            long balance) {}

    /**
     * One slot of the native virtual chest, exactly as stored.
     *
     * <p>{@code data} is the same opaque base64 payload as {@link ItemPayload}:
     * one unit. {@code qty} is how many units sit in the slot.
     */
    public record NativeSlot(int slot, String material, String name, String data, int qty) {}

    /**
     * The whole native chest as the API sees it.
     *
     * <p>{@code version} is optimistic locking: a sync must present the version
     * it read, so a replayed or duplicated session is refused instead of
     * silently overwriting a newer state.
     */
    public record NativeChest(int version, List<NativeSlot> slots) {}

    /** Body of {@code POST /v1/storage/sync}. */
    public record NativeSync(Player player, int version, List<NativeSlot> slots) {}

    /** Answer of {@code POST /v1/storage/sync}: the new version. */
    public record SyncResult(boolean ok, int version) {}

    /**
     * Player statistics read from Paper. The API has no access to the world, so
     * it receives these numbers and only draws them.
     *
     * <p>The names are the contract with the API's statistics reader: a new
     * field here needs a matching one there.
     */
    public record Stats(
            @SerializedName("play_seconds") int playSeconds,
            @SerializedName("mobs_killed") int mobsKilled,
            @SerializedName("blocks_mined") int blocksMined,
            @SerializedName("items_used") int itemsUsed,
            @SerializedName("deaths") int deaths,
            @SerializedName("distance_cm") int distanceCm,
            @SerializedName("top_mob") String topMob,
            @SerializedName("top_mob_count") int topMobCount,
            @SerializedName("top_block") String topBlock,
            @SerializedName("top_block_count") int topBlockCount,
            // Full rankings, highest first. They never go in the GET query (a
            // list of names does not fit a URL): only the click body carries
            // them, and the click is what opens the detail screen.
            @SerializedName("mobs") List<StatLine> mobs,
            @SerializedName("blocks") List<StatLine> blocks,
            @SerializedName("items") List<StatLine> items,
            // PVP: how many PLAYERS this player killed. A total, not a list —
            // Paper records that it was a player, never which one.
            @SerializedName("players_killed") int playersKilled,
            // Fishing replaced the PvP missions: a calm stat that a lone
            // player can advance without hunting anybody.
            @SerializedName("fish_caught") int fishCaught) {}

    /**
     * One ranking row: the name the player reads, the count and the icon.
     *
     * <p>{@code icon} is a game material ({@code ENDERMAN_SPAWN_EGG},
     * {@code STONE}, {@code BREAD}). It travels from the plugin because only
     * Paper has {@code Material}/{@code EntityType}; the API cannot map a mob
     * name to a material without duplicating a ~800-entry table.
     */
    public record StatLine(
            @SerializedName("name") String name,
            @SerializedName("count") int count,
            @SerializedName("icon") String icon) {}

    /**
     * One player's numbers for the ranking, without the per-item lists.
     *
     * <p>Deliberately NOT {@link Stats}: the profile's portrait carries three
     * sorted lists that only the detail screens read, and the sweep would send
     * them for fifty players on every run. The ranking's axis is the total, so the
     * totals are what travel here.
     *
     * <p>The field names are the same vocabulary the click body uses. One spelling
     * per number, whoever sends it.
     */
    public record StatsPortrait(
            @SerializedName("uuid") String uuid,
            @SerializedName("name") String name,
            @SerializedName("play_seconds") long playSeconds,
            @SerializedName("mobs_killed") long mobsKilled,
            @SerializedName("blocks_mined") long blocksMined,
            @SerializedName("items_used") long itemsUsed,
            @SerializedName("deaths") long deaths,
            @SerializedName("distance_cm") long distanceCm,
            @SerializedName("players_killed") long playersKilled) {}

    /**
     * The sweep's batch: the portrait of EVERY player in one request.
     *
     * <p>A list and not a map keyed by UUID: the name is part of the identity the
     * ranking draws, and a JSON object keyed by uuid has no room for it.
     */
    public record StatsBatch(@SerializedName("players") List<StatsPortrait> players) {}

    /**
     * The batch answer: how many rows it carried, and how many really changed.
     *
     * <p>{@code changed} is the sweep's own health check — a run that reports
     * {@code 0} twice in a row on a busy server means the numbers stopped moving,
     * which is a bug worth seeing in the log.
     */
    public record StatsBatchAnswer(
            @SerializedName("players") int players,
            @SerializedName("changed") int changed) {}

    /**
     * One-time login code for the web portal, issued by
     * {@code POST /v1/portal/link-codes}.
     *
     * <p>{@code code} is 8 unambiguous uppercase characters, valid for 10
     * minutes and single use; {@code loginUrl} is the page where the player
     * enters name + code. It is a credential while alive, so it never goes to
     * the log.
     */
    public record PortalLink(
            @SerializedName("code") String code,
            @SerializedName("expires_at") String expiresAt,
            @SerializedName("login_url") String loginUrl) {}

    /**
     * Error body ({@code {"error": "..."}}). Named {@code error} and not
     * {@code message} so an error body can never be mistaken for a
     * {@link Result}.
     */
    public record ApiError(@SerializedName("error") String error) {}

    /* -------------------------------------------------------- notifications */

    /**
     * One player in the live-feed batch: who, from WHEN the API should look,
     * and the live mission portrait.
     *
     * <p>{@code since} is RFC3339 with nanos. The plugin keeps it in memory, per
     * player; a null/blank value means "no cursor yet" and the API falls back to
     * the inbox window.
     *
     * <p>{@code mission} is optional: Gson omits a null, and the API then skips
     * the "mission completed" notice for that player instead of guessing.
     */
    public record NotificationPlayer(
            @SerializedName("uuid") String uuid,
            @SerializedName("name") String name,
            @SerializedName("since") String since,
            @SerializedName("mission") NotificationMission mission) {}

    /**
     * The five numbers the daily missions measure, read fresh from Paper.
     *
     * <p>It is NOT the whole {@code Stats}: the ranking lists stay in the click
     * body, and a poll every three seconds must carry only what a mission needs.
     */
    public record NotificationMission(
            @SerializedName("play_seconds") int playSeconds,
            @SerializedName("mobs_killed") int mobsKilled,
            @SerializedName("blocks_mined") int blocksMined,
            @SerializedName("distance_cm") int distanceCm,
            @SerializedName("players_killed") int playersKilled,
            @SerializedName("fish_caught") int fishCaught) {}

    /** The batch request: everybody online, one round trip. */
    public record NotificationRequest(
            @SerializedName("players") List<NotificationPlayer> players) {}

    /** The batch answer: one feed per player, plus the server clock. */
    public record Notifications(
            @SerializedName("now") String now,
            @SerializedName("feeds") List<NotificationFeed> feeds) {}

    /**
     * One player's feed: the badge number and the events after the cursor.
     *
     * <p>The badge is the INBOX watermark count; the events are the "since the
     * last notice shown" slice. They are deliberately different numbers.
     */
    public record NotificationFeed(
            @SerializedName("uuid") String uuid,
            @SerializedName("unread") int unread,
            @SerializedName("events") List<NotificationEvent> events) {}

    /** One live notice. The plugin only draws it; it stores no copy. */
    public record NotificationEvent(
            @SerializedName("id") String id,
            @SerializedName("kind") String kind,
            @SerializedName("title") String title,
            @SerializedName("detail") String detail,
            @SerializedName("material") String material) {}

    /* ------------------------------------------------------------- changelog */

    /** The newest published changelog entry, or null when none exists. */
    public record ChangelogSnapshot(
            @SerializedName("latest") ChangelogEntry latest) {}

    /** One published changelog entry, shown on the world board. */
    public record ChangelogEntry(
            @SerializedName("id") long id,
            @SerializedName("title") String title,
            @SerializedName("body") String body,
            @SerializedName("author_uuid") String authorUuid,
            @SerializedName("author_name") String authorName,
            @SerializedName("created_at") String createdAt) {}
}
