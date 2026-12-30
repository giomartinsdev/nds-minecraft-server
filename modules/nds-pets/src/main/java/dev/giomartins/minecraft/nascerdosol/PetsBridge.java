package dev.giomartins.minecraft.nascerdosol;

import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.ChatColor;
import org.bukkit.Location;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * Bridge to FreeMinecraftModels (FMM): reads the pets portrait (player
 * collection, species catalog and online roster) and applies the lines
 * {@code pets ...} decided by the API.
 *
 * <p>Ownership lives in the player's PDC, inside FMM. The menu plugin does not
 * depend on the FMM jar at compile time: as FMM may not be installed (or may be
 * updated without recompiling this jar), the contract is by reflection over
 * {@code PetManager}, the other plugin's singleton. Without FMM, the screen says
 * "unavailable" instead of breaking the menu.
 */
public final class PetsBridge implements PetsPort {

    private static final String PLUGIN_NAME = "FreeMinecraftModels";
    private static final String MANAGER_CLASS =
            "com.magmaguy.freeminecraftmodels.pets.PetManager";
    private static final String PROP_CLASS =
            "com.magmaguy.freeminecraftmodels.customentity.PropEntity";

    private final Plugin plugin;
    /** Resolved once, then trusted while the plugin is enabled. */
    private Plugin source;
    private volatile boolean warned;
    private volatile boolean traced;
    private volatile boolean logged;

    public PetsBridge(Plugin plugin) {
        this.plugin = plugin;
    }

    /**
     * The pets portrait that API screens draw.
     *
     * <p>The admin roster only goes in the click body (64 KB). In a GET it travels in the
     * URL, and the catalog of 16 species plus the online list exceeds the
     * ingress/Cloudflare limit (414 Request-URI Too Large).
     *
     * @param withRoster includes the list of online players' pets (click only)
     * @return {@code null} when the screen does not use pets or FMM is not there
     */
    @Override
    public Map<String, Object> payload(Player viewer, String screen, boolean withRoster) {
        if (!relevant(screen)) {
            return null;
        }
        Object manager = manager();
        if (manager == null) {
            return null;
        }
        try {
            Map<String, Object> out = new LinkedHashMap<>();
            out.put("available", true);

            List<Map<String, Object>> catalog = catalogOf(manager);
            Map<String, String> names = new LinkedHashMap<>();
            for (Map<String, Object> species : catalog) {
                names.put(String.valueOf(species.get("id")), String.valueOf(species.get("name")));
            }
            out.put("catalog", catalog);
            out.put("owned", ownedOf(manager, viewer, names));

            List<Map<String, Object>> roster = new ArrayList<>();
            if (withRoster && viewer.hasPermission(ApiClient.ADMIN_PERMISSION)) {
                for (Player online : Bukkit.getOnlinePlayers()) {
                    Map<String, Object> row = new LinkedHashMap<>();
                    row.put("uuid", online.getUniqueId().toString());
                    row.put("name", online.getName());
                    row.put("pets", ownedOf(manager, online, names));
                    roster.add(row);
                }
            }
            out.put("roster", roster);

            if (!logged) {
                logged = true;
                plugin.getLogger().info("pets bridge: " + catalog.size()
                        + " espécie(s), " + ((List<?>) out.get("owned")).size()
                        + " pet(s) de " + viewer.getName());
            }
            return out;
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            warnOnce("pets bridge: montar retrato falhou: " + cause);
            if (!traced) {
                traced = true;
                cause.printStackTrace();
            }
            return null;
        }
    }

