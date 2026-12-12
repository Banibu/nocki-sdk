package br.com.nocki.sdk;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.PrivateKey;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class SdkTest {
    private PrivateKey privateKey;
    private String publicHex;

    @BeforeEach
    void keys() throws Exception {
        KeyPair pair = KeyPairGenerator.getInstance("Ed25519").generateKeyPair();
        privateKey = pair.getPrivate();
        byte[] encoded = pair.getPublic().getEncoded();
        publicHex = HexFormat.of().formatHex(Arrays.copyOfRange(encoded, encoded.length - 32, encoded.length));
    }

    private Map<String, String> sign(byte[] body, long timestamp) throws Exception {
        java.security.Signature signer = java.security.Signature.getInstance("Ed25519");
        signer.initSign(privateKey);
        signer.update(Long.toString(timestamp).getBytes(StandardCharsets.UTF_8));
        signer.update(body);
        Map<String, String> headers = new HashMap<>();
        headers.put("X-Signature-Ed25519", HexFormat.of().formatHex(signer.sign()));
        headers.put("X-Signature-Timestamp", Long.toString(timestamp));
        return headers;
    }

    private InteractionServer.Result call(InteractionServer server, String json) throws Exception {
        byte[] body = json.getBytes(StandardCharsets.UTF_8);
        return server.handle(body, sign(body, System.currentTimeMillis() / 1000));
    }

    @Test
    void signatureAcceptsFreshAndRefusesTamperedOrOld() throws Exception {
        byte[] body = "{\"type\":1}".getBytes(StandardCharsets.UTF_8);
        long now = System.currentTimeMillis() / 1000;
        Map<String, String> headers = sign(body, now);
        var key = Signature.parsePublicKey(publicHex);
        assertTrue(Signature.verify(key, headers.get("X-Signature-Timestamp"), body, headers.get("X-Signature-Ed25519")));
        byte[] tampered = "{\"type\":2}".getBytes(StandardCharsets.UTF_8);
        assertFalse(Signature.verify(key, headers.get("X-Signature-Timestamp"), tampered, headers.get("X-Signature-Ed25519")));
        Map<String, String> old = sign(body, now - 6 * 60);
        assertFalse(Signature.verify(key, old.get("X-Signature-Timestamp"), body, old.get("X-Signature-Ed25519")), "older than 5 minutes");
        assertThrows(IllegalArgumentException.class, () -> Signature.parsePublicKey("zz"));
    }

    @Test
    void serverRoutesEveryKindOfDelivery() throws Exception {
        InteractionServer server = new InteractionServer(publicHex)
                .command("weather", in -> Response.text("Weather in " + in.string("city") + ": " + in.integer("degrees").getAsLong() + " °C"))
                .component("vote:", in -> Response.update(Message.of("voted " + in.customId()).clearComponents()))
                .modal("form:", in -> Response.ephemeral(in.modalValue("name")));

        assertEquals("{\"type\":1}", call(server, "{\"type\":1}").body());
        assertEquals("{\"type\":4,\"data\":{\"content\":\"Weather in Recife: 31 °C\"}}", call(server,
                "{\"type\":2,\"data\":{\"name\":\"weather\",\"options\":[{\"name\":\"city\",\"value\":\"Recife\"},{\"name\":\"degrees\",\"value\":31}]}}").body());
        assertEquals("{\"type\":7,\"data\":{\"content\":\"voted vote:abc:1\",\"components\":[]}}",
                call(server, "{\"type\":3,\"data\":{\"custom_id\":\"vote:abc:1\"}}").body(), "an empty list removes the buttons");
        assertEquals("{\"type\":4,\"data\":{\"content\":\"Ana\",\"ephemeral\":true}}", call(server,
                "{\"type\":5,\"data\":{\"custom_id\":\"form:1\",\"components\":[{\"custom_id\":\"name\",\"value\":\"Ana\"}]}}").body());
        assertTrue(call(server, "{\"type\":2,\"data\":{\"name\":\"nothing\"}}").body().contains("\"ephemeral\":true"));
        assertEquals("{\"type\":8,\"data\":{\"choices\":[]}}", call(server, "{\"type\":4,\"data\":{\"name\":\"nothing\"}}").body());

        byte[] body = "{\"type\":1}".getBytes(StandardCharsets.UTF_8);
        Map<String, String> wrong = sign(body, System.currentTimeMillis() / 1000);
        wrong.put("X-Signature-Ed25519", "00".repeat(64));
        assertEquals(401, server.handle(body, wrong).status());
    }

    @Test
    void interactionReaders() {
        Interaction in = new Interaction(Json.parseObject("{\"type\":4,\"user\":{\"username\":\"ana\",\"nickname\":\"Annie\"},"
                + "\"data\":{\"name\":\"weather\",\"options\":[{\"name\":\"city\",\"value\":\"Rec\",\"focused\":true},"
                + "{\"name\":\"n\",\"value\":\"12\"},{\"name\":\"ok\",\"value\":true}]}}"));
        assertEquals(Map.entry("city", "Rec"), in.focused());
        assertEquals(12, in.integer("n").getAsLong());
        assertTrue(in.bool("ok"));
        assertTrue(in.integer("missing").isEmpty());
        assertEquals("Annie", in.userName());
    }

    @Test
    void jsonRoundTrip() {
        Object parsed = Json.parse("{\"a\":[1,2.5,\"x\\n\\u00e9\",true,null],\"b\":{}}");
        assertEquals("{\"a\":[1,2.5,\"x\\né\",true,null],\"b\":{}}", Json.write(parsed));
        assertThrows(IllegalArgumentException.class, () -> Json.parse("{\"a\":}"));
        String command = Json.write(Command.of("weather", "Weather")
                .option(Command.Option.string("city", "Which city").required().autocomplete()));
        assertEquals("{\"name\":\"weather\",\"description\":\"Weather\",\"options\":[{\"name\":\"city\","
                + "\"description\":\"Which city\",\"type\":\"string\",\"required\":true,\"autocomplete\":true}]}", command);
    }

    @Test
    void clientRetries429AndRaisesErrors() throws Exception {
        HttpServer http = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        AtomicInteger calls = new AtomicInteger();
        List<String> auth = new ArrayList<>();
        http.createContext("/api/public/v1/channels/c1/messages", exchange -> {
            auth.add(exchange.getRequestHeaders().getFirst("Authorization"));
            if (calls.incrementAndGet() == 1) {
                reply(exchange, 429, "{\"error\":{\"code\":\"rate_limited\",\"message\":\"slow down\"},\"retry_after\":0.05}");
            } else {
                String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
                reply(exchange, 200, "{\"id\":\"1\",\"content\":" + Json.write(Json.parseObject(body).get("content")) + "}");
            }
        });
        http.createContext("/api/public/v1/servers/s1", exchange ->
                reply(exchange, 403, "{\"error\":{\"code\":\"missing_access\",\"message\":\"missing access\"}}"));
        http.createContext("/api/public/v1/interactions/tok/messages", exchange -> {
            auth.add(exchange.getRequestHeaders().getFirst("Authorization"));
            exchange.sendResponseHeaders(204, -1);
            exchange.close();
        });
        http.start();
        try {
            NockiClient client = new NockiClient("http://127.0.0.1:" + http.getAddress().getPort(), "nocki_bot_x");
            assertEquals("hi", client.sendMessage("c1", Message.of("hi")).get("content"));
            assertEquals(2, calls.get(), "retried after the 429");
            assertEquals("Bot nocki_bot_x", auth.get(0));
            NockiException error = assertThrows(NockiException.class, () -> client.server("s1"));
            assertEquals(403, error.status());
            assertEquals("missing_access", error.code());
            client.followUp("tok", Message.of("later"));
            assertNull(auth.get(auth.size() - 1), "follow-ups are sent without the bot token");
        } finally {
            http.stop(0);
        }
    }

    @Test
    void gatewayIdentifiesResumesAndStopsOnFatalClose() throws Exception {
        try (TestWebSocketServer server = new TestWebSocketServer()) {
            List<Gateway.Event> events = new ArrayList<>();
            Gateway gateway = new Gateway("http://127.0.0.1:" + server.port(), "tok")
                    .intents(Gateway.SERVER_MESSAGES)
                    .shards(2)
                    .onlyShards(List.of(1))
                    .onEvent(events::add);
            Gateway.FatalCloseException fatal = assertThrows(Gateway.FatalCloseException.class, gateway::run);
            assertEquals(4004, fatal.code());
            assertEquals("{\"op\":2,\"d\":{\"token\":\"tok\",\"intents\":512,\"shard\":[1,2]}}", server.firsts.get(0));
            assertEquals("{\"op\":6,\"d\":{\"token\":\"tok\",\"session_id\":\"sess\",\"seq\":\"2-0\"}}", server.firsts.get(1), "resumed the session");
            assertEquals(List.of("READY", "MESSAGE_CREATE"), events.stream().map(Gateway.Event::name).toList());
        }
    }

    @Test
    void shardForMatchesServer() {
        // Same numbers as Nocki and the Go, TypeScript and Python SDKs.
        assertEquals(1, Gateway.shardFor("2593601e-14fe-4c73-823d-ed0be8321641", 2));
        assertEquals(0, Gateway.shardFor("c95f957c-943c-466c-acb4-810fe8270bd7", 2));
    }

    private static void reply(com.sun.net.httpserver.HttpExchange exchange, int status, String body) throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        exchange.getResponseHeaders().set("Content-Type", "application/json");
        exchange.sendResponseHeaders(status, bytes.length);
        try (OutputStream out = exchange.getResponseBody()) {
            out.write(bytes);
        }
    }
}
