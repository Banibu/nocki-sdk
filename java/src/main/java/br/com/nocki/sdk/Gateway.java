package br.com.nocki.sdk;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.WebSocket;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionStage;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import java.util.logging.Logger;

/**
 * Keeps the event connections up, one per shard, with heartbeat, RESUME and
 * reconnect with growing backoff.
 *
 * <pre>{@code
 * new Gateway("https://nocki.example", token)
 *     .intents(Gateway.SERVER_MESSAGES)
 *     .onEvent(event -> System.out.println(event.shard() + " " + event.name()))
 *     .run(); // blocks; only returns by throwing FatalCloseException or on stop()
 * }</pre>
 */
public final class Gateway {
    public static final long SERVERS = 1L;
    /** Privileged: enable it in the portal. */
    public static final long SERVER_MEMBERS = 1L << 1;
    public static final long SERVER_MESSAGES = 1L << 9;
    public static final long SERVER_REACTIONS = 1L << 10;
    /** Privileged: enable it in the portal. */
    public static final long MESSAGE_CONTENT = 1L << 15;

    /** Closes that retrying cannot fix: invalid token, shard or intents. */
    static final Set<Integer> FATAL_CODES = Set.of(4004, 4010, 4011, 4013, 4014);

    private static final Logger LOG = Logger.getLogger("br.com.nocki.sdk");

    /** A received event. {@code seq} is the stream position RESUME uses. */
    public record Event(int shard, String name, String seq, Object data) {}

    /** The gateway closed in a way that retrying cannot fix. */
    public static final class FatalCloseException extends RuntimeException {
        private static final long serialVersionUID = 1L;
        private final int code;

        public FatalCloseException(int code, String reason) {
            super("nocki: gateway closed with " + code + ": " + reason);
            this.code = code;
        }

        public int code() {
            return code;
        }
    }

    private final String baseUrl;
    private final String token;
    private long intents = SERVERS;
    private int shards;
    private List<Integer> onlyShards = List.of();
    private Consumer<Event> handler = event -> {};
    private HttpClient http = HttpClient.newHttpClient();
    private volatile boolean stopped;
    private volatile ExecutorService pool;

    /** Connects to the official Nocki API (or {@code NOCKI_API} if set). */
    public Gateway(String token) {
        this(null, token);
    }

    public Gateway(String baseUrl, String token) {
        this.baseUrl = NockiClient.resolveBaseUrl(baseUrl);
        this.token = token;
    }

    public Gateway intents(long intents) {
        this.intents = intents;
        return this;
    }

    /** How many shards in total. 0 (default) asks {@code GET /gateway/bot}. */
    public Gateway shards(int shards) {
        this.shards = shards;
        return this;
    }

    /** Only these shards (to split a bot across processes). Empty: all. */
    public Gateway onlyShards(List<Integer> shards) {
        this.onlyShards = List.copyOf(shards);
        return this;
    }

    /** Receives every event, from every shard (on different threads: guard your state). */
    public Gateway onEvent(Consumer<Event> handler) {
        this.handler = handler;
        return this;
    }

    public Gateway httpClient(HttpClient http) {
        this.http = http;
        return this;
    }

    /** A server's shard: 32-bit FNV-1a of the id modulo the shard count (same as Nocki). */
    public static int shardFor(String serverId, int shards) {
        if (shards <= 1) return 0;
        int hash = 0x811C9DC5;
        for (byte b : serverId.getBytes(StandardCharsets.UTF_8)) {
            hash ^= (b & 0xFF);
            hash *= 0x01000193;
        }
        return (int) (Integer.toUnsignedLong(hash) % shards);
    }

    String url() {
        String base = baseUrl.replaceFirst("^https://", "wss://").replaceFirst("^http://", "ws://");
        return base + "/api/public/v1/gateway";
    }

    /** Opens the shards and keeps them up. Blocks until {@link #stop()} or a fatal close. */
    public void run() throws InterruptedException {
        int total = shards;
        if (total <= 0) {
            Object count = new NockiClient(baseUrl, token, http).gatewayBot().get("shards");
            total = count instanceof Number number ? Math.max(1, number.intValue()) : 1;
        }
        List<Integer> targets = new ArrayList<>(onlyShards);
        if (targets.isEmpty()) {
            for (int i = 0; i < total; i++) targets.add(i);
        }
        int count = total;
        ExecutorService executor = Executors.newFixedThreadPool(targets.size());
        pool = executor;
        try {
            List<Future<?>> futures = new ArrayList<>();
            for (int shard : targets) {
                futures.add(executor.submit(() -> {
                    runShard(shard, count);
                    return null;
                }));
            }
            for (Future<?> future : futures) {
                try {
                    future.get();
                } catch (java.util.concurrent.ExecutionException e) {
                    if (e.getCause() instanceof FatalCloseException fatal) throw fatal;
                    if (e.getCause() instanceof RuntimeException runtime) throw runtime;
                    throw new RuntimeException(e.getCause());
                }
            }
        } finally {
            stopped = true;
            executor.shutdownNow();
        }
    }

    /** Closes every shard; {@link #run()} returns. */
    public void stop() {
        stopped = true;
        ExecutorService executor = pool;
        if (executor != null) executor.shutdownNow();
    }