    /**
     * Applies a player or admin {@code pets ...} verb.
     *
     * @param actor who clicked (already an admin when the verb starts with "admin")
     * @param args text after {@code pets}
     * @return the lines to show the player
     */
    @Override
    public List<String> apply(Player actor, String args) {
        Object manager = manager();
        if (manager == null) {
            return List.of("&cOs pets não estão disponíveis neste servidor.");
        }
        try {
            String trimmed = args == null ? "" : args.trim();
            String[] parts = trimmed.isEmpty() ? new String[0] : trimmed.split("\\s+", 4);
            if (parts.length == 0) {
                return List.of("&7Uso: pets equipar|desequipar|renomear ...");
            }
            String verb = parts[0].toLowerCase(Locale.ROOT);
            switch (verb) {
                case "equipar":
                    if (parts.length < 2) {
                        return List.of("&7Qual pet?");
                    }
                    return equip(manager, actor, parts[1]);
                case "desequipar":
                    if (parts.length < 2) {
                        return List.of("&7Qual pet?");
                    }
                    return unequip(manager, actor, parts[1]);
                case "renomear":
                    if (parts.length < 3) {
                        return List.of("&7Faltou o novo nome.");
                    }
                    return rename(manager, actor, parts[1], parts[2]);
                case "admin":
                    if (!actor.hasPermission(ApiClient.ADMIN_PERMISSION)) {
                        return List.of("&cSó para admins.");
                    }
                    if (parts.length < 3) {
                        return List.of("&7Uso: pets admin dar|soltar <jogador> ...");
                    }
                    return admin(manager, actor, parts[1].toLowerCase(Locale.ROOT),
                            parts[2], parts.length >= 4 ? parts[3] : "");
                default:
                    return List.of("&7Verbo de pets desconhecido.");
            }
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            plugin.getLogger().warning("pets bridge: aplicar '" + args + "' falhou: " + cause);
            return List.of("&cNão foi possível aplicar essa ação de pet.");
        }
    }

    /**
     * Delivers a species to the player and returns the id of the created pet.
     *
     * @return the new pet id, or {@code null} when FMM refused / does not exist
     */
    @Override
    public String givePet(Player player, String speciesId) {
        Object manager = manager();
        if (manager == null) {
            return null;
        }
        try {
            if (ownsSpecies(manager, player, speciesId)) {
                return null;
            }
            return giveRecord(manager, player, speciesId);
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            plugin.getLogger().warning("pets bridge: dar pet '" + speciesId + "' a "
                    + player.getName() + " falhou: " + cause);
            return null;
        }
    }

    /**
     * Lists an online player's pets for the panel/console: id, species,
     * name and whether it is active. Useful for an admin to release a pet without opening the menu.
     */
    @Override
    public List<String> ownedSummary(Player target) {
        Object manager = manager();
        if (manager == null) {
            return List.of("&cOs pets não estão disponíveis neste servidor.");
        }
        try {
            Object collection = collection(manager, target);
            List<String> out = new ArrayList<>();
            for (Object record : petsOf(collection)) {
                String id = String.valueOf(field(record, "id"));
                String species = String.valueOf(field(record, "species"));
                Object nameValue = field(record, "name");
                String name = nameValue == null ? "" : String.valueOf(nameValue);
                boolean equipped = Boolean.TRUE.equals(field(record, "equipped"));
                out.add("&f" + id + " &7| &a" + species + " &7| &f"
                        + (name.isBlank() ? "(sem nome)" : name)
                        + " &7| " + (equipped ? "&aativo" : "&7inativo"));
            }
            if (out.isEmpty()) {
                out.add("&7Nenhum pet.");
            }
            return out;
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            plugin.getLogger().warning("pets bridge: listar pets de " + target.getName()
                    + " falhou: " + cause);
            return List.of("&cNão foi possível listar os pets.");
        }
    }

    /** Releases a pet by id, bypassing the actor's permission (console/admin). */
    @Override
    public List<String> adminRelease(Player target, String petId) {
        Object manager = manager();
        if (manager == null) {
            return List.of("&cOs pets não estão disponíveis neste servidor.");
        }
        try {
            Object collection = collection(manager, target);
            Object record = findRecord(collection, petId);
            if (record == null) {
                return List.of("&7Esse pet não é de " + target.getName() + ".");
            }
            call(manager, "release", new Class<?>[] {Player.class, record.getClass()},
                    target, record);
            return List.of("&aPet solto de " + target.getName() + ".");
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            plugin.getLogger().warning("pets bridge: soltar pet '" + petId + "' de "
                    + target.getName() + " falhou: " + cause);
            return List.of("&cNão foi possível soltar esse pet.");
        }
    }

    /** Whether the FMM plugin answered. */
    @Override
    public boolean available() {
        return manager() != null;
    }

