package br.com.nocki.sdk;

import java.io.IOException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;

/**
 * Client for the REST routes under {@code /api/public/v1}, with the bot token,
 * honoring rate limits (a 429 is retried after {@code retry_after}).
 *
 * <pre>{@code
 * NockiClient client = new NockiClient("https://nocki.example", System.getenv("NOCKI_BOT_TOKEN"));
 * client.sendMessage(channelId, Message.of("Hello"));
 * }</pre>
 */
public final class NockiClient {
    static final String USER_AGENT = "nocki-sdk-java/0.1";

    private final String baseUrl;
    private final String token;
    private final HttpClient http;
    private int maxRetries = 3;
    private Consumer<RateLimit> onRateLimit;

    public NockiClient(String baseUrl, String token) {
        this(baseUrl, token, HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(15)).build());
    }

    public NockiClient(String baseUrl, String token, HttpClient http) {
        this.baseUrl = baseUrl.replaceAll("/+$", "");
        this.token = token;
        this.http = http;
    }

    /** How many times to retry a call that got a 429. Default: 3. */
    public NockiClient maxRetries(int retries) {
        this.maxRetries = retries;
        return this;
    }

    /** Receives the {@code X-RateLimit-*} headers of each response, to pace the bot before a 429. */
    public NockiClient onRateLimit(Consumer<RateLimit> listener) {
        this.onRateLimit = listener;
        return this;
    }

    /** What the {@code X-RateLimit-*} headers of a response said. */
    public record RateLimit(int limit, int remaining, double resetAfterSeconds, String bucket) {}

    /** Raw call: returns the parsed JSON body (or {@code null}). */
    public Object request(String method, String path, Object body, boolean auth) {
        String payload = body == null ? null : Json.write(body);
        for (int attempt = 0; ; attempt++) {
            HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create(baseUrl + path))
                    .timeout(Duration.ofSeconds(15))
                    .header("User-Agent", USER_AGENT)
                    .method(method, payload == null
                            ? HttpRequest.BodyPublishers.noBody()
                            : HttpRequest.BodyPublishers.ofString(payload, StandardCharsets.UTF_8));
            if (payload != null) builder.header("Content-Type", "application/json");
            if (auth) builder.header("Authorization", "Bot " + token);

            HttpResponse<String> response;
            try {
                response = http.send(builder.build(), HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
            } catch (IOException e) {
                throw new NockiException(0, "network_error", e.getMessage(), 0, false, e);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                throw new NockiException(0, "interrupted", "the call was interrupted", 0, false, e);
            }
            if (onRateLimit != null) {
                response.headers().firstValue("X-RateLimit-Bucket").ifPresent(bucket -> onRateLimit.accept(new RateLimit(
                        intHeader(response, "X-RateLimit-Limit"),
                        intHeader(response, "X-RateLimit-Remaining"),
                        Double.parseDouble(response.headers().firstValue("X-RateLimit-Reset-After").orElse("0")),
                        bucket)));
            }
            String text = response.body();
            int status = response.statusCode();
            if (status >= 200 && status < 300) {
                return text == null || text.isBlank() ? null : Json.parse(text);
            }
            NockiException error = NockiException.from(status, text);
            if (status == 429 && attempt < maxRetries) {
                double wait = error.retryAfterSeconds() > 0 ? error.retryAfterSeconds() : 1.0;
                try {
                    Thread.sleep((long) Math.ceil(wait * 1000));
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                    throw error;
                }
                continue;
            }
            throw error;
        }
    }

    private static int intHeader(HttpResponse<?> response, String name) {
        try {
            return Integer.parseInt(response.headers().firstValue(name).orElse("0"));
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    private static String path(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8).replace("+", "%20");
    }

    // --- servers and messages ---

    /** A server the bot is installed in. */
    public Map<String, Object> server(String serverId) {
        return Interaction.map(request("GET", "/api/public/v1/servers/" + path(serverId), null, true));
    }

    public List<Map<String, Object>> channels(String serverId) {
        return list(request("GET", "/api/public/v1/servers/" + path(serverId) + "/channels", null, true), "channels");
    }

    /** Posts in the channel as the bot. */
    public Map<String, Object> sendMessage(String channelId, Message message) {
        return Interaction.map(request("POST", "/api/public/v1/channels/" + path(channelId) + "/messages", message, true));
    }

    /** Replaces the text and/or components of one of the bot's messages. */
    public void editMessage(String channelId, String messageId, Message message) {
        request("PATCH", "/api/public/v1/channels/" + path(channelId) + "/messages/" + path(messageId), message, true);
    }

    // --- commands ---

    public List<Map<String, Object>> globalCommands(String appId) {
        return list(request("GET", "/api/public/v1/applications/" + path(appId) + "/commands", null, true), "commands");
    }

    /** Replaces the global commands with the full list. Idempotent: call it on startup. */
    public List<Map<String, Object>> setGlobalCommands(String appId, List<Command> commands) {
        return list(request("PUT", "/api/public/v1/applications/" + path(appId) + "/commands", commands, true), "commands");
    }

    /** Commands for one server only (handy for testing before going global). */
    public List<Map<String, Object>> setServerCommands(String appId, String serverId, List<Command> commands) {
        return list(request("PUT", "/api/public/v1/applications/" + path(appId) + "/servers/" + path(serverId) + "/commands",
                commands, true), "commands");
    }

    // --- interaction follow-ups (authenticated by the interaction token) ---

    /** Continues an interaction (up to 15 minutes). After {@link Response#defer()}, this is the answer. */
    public void followUp(String interactionToken, Message message) {
        request("POST", "/api/public/v1/interactions/" + path(interactionToken) + "/messages", message, false);
    }

    /** Edits the interaction's public response (on a click, the button's message). */
    public void editOriginal(String interactionToken, Message message) {
        request("PATCH", "/api/public/v1/interactions/" + path(interactionToken) + "/messages/original", message, false);
    }

    /** Where to connect the gateway and how many shards to use. */
    public Map<String, Object> gatewayBot() {
        return Interaction.map(request("GET", "/api/public/v1/gateway/bot", null, true));
    }

    private static List<Map<String, Object>> list(Object body, String key) {
        List<Map<String, Object>> out = new ArrayList<>();
        if (Interaction.map(body).get(key) instanceof List<?> items) {
            for (Object item : items) out.add(Interaction.map(item));
        }
        return out;
    }
}
