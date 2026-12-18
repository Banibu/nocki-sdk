package br.com.nocki.sdk.examples;

import br.com.nocki.sdk.Command;
import br.com.nocki.sdk.Components;
import br.com.nocki.sdk.Gateway;
import br.com.nocki.sdk.Interaction;
import br.com.nocki.sdk.InteractionServer;
import br.com.nocki.sdk.Message;
import br.com.nocki.sdk.NockiClient;
import br.com.nocki.sdk.Response;
import com.sun.net.httpserver.HttpServer;
import java.net.InetSocketAddress;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ThreadLocalRandom;

/**
 * Example bot: /weather with autocomplete and deferral, /poll with buttons and a modal.
 *
 * <p>Environment: NOCKI_URL, NOCKI_BOT_TOKEN, NOCKI_APP_ID, NOCKI_PUBLIC_KEY;
 * NOCKI_GATEWAY=1 also prints gateway events. Set
 * {@code http://<this machine>:8787/interactions} as the interactions URL in the portal.
 */
public final class WeatherBot {
    private static final List<String> CITIES = List.of(
            "Amsterdam", "Berlin", "Lisbon", "London", "Madrid", "New York", "Paris", "Recife", "São Paulo", "Tokyo");

    public static void main(String[] args) throws Exception {
        String url = System.getenv("NOCKI_API");
        if (url == null || url.isBlank()) url = System.getenv("NOCKI_URL");
        if (url == null || url.isBlank()) url = "https://api.nocki.com.br";
        String token = System.getenv("NOCKI_BOT_TOKEN");
        String appId = System.getenv("NOCKI_APP_ID");
        String publicKey = System.getenv("NOCKI_PUBLIC_KEY");
        if (token == null || token.isBlank() || appId == null || appId.isBlank() || publicKey == null || publicKey.isBlank()) {
            throw new IllegalStateException("Set NOCKI_APP_ID, NOCKI_BOT_TOKEN, and NOCKI_PUBLIC_KEY (shown in the Developer Portal)");
        }
        NockiClient client = new NockiClient(url, token);

        client.setGlobalCommands(appId, List.of(
                Command.of("weather", "Weather in a city")
                        .option(Command.Option.string("city", "Which city").required().autocomplete()),
                Command.of("poll", "Start a yes/no poll")
                        .option(Command.Option.string("question", "What to ask").required())));

        InteractionServer server = new InteractionServer(publicKey)
                .autocomplete("weather", in -> {
                    String typed = in.focused().getValue().toLowerCase(Locale.ROOT);
                    List<Map.Entry<String, ?>> choices = CITIES.stream()
                            .filter(city -> city.toLowerCase(Locale.ROOT).startsWith(typed))
                            .<Map.Entry<String, ?>>map(city -> Map.entry(city, city))
                            .toList();
                    return Response.suggest(choices);
                })
                .command("weather", in -> {
                    String city = in.string("city");
                    // Answer within 3 seconds; the real reply follows within 15 minutes.
                    CompletableFuture.runAsync(() -> client.followUp(in.token(),
                            Message.of("Weather in " + city + ": " + ThreadLocalRandom.current().nextInt(12, 35) + " °C")));
                    return Response.defer();
                })
                .command("poll", in -> Response.reply(Message.of("**" + in.string("question") + "**\nYes: 0 · No: 0")
                        .components(Components.row(
                                Components.button(Components.SUCCESS, "Yes", "poll:yes"),
                                Components.button(Components.DANGER, "No", "poll:no"),
                                Components.button(Components.SECONDARY, "Comment", "poll:comment")))))
                .component("poll:comment", in -> Response.modal("comment:poll", "Leave a comment",
                        Components.row(Components.textInput("text", "Your comment", Components.PARAGRAPH))))
                .component("poll:", WeatherBot::vote)
                .modal("comment:", in -> Response.ephemeral("Thanks! You wrote: " + in.modalValue("text")));

        HttpServer http = HttpServer.create(new InetSocketAddress(8787), 0);
        http.createContext("/interactions", server.httpHandler());
        http.start();
        System.out.println("Listening on :8787/interactions");

        if ("1".equals(System.getenv("NOCKI_GATEWAY"))) {
            new Gateway(url, token)
                    .intents(Gateway.SERVER_MESSAGES)
                    .onEvent(event -> System.out.println("[shard " + event.shard() + "] " + event.name()))
                    .run();
        }
    }

    private static Response vote(Interaction in) {
        String content = in.message().map(m -> String.valueOf(m.get("content"))).orElse("");
        int split = content.lastIndexOf('\n');
        String head = content.substring(0, Math.max(split, 0));
        String[] counts = content.substring(split + 1).split(" · ");
        int yes = Integer.parseInt(counts[0].split(": ")[1]);
        int no = Integer.parseInt(counts[1].split(": ")[1]);
        if (in.customId().equals("poll:yes")) yes++;
        else no++;
        return Response.update(Message.of(head + "\nYes: " + yes + " · No: " + no));
    }
}
