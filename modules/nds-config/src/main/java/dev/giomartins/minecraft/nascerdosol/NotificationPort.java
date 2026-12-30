package dev.giomartins.minecraft.nascerdosol;

import java.util.UUID;

/** Read-only view of the live notification feed, consumed by the sidebar. */
public interface NotificationPort {

    /** The inbox badge of one player; zero until the first answer. */
    int unreadOf(UUID player);

    static NotificationPort none() {
        return player -> 0;
    }
}