    private void runShard(int shard, int total) throws InterruptedException {
        String[] sessionId = {""};
        String[] seq = {""};
        long backoffMillis = 1000;
        while (!stopped) {
            boolean ready;
            try {
                ready = session(shard, total, sessionId, seq);
            } catch (FatalCloseException fatal) {
                throw fatal;
            } catch (ReconnectException e) {
                ready = e.ready;
                LOG.warning("nocki: shard " + shard + " dropped (" + e.getMessage() + "); reconnecting in " + backoffMillis / 1000 + "s");
            } catch (InterruptedException e) {
                return;
            }
            if (stopped) return;
            if (ready) backoffMillis = 1000;
            Thread.sleep(backoffMillis);
            backoffMillis = Math.min(backoffMillis * 2, 30_000);
        }
    }

    private static final class ReconnectException extends Exception {
        private static final long serialVersionUID = 1L;
        final boolean ready;

        ReconnectException(String message, boolean ready) {
            super(message);
            this.ready = ready;
        }
    }

    private record Incoming(String text, Integer closeCode, String closeReason, Throwable error) {}

    private boolean session(int shard, int total, String[] sessionId, String[] seq) throws InterruptedException, ReconnectException {
        BlockingQueue<Incoming> inbox = new LinkedBlockingQueue<>();
        WebSocket socket;
        try {
            socket = http.newWebSocketBuilder()
                    .connectTimeout(Duration.ofSeconds(15))
                    .buildAsync(URI.create(url()), new Listener(inbox))
                    .get(20, TimeUnit.SECONDS);
        } catch (java.util.concurrent.ExecutionException | java.util.concurrent.TimeoutException e) {
            throw new ReconnectException("could not connect: " + e.getMessage(), false);
        }
        ScheduledExecutorService beats = Executors.newSingleThreadScheduledExecutor();
        boolean ready = false;
        try {
            Incoming hello = inbox.poll(30, TimeUnit.SECONDS);
            if (hello == null || hello.text() == null) throw new ReconnectException("no hello", false);
            Object interval = Interaction.map(Interaction.map(Json.parse(hello.text())).get("d")).get("heartbeat_interval");
            long intervalMillis = interval instanceof Number number && number.longValue() > 0 ? number.longValue() : 41_250;

            Map<String, Object> first = new LinkedHashMap<>();
            Map<String, Object> d = new LinkedHashMap<>();
            d.put("token", token);
            if (!sessionId[0].isEmpty() && !seq[0].isEmpty()) {
                first.put("op", 6);
                d.put("session_id", sessionId[0]);
                d.put("seq", seq[0]);
            } else {
                first.put("op", 2);
                d.put("intents", intents);
                d.put("shard", List.of(shard, total));
            }
            first.put("d", d);
            send(socket, first);

            beats.scheduleAtFixedRate(() -> {
                Map<String, Object> beat = new LinkedHashMap<>();
                beat.put("op", 1);
                synchronized (seq) {
                    beat.put("d", seq[0]);
                }
                send(socket, beat);
            }, intervalMillis, intervalMillis, TimeUnit.MILLISECONDS);

            while (!stopped) {
                Incoming incoming = inbox.take();
                if (incoming.error() != null) throw new ReconnectException(String.valueOf(incoming.error().getMessage()), ready);
                if (incoming.closeCode() != null) {
                    if (FATAL_CODES.contains(incoming.closeCode())) {
                        throw new FatalCloseException(incoming.closeCode(), incoming.closeReason());
                    }
                    throw new ReconnectException("connection closed (" + incoming.closeCode() + ")", ready);
                }
                Map<String, Object> frame = Interaction.map(Json.parse(incoming.text()));
                Object op = frame.get("op");
                int code = op instanceof Number number ? number.intValue() : -1;
                if (code == 0) {
                    if (frame.get("s") != null) {
                        synchronized (seq) {
                            seq[0] = frame.get("s").toString();
                        }
                    }
                    String name = Interaction.text(frame.get("t"));
                    if (name.equals("READY")) {
                        sessionId[0] = Interaction.text(Interaction.map(frame.get("d")).get("session_id"));
                        ready = true;
                    } else if (name.equals("RESUMED")) {
                        ready = true;
                    }
                    handler.accept(new Event(shard, name, seq[0], frame.get("d")));
                } else if (code == 7) {
                    throw new ReconnectException("Nocki asked to reconnect", ready);
                } else if (code == 9) {
                    sessionId[0] = "";
                    seq[0] = "";
                    throw new ReconnectException("invalid session: identifying again", ready);
                }
            }
            return ready;
        } finally {
            beats.shutdownNow();
            socket.abort();
        }
    }

    private static void send(WebSocket socket, Map<String, Object> payload) {
        socket.sendText(Json.write(payload), true);
    }

    private static final class Listener implements WebSocket.Listener {
        private final BlockingQueue<Incoming> inbox;
        private final StringBuilder partial = new StringBuilder();

        Listener(BlockingQueue<Incoming> inbox) {
            this.inbox = inbox;
        }

        @Override
        public CompletionStage<?> onText(WebSocket socket, CharSequence data, boolean last) {
            partial.append(data);
            if (last) {
                inbox.add(new Incoming(partial.toString(), null, null, null));
                partial.setLength(0);
            }
            socket.request(1);
            return null;
        }

        @Override
        public CompletionStage<?> onClose(WebSocket socket, int statusCode, String reason) {
            inbox.add(new Incoming(null, statusCode, reason, null));
            return CompletableFuture.completedFuture(null);
        }

        @Override
        public void onError(WebSocket socket, Throwable error) {
            inbox.add(new Incoming(null, null, null, error));
        }
    }
}
