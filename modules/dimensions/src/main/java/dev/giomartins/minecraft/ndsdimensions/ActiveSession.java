package dev.giomartins.minecraft.ndsdimensions;

/** One active paid pass while the player is online. */
final class ActiveSession {

    private final String sessionId;
    private final String playerName;
    private final String dimension;
    private final long price;
    private final int durationSeconds;
    private final long expiresAtMillis;

    boolean warned5m;
    boolean warned1m;
    boolean warned10s;

    ActiveSession(String sessionId, String playerName, String dimension, long price,
                  int durationSeconds, long expiresAtMillis) {
        this.sessionId = sessionId;
        this.playerName = playerName;
        this.dimension = dimension;
        this.price = price;
        this.durationSeconds = durationSeconds;
        this.expiresAtMillis = expiresAtMillis;
    }

    String sessionId() {
        return sessionId;
    }

    String playerName() {
        return playerName;
    }

    String dimension() {
        return dimension;
    }

    long price() {
        return price;
    }

    int durationSeconds() {
        return durationSeconds;
    }

    long expiresAtMillis() {
        return expiresAtMillis;
    }

    long remainingSeconds(long now) {
        long remainingMillis = expiresAtMillis - now;
        if (remainingMillis <= 0) {
            return 0;
        }
        return (remainingMillis + 999) / 1000;
    }
}
