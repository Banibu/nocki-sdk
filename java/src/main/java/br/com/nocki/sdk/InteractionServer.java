package br.com.nocki.sdk;

import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpHandler;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.security.PublicKey;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.logging.Logger;

/**
 * Your bot's interactions URL: checks the signature, answers PING and routes
 * each command, click, modal or autocomplete to the right handler.
 *
 * <pre>{@code
 * InteractionServer server = new InteractionServer(System.getenv("NOCKI_PUBLIC_KEY"))
 *     .command("weather", in -> Response.text("Weather in " + in.string("city") + ": 24 °C"));
 *
 * HttpServer http = HttpServer.create(new InetSocketAddress(8787), 0);
 * http.createContext("/interactions", server.httpHandler());
 * http.start();
 * }</pre>
 *
 * <p>With another web framework, call {@link #handle(byte[], Map)} from your route.
 */
public final class InteractionServer {
    private static final Logger LOG = Logger.getLogger("br.com.nocki.sdk");

    /** Answers a delivery. You have 3 seconds: slow work answers {@link Response#defer()} and follows up. */
    @FunctionalInterface
    public interface Handler {
        Response handle(Interaction interaction) throws Exception;
    }

    /** What to send back: HTTP status and body. */
    public record Result(int status, String body, boolean json) {}

    private record Prefixed(String prefix, Handler handler) {}

    private final PublicKey publicKey;
    private final Map<String, Handler> commands = new HashMap<>();
    private final Map<String, Handler> autocomplete = new HashMap<>();
    private final List<Prefixed> components = new ArrayList<>();
    private final List<Prefixed> modals = new ArrayList<>();
    private Handler fallback;

    public InteractionServer(String publicKeyHex) {
        this(Signature.parsePublicKey(publicKeyHex));
    }

    public InteractionServer(PublicKey publicKey) {
        this.publicKey = publicKey;
    }

    /** A slash command, by name. */
    public InteractionServer command(String name, Handler handler) {
        commands.put(name, handler);
        return this;
    }

    /** Suggestions for a command's options. Answer with {@link Response#suggest}. */
    public InteractionServer autocomplete(String command, Handler handler) {
        autocomplete.put(command, handler);
        return this;
    }

    /** Clicks and selections whose custom_id starts with the prefix. First match wins. */
    public InteractionServer component(String prefix, Handler handler) {
        components.add(new Prefixed(prefix, handler));
        return this;
    }

    /** Modal submissions whose custom_id starts with the prefix. */
    public InteractionServer modal(String prefix, Handler handler) {
        modals.add(new Prefixed(prefix, handler));
        return this;
    }

    /** Answers what no handler took. Default: an ephemeral notice to the caller. */
    public InteractionServer fallback(Handler handler) {
        this.fallback = handler;
        return this;
    }

    /** The framework-free core. Header names are matched case-insensitively. */
    public Result handle(byte[] body, Map<String, String> headers) {
        Map<String, String> lower = new HashMap<>();
        headers.forEach((key, value) -> lower.put(key.toLowerCase(Locale.ROOT), value));
        // The signature first, always: without it, anyone who finds the URL can
        // send commands on Nocki's behalf.
        if (!Signature.verify(publicKey, lower.get("x-signature-timestamp"), body, lower.get("x-signature-ed25519"))) {
            return new Result(401, "invalid signature", false);
        }
        Interaction interaction;
        try {
            interaction = new Interaction(Json.parseObject(new String(body, StandardCharsets.UTF_8)));
        } catch (IllegalArgumentException e) {
            LOG.warning("nocki: unreadable delivery: " + e.getMessage());
            return new Result(400, "invalid JSON", false);
        }
        try {
            return new Result(200, Json.write(dispatch(interaction)), true);
        } catch (Exception e) {
            LOG.warning("nocki: handler failed: " + e);
            return new Result(500, "handler failed", false);
        }
    }

    Response dispatch(Interaction interaction) throws Exception {
        Handler handler = null;
        switch (interaction.type()) {
            case Interaction.PING:
                return Response.pong();
            case Interaction.COMMAND:
                handler = commands.get(interaction.name());
                break;
            case Interaction.AUTOCOMPLETE:
                handler = autocomplete.get(interaction.name());
                if (handler == null) return Response.suggest(List.of());
                break;
            case Interaction.COMPONENT:
                handler = match(components, interaction.customId());
                break;
            case Interaction.MODAL_SUBMIT:
                handler = match(modals, interaction.customId());
                break;
            default:
                break;
        }
        if (handler == null) handler = fallback;
        if (handler == null) return Response.ephemeral("This bot can't handle that.");
        return handler.handle(interaction);
    }

    private static Handler match(List<Prefixed> list, String customId) {
        for (Prefixed item : list) {
            if (customId.startsWith(item.prefix())) return item.handler();
        }
        return null;
    }

    /** A handler for the JDK's built-in {@code com.sun.net.httpserver.HttpServer}. */
    public HttpHandler httpHandler() {
        return this::serve;
    }

    private void serve(HttpExchange exchange) throws IOException {
        try (exchange) {
            if (!"POST".equals(exchange.getRequestMethod())) {
                send(exchange, new Result(405, "use POST", false));
                return;
            }
            byte[] body;
            try (InputStream in = exchange.getRequestBody()) {
                body = in.readNBytes(1 << 20);
            }
            Map<String, String> headers = new HashMap<>();
            exchange.getRequestHeaders().forEach((key, values) -> {
                if (!values.isEmpty()) headers.put(key, values.get(0));
            });
            send(exchange, handle(body, headers));
        }
    }

    private static void send(HttpExchange exchange, Result result) throws IOException {
        byte[] bytes = result.body().getBytes(StandardCharsets.UTF_8);
        exchange.getResponseHeaders().set("Content-Type", result.json() ? "application/json" : "text/plain; charset=utf-8");
        exchange.sendResponseHeaders(result.status(), bytes.length);
        try (OutputStream out = exchange.getResponseBody()) {
            out.write(bytes);
        }
    }
}