    /**
     * Ensures an EXAMPLE pet (static FMM prop) at that point.
     *
     * <p>Used by decorative villagers: the pet is only a live FMM showcase,
     * it belongs to nobody. Wild pets do not work here because FMM collects them
     * in COSMETIC mode; a {@code PropEntity} is persistent, restored by
     * FMM itself when loading the chunk and has no AI and no owner. If a prop of
     * the same model already exists in the same block, reuse it instead of duplicating.
     */
    @Override
    public boolean ensureExample(String speciesId, Location location) {
        Object manager = manager();
        if (manager == null) {
            return false;
        }
        try {
            Object species = call(manager, "species", new Class<?>[] {String.class}, speciesId);
            if (species == null) {
                warnOnce("pets bridge: espécie de exemplo '" + speciesId
                        + "' não existe no FMM; exemplo não nasceu.");
                return false;
            }
            Object model = call(species, "model", new Class<?>[] {});
            String modelId = model == null ? speciesId : String.valueOf(model);
            Class<?> propClass = Class.forName(PROP_CLASS);
            Object existing = propClass
                    .getMethod("hasLoadedPropOnSameBlock", String.class, Location.class)
                    .invoke(null, modelId, location);
            if (Boolean.TRUE.equals(existing)) {
                return true;
            }
            Object spawned = propClass
                    .getMethod("spawnPropEntity", String.class, Location.class)
                    .invoke(null, modelId, location);
            if (spawned == null) {
                plugin.getLogger().warning("pets bridge: FMM recusou o exemplo '"
                        + speciesId + "' (" + modelId + ") em " + shortLocation(location));
                return false;
            }
            plugin.getLogger().info("pets bridge: pet de exemplo '" + speciesId
                    + "' (" + modelId + ") criado em " + shortLocation(location));
            return true;
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            plugin.getLogger().warning("pets bridge: criar exemplo '" + speciesId
                    + "' falhou: " + cause);
            return false;
        }
    }

    private static String shortLocation(Location location) {
        return String.format(Locale.ROOT, "%s %.1f %.1f %.1f",
                location.getWorld() == null ? "?" : location.getWorld().getName(),
                location.getX(), location.getY(), location.getZ());
    }

    /** How many pets the player has in the FMM collection (0 when unavailable). */
    @Override
    public int ownedCount(Player player) {
        Object manager = manager();
        if (manager == null) {
            return 0;
        }
        try {
            return petsOf(collection(manager, player)).size();
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            warnOnce("pets bridge: contar pets falhou: " + cause);
            return 0;
        }
    }

    /** The screens that can draw (or open on click) the pets portrait. */
    public static boolean relevant(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals("pets")
                || base.equals("pets_shop")
                || base.equals("pets_manage")
                || base.equals("admin_pets")
                // The doors live in the hubs: clicking one renders the
                // pets screen inside the click itself, so the portrait
                // also needs to travel in those menus.
                || base.equals("nds")
                || base.equals("ndsa")
                || base.equals("admin");
    }

    /* ------------------------------------------------------------- verbs */

    private List<String> equip(Object manager, Player actor, String petId)
            throws ReflectiveOperationException {
        Object collection = collection(manager, actor);
        Object record = findRecord(collection, petId);
        if (record == null) {
            return List.of("&7Você não tem mais esse pet.");
        }
        SEARCH:
        for (Object other : petsOf(collection)) {
            if (other == record || Boolean.FALSE.equals(field(other, "equipped"))) {
                continue;
            }
            call(manager, "unequip", new Class<?>[] {Player.class, other.getClass()}, actor, other);
            continue SEARCH;
        }
        if (Boolean.TRUE.equals(field(record, "equipped"))) {
            return List.of("&7Esse pet já está ativo.");
        }
        Object result = call(manager, "equip",
                new Class<?>[] {Player.class, record.getClass()}, actor, record);
        if (result instanceof Boolean ok && !ok) {
            return List.of("&cNão foi possível ativar esse pet.");
        }
        return List.of("&aPet ativado.");
    }

    private List<String> unequip(Object manager, Player actor, String petId)
            throws ReflectiveOperationException {
        Object collection = collection(manager, actor);
        Object record = findRecord(collection, petId);
        if (record == null) {
            return List.of("&7Você não tem mais esse pet.");
        }
        if (!Boolean.TRUE.equals(field(record, "equipped"))) {
            return List.of("&7Esse pet já está desativado.");
        }
        call(manager, "unequip", new Class<?>[] {Player.class, record.getClass()}, actor, record);
        return List.of("&ePet desativado.");
    }

