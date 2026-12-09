package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.entity.Player;

/**
 * What the plugin knows about voice, behind an interface with NO Simple Voice
 * Chat class in its signature.
 *
 * <p>Why the interface exists: the voice chat API is {@code provided} and the
 * voice plugin may not be installed. If {@code NascerDoSolPlugin} held a field
 * of a concrete type that implements {@code VoicechatPlugin}, merely loading the
 * class would resolve the missing interface and the whole plugin would die with
 * {@code NoClassDefFoundError} — including the voting menu, which has nothing to
 * do with voice.
 *
 * <p>With this interface the field is safe. The real implementation
 * ({@link VoiceGroups}) is only instantiated when Simple Voice Chat is present,
 * and the {@code catch (Throwable)} of whoever creates it covers the case where
 * the jar is there but the API is not.
 */
interface VoiceSource {

    /**
     * Registers the plugin with the voice chat API. Call it on enable, before
     * any player opens a menu.
     */
    void register();

    /**
     * The player's snapshot NOW: session state, groups and who is in each one.
     *
     * <p>Main thread only: the snapshot walks online players and the Bukkit API
     * is not thread-safe.
     */
    Dto.Voice snapshot(Player player);

    /** The same snapshot from a server without voice: everything false, no groups. */
    static VoiceSource none() {
        return new VoiceSource() {
            @Override
            public void register() {
                // Without the voice plugin there is nothing to register.
            }

            @Override
            public Dto.Voice snapshot(Player player) {
                return new Dto.Voice(false, false, false, false, false, null, java.util.List.of());
            }
        };
    }
}
