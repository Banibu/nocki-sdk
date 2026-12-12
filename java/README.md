# Nocki SDK for Java

Official client for the Nocki bot API: typed REST, Ed25519 signature checks,
an interactions server and a sharded gateway with RESUME. Java 17+, **no
dependencies** (it uses the JDK's HTTP client, WebSocket and Ed25519).

Maven:

```xml
<dependency>
  <groupId>br.com.nocki</groupId>
  <artifactId>nocki-sdk</artifactId>
  <version>0.1.1</version>
</dependency>
```

Gradle (Kotlin DSL, `build.gradle.kts`):

```kotlin
repositories { mavenCentral() }
dependencies { implementation("br.com.nocki:nocki-sdk:0.1.1") }
```

Gradle (Groovy, `build.gradle`):

```groovy
repositories { mavenCentral() }
dependencies { implementation 'br.com.nocki:nocki-sdk:0.1.1' }
```

## Quick start

```java
import br.com.nocki.sdk.*;
import com.sun.net.httpserver.HttpServer;
import java.net.InetSocketAddress;
import java.util.List;

NockiClient client = new NockiClient(System.getenv("NOCKI_URL"), System.getenv("NOCKI_BOT_TOKEN"));
// The full list, every time the bot starts (idempotent).
client.setGlobalCommands(System.getenv("NOCKI_APP_ID"), List.of(Command.of("ping", "Replies with pong")));

InteractionServer server = new InteractionServer(System.getenv("NOCKI_PUBLIC_KEY"))
    .command("ping", in -> Response.text("pong"));

HttpServer http = HttpServer.create(new InetSocketAddress(8787), 0);
http.createContext("/interactions", server.httpHandler());
http.start();
```

Using Spring, Javalin or another framework? Call
`server.handle(bodyBytes, headers)` from your route and send back the
`Result` (status, body).

## What's inside

- `NockiClient`: servers, channels, messages (with components), global and
  per-server commands, interaction follow-ups and `gatewayBot()`. Retries a 429
  after `retry_after`; errors are thrown as `NockiException`.
- `InteractionServer`: checks the signature (401 when wrong), answers PING and
  routes to `command`, `autocomplete`, `component(prefix)` and `modal(prefix)`
  handlers. Responses: `Response.text`, `ephemeral`, `reply`, `defer`,
  `deferUpdate`, `update`, `modal`, `suggest`.
- `Gateway`: one connection per shard (`shards(0)` asks the server;
  `onlyShards` splits a bot across processes), heartbeat, RESUME and
  reconnect with growing backoff. Fatal closes (token, shard, intents) throw
  `Gateway.FatalCloseException`.
- `Components`, `Command`, `Message`: builders for the API's JSON.

A complete example is in
[`src/test/java/br/com/nocki/sdk/examples/WeatherBot.java`](src/test/java/br/com/nocki/sdk/examples/WeatherBot.java).
Documentation: `/applications/docs` on your Nocki.

Tests: `mvn test`. License: MIT.