    private List<String> rename(Object manager, Player actor, String petId, String rawName)
            throws ReflectiveOperationException {
        Object collection = collection(manager, actor);
        Object record = findRecord(collection, petId);
        if (record == null) {
            return List.of("&7Você não tem mais esse pet.");
        }
        String name = rawName == null ? "" : rawName.trim();
        if (name.isEmpty()) {
            return List.of("&cO nome não pode ficar vazio.");
        }
        if (name.length() > 24) {
            name = name.substring(0, 24);
        }
        Field nameField = record.getClass().getField("name");
        nameField.set(record, name);
        call(collection, "save", new Class<?>[] {});
        Object modeled = liveModel(manager, actor.getUniqueId(), petId);
        if (modeled != null) {
            String display = ChatColor.translateAlternateColorCodes('&', name);
            call(modeled, "setDisplayName", new Class<?>[] {String.class}, display);
        }
        return List.of("&aPet renomeado para &f" + name + "&a.");
    }

    private List<String> admin(Object manager, Player actor, String verb, String targetName,
                               String tail) throws ReflectiveOperationException {
        Player target = findOnline(targetName);
        if (target == null) {
            return List.of("&7Esse jogador não está online.");
        }
        if (verb.equals("dar")) {
            String speciesId = tail.trim();
            if (speciesId.isEmpty()) {
                return List.of("&7Qual espécie?");
            }
            if (ownsSpecies(manager, target, speciesId)) {
                return List.of("&7" + target.getName() + " já tem essa espécie.");
            }
            String id = giveRecord(manager, target, speciesId);
            if (id == null) {
                return List.of("&cEspécie desconhecida ou não foi possível dar o pet.");
            }
            return List.of("&aPet dado a " + target.getName() + ".");
        }
        if (verb.equals("soltar")) {
            String petId = tail.trim();
            Object collection = collection(manager, target);
            Object record = findRecord(collection, petId);
            if (record == null) {
                return List.of("&7Esse pet não é mais dele.");
            }
            call(manager, "release", new Class<?>[] {Player.class, record.getClass()},
                    target, record);
            return List.of("&aPet solto de " + target.getName() + ".");
        }
        return List.of("&7Verbo de admin desconhecido.");
    }

    private String giveRecord(Object manager, Player target, String speciesId)
            throws ReflectiveOperationException {
        Object species = call(manager, "species", new Class<?>[] {String.class}, speciesId);
        if (species == null) {
            return null;
        }
        Object modelValue = call(species, "model", new Class<?>[] {});
        String model = modelValue == null ? speciesId : String.valueOf(modelValue);
        Object record = call(manager, "give",
                new Class<?>[] {Player.class, species.getClass(), String.class},
                target, species, model);
        if (record == null) {
            return null;
        }
        Object id = field(record, "id");
        return id == null ? null : String.valueOf(id);
    }

    private boolean ownsSpecies(Object manager, Player player, String speciesId)
            throws ReflectiveOperationException {
        Object collection = collection(manager, player);
        for (Object record : petsOf(collection)) {
            Object species = field(record, "species");
            if (speciesId.equalsIgnoreCase(String.valueOf(species))) {
                return true;
            }
        }
        return false;
    }

    private Player findOnline(String name) {
        for (Player online : Bukkit.getOnlinePlayers()) {
            if (online.getName().equalsIgnoreCase(name)) {
                return online;
            }
        }
        return null;
    }

    /* ---------------------------------------------------------- portrait */

    private List<Map<String, Object>> catalogOf(Object manager)
            throws ReflectiveOperationException {
        List<Map<String, Object>> out = new ArrayList<>();
        Object value = call(manager, "species", new Class<?>[] {});
        if (!(value instanceof Collection<?> speciesList)) {
            return out;
        }
        for (Object species : speciesList) {
            String id = String.valueOf(call(species, "id", new Class<?>[] {}));
            Object nameValue = call(species, "name", new Class<?>[] {});
            String name = nameValue == null || String.valueOf(nameValue).isBlank()
                    ? id : String.valueOf(nameValue);
            Object modelValue = call(species, "model", new Class<?>[] {});
            String model = modelValue == null ? id : String.valueOf(modelValue);
            Object iconValue = call(species, "icon", new Class<?>[] {});
            String icon = iconValue == null ? "" : String.valueOf(iconValue);
            if (icon.isBlank() || icon.equalsIgnoreCase("AIR")) {
                icon = "BONE";
            }
            Map<String, Object> row = new LinkedHashMap<>();
            row.put("id", id);
            row.put("name", name);
            row.put("model", model);
            row.put("icon", icon);
            out.add(row);
        }
        return out;
    }

