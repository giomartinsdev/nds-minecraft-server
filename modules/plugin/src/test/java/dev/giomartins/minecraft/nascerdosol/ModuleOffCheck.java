package dev.giomartins.minecraft.nascerdosol;

import java.util.List;

/**
 * Self-check for {@link MenuSession#moduleOff}. No framework, no server: this
 * is the rule that decides whether the admin's switchboard actually reaches the
 * native chest, so it earns a runnable check.
 *
 * <pre>
 *   javac -d /tmp/modoff Dto.java MenuSession.java ModuleOffCheck.java
 *   java -cp /tmp/modoff dev.giomartins.minecraft.nascerdosol.ModuleOffCheck
 * </pre>
 *
 * <p>{@code MenuSession} needs Bukkit to load, so this check compiles it only
 * through the static method it owns. Kept in one file with no imports from the
 * server on purpose.
 */
public final class ModuleOffCheck {

    public static void main(String[] args) {
        // The kernel's notice, exactly as the API sends it.
        check(MenuSession.moduleOff(render("menu.module_off.storage", "BARRIER")),
                "the notice means off");
        check(MenuSession.moduleOff(render(
                "storage.glass.0", "GRAY_STAINED_GLASS_PANE",
                "menu.module_off.shelf", "BARRIER")),
                "the notice anywhere in the grid means off");

        // A normal chest render: the module is ON, the native chest must open.
        reject(MenuSession.moduleOff(render(
                "storage.slot.0", "STONE",
                "storage.close", "BLACK_BANNER")),
                "no notice means on");
        reject(MenuSession.moduleOff(render()), "an empty render is not off");
        reject(MenuSession.moduleOff(null), "a null render is not off");

        // The key is the contract, not the LOOK: an admin may recolor the notice,
        // and a BARRIER somewhere else must not be mistaken for it.
        reject(MenuSession.moduleOff(render("storage.full", "BARRIER")),
                "a BARRIER that is not the notice is not off");

        System.out.println("moduleOff: todos os casos passaram");
    }

    private static Dto.Render render(String... keyMaterialPairs) {
        Dto.Item[] items = new Dto.Item[keyMaterialPairs.length / 2];
        for (int i = 0; i < keyMaterialPairs.length; i += 2) {
            items[i / 2] = new Dto.Item(i / 2, keyMaterialPairs[i], keyMaterialPairs[i + 1],
                    " ", List.of(), 1, false, null, null, null, null);
        }
        return new Dto.Render("storage", "Baú virtual", 54, List.of(items));
    }

    private static void check(boolean ok, String what) {
        if (!ok) {
            throw new AssertionError(what);
        }
    }

    private static void reject(boolean ok, String what) {
        if (ok) {
            throw new AssertionError(what);
        }
    }
}
