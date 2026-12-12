package br.com.nocki.sdk;

import java.util.Map;

/** An API refusal (or a network failure, with status 0). */
public class NockiException extends RuntimeException {
    private static final long serialVersionUID = 1L;

    private final int status;
    private final String code;
    private final double retryAfterSeconds;
    private final boolean global;

    public NockiException(int status, String code, String message, double retryAfterSeconds, boolean global, Throwable cause) {
        super("nocki: " + status + " " + code + ": " + message, cause);
        this.status = status;
        this.code = code;
        this.retryAfterSeconds = retryAfterSeconds;
        this.global = global;
    }

    static NockiException from(int status, String body) {
        String code = "";
        String message = "";
        double retryAfter = 0;
        boolean global = false;
        try {
            Map<String, Object> envelope = Json.parseObject(body == null || body.isBlank() ? "{}" : body);
            Map<String, Object> error = Interaction.map(envelope.get("error"));
            code = Interaction.text(error.get("code"));
            message = Interaction.text(error.get("message"));
            if (envelope.get("retry_after") instanceof Number number) retryAfter = number.doubleValue();
            global = Boolean.TRUE.equals(envelope.get("global"));
        } catch (IllegalArgumentException ignored) {
            message = body == null ? "" : body;
        }
        return new NockiException(status, code, message, retryAfter, global, null);
    }

    public int status() {
        return status;
    }

    public String code() {
        return code;
    }

    /** On a 429: how many seconds to wait. */
    public double retryAfterSeconds() {
        return retryAfterSeconds;
    }

    /** On a 429: whether it was the bot-wide limit (not the route's). */
    public boolean global() {
        return global;
    }
}