    private List<Map<String, Object>> ownedOf(Object manager, Player player,
                                               Map<String, String> names)
            throws ReflectiveOperationException {
        List<Map<String, Object>> out = new ArrayList<>();
        Object collection = collection(manager, player);
        for (Object record : petsOf(collection)) {
            String id = String.valueOf(field(record, "id"));
            String species = String.valueOf(field(record, "species"));
            Object modelValue = field(record, "model");
            String model = modelValue == null ? "" : String.valueOf(modelValue);
            Object nameValue = field(record, "name");
            String name = nameValue == null ? "" : String.valueOf(nameValue);
            String display = name.isBlank() ? names.getOrDefault(species, species) : name;
            Map<String, Object> row = new LinkedHashMap<>();
            row.put("id", id);
            row.put("species", species);
            row.put("model", model);
            row.put("name", name);
            row.put("display_name", display);
            row.put("baby", Boolean.TRUE.equals(field(record, "baby")));
            row.put("equipped", Boolean.TRUE.equals(field(record, "equipped")));
            out.add(row);
        }
        return out;
    }

    /* --------------------------------------------------------- reflection */

    private Object collection(Object manager, Player player) throws ReflectiveOperationException {
        return call(manager, "collection", new Class<?>[] {Player.class}, player);
    }

    private static List<?> petsOf(Object collection) throws ReflectiveOperationException {
        Object value = call(collection, "pets", new Class<?>[] {});
        if (value instanceof List<?> list) {
            return list;
        }
        if (value instanceof Collection<?> collectionOf) {
            return new ArrayList<>(collectionOf);
        }
        return List.of();
    }

    private static Object findRecord(Object collection, String petId)
            throws ReflectiveOperationException {
        for (Object record : petsOf(collection)) {
            Object id = field(record, "id");
            if (id != null && petId.equals(String.valueOf(id))) {
                return record;
            }
        }
        return null;
    }

    private static Object field(Object target, String name) throws ReflectiveOperationException {
        Field field = target.getClass().getField(name);
        return field.get(target);
    }

    private static Object call(Object target, String name, Class<?>[] types, Object... args)
            throws ReflectiveOperationException {
        Method method = target.getClass().getMethod(name, types);
        return method.invoke(target, args);
    }

    private Object liveModel(Object manager, UUID owner, String petId)
            throws ReflectiveOperationException {
        Object value = call(manager, "pets", new Class<?>[] {});
        if (!(value instanceof Collection<?> controls)) {
            return null;
        }
        for (Object control : controls) {
            Object ownerId = call(control, "ownerId", new Class<?>[] {});
            if (!owner.equals(ownerId)) {
                continue;
            }
            Object record = call(control, "record", new Class<?>[] {});
            if (record == null) {
                continue;
            }
            Object id = field(record, "id");
            if (petId.equals(String.valueOf(id))) {
                return call(control, "modeled", new Class<?>[] {});
            }
        }
        return null;
    }

    /**
     * The {@code PetManager} singleton, or {@code null} when FMM is not
     * installed. Does not keep the instance: an FMM reload would replace the object.
     */
    private Object manager() {
        Plugin jar = source();
        if (jar == null) {
            return null;
        }
        try {
            Class<?> cls = Class.forName(MANAGER_CLASS, true, jar.getClass().getClassLoader());
            return cls.getMethod("get").invoke(null);
        } catch (ReflectiveOperationException | RuntimeException e) {
            Throwable cause = unwrap(e);
            warnOnce("pets bridge: PetManager indisponível: " + cause);
            return null;
        }
    }

    private Plugin source() {
        Plugin cached = source;
        if (cached != null && cached.isEnabled()) {
            return cached;
        }
        source = null;
        Plugin found = Bukkit.getPluginManager().getPlugin(PLUGIN_NAME);
        if (found == null || !found.isEnabled()) {
            return null;
        }
        source = found;
        return found;
    }

    private void warnOnce(String message) {
        if (warned) {
            return;
        }
        warned = true;
        plugin.getLogger().warning(message);
    }

    private static Throwable unwrap(Throwable error) {
        if (error instanceof InvocationTargetException ite && ite.getCause() != null) {
            return ite.getCause();
        }
        return error;
    }
}
