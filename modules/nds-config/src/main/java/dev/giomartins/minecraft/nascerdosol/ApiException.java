package dev.giomartins.minecraft.nascerdosol;

/**
 * Transport or protocol failure while talking to the menu API.
 *
 * <p>Carries the HTTP status so callers can tell "the API is down" (status 0)
 * from "you are not allowed" (403). Those two deserve different messages: one
 * asks the player to retry, the other never will succeed.
 */
public final class ApiException extends RuntimeException {

    private final int status;

    public ApiException(String message) {
        this(message, 0, null);
    }

    public ApiException(String message, Throwable cause) {
        this(message, 0, cause);
    }

    public ApiException(String message, int status) {
        this(message, status, null);
    }

    private ApiException(String message, int status, Throwable cause) {
        super(message, cause);
        this.status = status;
    }

    /** HTTP status when the failure came from a response, {@code 0} for network. */
    public int status() {
        return status;
    }

    /** The API refused because the sender is not an admin. */
    public boolean isForbidden() {
        return status == 403;
    }
}
