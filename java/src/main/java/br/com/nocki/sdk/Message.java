package br.com.nocki.sdk;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Content of a message to send or update.
 *
 * <p>Components: leave them unset to keep the current ones; set an empty list
 * ({@link #clearComponents()}) to remove them all (closing a poll, say).
 */
public final class Message implements Json.JsonWritable {
    private String content;
    private boolean ephemeral;
    private List<Map<String, Object>> components;

    public static Message of(String content) {
        return new Message().content(content);
    }

    public Message content(String content) {
        this.content = content;
        return this;
    }

    /** Only the caller sees it. Valid only in interaction responses, not on REST posts. */
    public Message ephemeral() {
        this.ephemeral = true;
        return this;
    }

    @SafeVarargs
    public final Message components(Map<String, Object>... rows) {
        this.components = new ArrayList<>(List.of(rows));
        return this;
    }

    /** Removes every component from the message. */
    public Message clearComponents() {
        this.components = new ArrayList<>();
        return this;
    }

    @Override
    public Object toJson() {
        Map<String, Object> out = new LinkedHashMap<>();
        if (content != null && !content.isEmpty()) out.put("content", content);
        if (ephemeral) out.put("ephemeral", true);
        if (components != null) out.put("components", components);
        return out;
    }
}
