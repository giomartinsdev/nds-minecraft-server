package dev.giomartins.minecraft.nascerdosol;

import java.lang.reflect.Method;
import java.util.List;
import java.util.UUID;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.geysermc.cumulus.form.Form;
import org.geysermc.cumulus.form.SimpleForm;
import org.geysermc.cumulus.util.FormImage;

/**
 * The Bedrock surface of the v2 menu: a native Floodgate form.
 *
 * <p>Floodgate already ships Cumulus inside its jar (the same form engine every
 * Bedrock menu plugin uses), so no extra plugin is needed. The form is built at
 * open time from the API render — the buttons are not a fixed config, which is
 * what keeps rankings, polls and the shop live.
 *
 * <p><b>Class loading:</b> this class is never referenced by name from the
 * plugin's main path. {@link PortalSurfaces} loads it reflectively only when
 * Floodgate is present, so a Java-only server never resolves the Cumulus
 * classes and the plugin keeps working without the jar.
 */
final class BedrockPortal implements PortalSurface {

    private final Plugin plugin;

    BedrockPortal(Plugin plugin) {
        this.plugin = plugin;
    }

    @Override
    public void open(Player player, Dto.Render render, Consumer<String> choose) {
        List<Dto.Item> items = Portal.buttons(render);
        if (items.isEmpty()) {
            player.sendMessage(Renderer.text("&cEste menu ainda não tem opções."));
            return;
        }

        SimpleForm.Builder form = SimpleForm.builder().title(Portal.plain(render.title()));

        String content = Portal.content(render);
        if (!content.isBlank()) {
            form.content(content);
        }

        for (Dto.Item item : items) {
            String label = Portal.plain(item.name());
            // The model first: it is the artist's art, shipped by the Bedrock
            // UI pack. The material is the fallback for a button the admin
            // never gave a model to (and for a client without the pack).
            String texture = Portal.texture(item.material(), item.model());
            if (texture == null) {
                form.button(label);
            } else {
                form.button(label, FormImage.of(FormImage.Type.PATH, texture));
            }
        }

        // The response runs on the Netty thread that decoded the form. The whole
        // menu path (inventory read, Bukkit call, HTTP) belongs to the main
        // thread, so the hop happens before anything is touched.
        form.validResultHandler(response -> {
            int index = response.clickedButtonId();
            if (index < 0 || index >= items.size()) {
                return;
            }
            String key = items.get(index).key();
            Bukkit.getScheduler().runTask(plugin, () -> choose.accept(key));
        });
        form.closedOrInvalidResultHandler(() -> {
            // Closing is a normal way out of a form; nothing to undo.
        });

        if (!send(player, form.build())) {
            player.sendMessage(Renderer.text("&cO formulário não pôde ser aberto agora."));
        }
    }

    /**
     * Floodgate is reached by reflection so the API snapshot never enters the
     * build. The Cumulus {@code Form} type is the one Floodgate itself exposes,
     * because this plugin does not bundle Cumulus.
     */
    private static boolean send(Player player, Form form) {
        try {
            Class<?> apiClass = Class.forName("org.geysermc.floodgate.api.FloodgateApi");
            Object api = apiClass.getMethod("getInstance").invoke(null);
            Method send = apiClass.getMethod("sendForm", UUID.class, Form.class);
            return Boolean.TRUE.equals(send.invoke(api, player.getUniqueId(), form));
        } catch (Throwable failed) {
            return false;
        }
    }
}
