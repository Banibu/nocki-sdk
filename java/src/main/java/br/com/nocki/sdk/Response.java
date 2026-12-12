package br.com.nocki.sdk;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** What a handler returns for a delivery. Build it with the static factories. */
public final class Response implements Json.JsonWritable {
    public static final int PONG = 1;
    public static final int MESSAGE = 4;
    public static final int DEFERRED = 5;
    public static final int DEFERRED_UPDATE = 6;
    public static final int UPDATE_MESSAGE = 7;
    public static final int AUTOCOMPLETE = 8;
    public static final int MODAL = 9;

    private final int type;
    private final Object data;

    private Response(int type, Object data) {
        this.type = type;
        this.data = data;
    }

    public int type() {
        return type;
    }

    public Object data() {
        return data;
    }

    public static Response pong() {
        return new Response(PONG, null);
    }

    /** A message in the channel, sent as the bot. */
    public static Response reply(Message message) {
        return new Response(MESSAGE, message);
    }

    /** A text message in the channel. */
    public static Response text(String content) {
        return reply(Message.of(content));
    }

    /** Only the caller sees it (gone after a reload). */
    public static Response ephemeral(String content) {
        return reply(Message.of(content).ephemeral());
    }

    /** The answer comes later: the bot has 15 minutes to {@link NockiClient#followUp}. */
    public static Response defer() {
        return new Response(DEFERRED, null);
    }

    /** Acknowledges a click without sending or changing anything now. */
    public static Response deferUpdate() {
        return new Response(DEFERRED_UPDATE, null);
    }

    /** Edits the message whose button was clicked. */
    public static Response update(Message message) {
        return new Response(UPDATE_MESSAGE, message);
    }

    /** Opens a form. Each row holds one {@link Components#textInput}. */
    @SafeVarargs
    public static Response modal(String customId, String title, Map<String, Object>... rows) {
        Map<String, Object> data = new LinkedHashMap<>();
        data.put("custom_id", customId);
        data.put("title", title);
        data.put("components", new ArrayList<>(List.of(rows)));
        return new Response(MODAL, data);
    }

    /** Autocomplete: up to 25 suggestions. */
    public static Response suggest(List<Map.Entry<String, ?>> choices) {
        List<Object> list = new ArrayList<>();
        for (Map.Entry<String, ?> choice : choices) {
            if (list.size() == 25) break;
            Map<String, Object> item = new LinkedHashMap<>();
            item.put("name", choice.getKey());
            item.put("value", choice.getValue());
            list.add(item);
        }
        return new Response(AUTOCOMPLETE, Map.of("choices", list));
    }

    @Override
    public Object toJson() {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("type", type);
        if (data != null) out.put("data", data);
        return out;
    }
}
