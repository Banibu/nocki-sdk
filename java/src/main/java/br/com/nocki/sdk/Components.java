package br.com.nocki.sdk;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Builders for message components. Each returns the API's JSON as a map, so
 * any field the builders do not cover can still be added with {@code put}.
 */
public final class Components {
    private Components() {}

    public static final int ROW = 1;
    public static final int BUTTON = 2;
    public static final int SELECT = 3;
    public static final int TEXT_INPUT = 4;

    public static final int PRIMARY = 1;
    public static final int SECONDARY = 2;
    public static final int SUCCESS = 3;
    public static final int DANGER = 4;
    /** Opens a URL and does not create an interaction. */
    public static final int LINK = 5;

    public static final int SHORT = 1;
    public static final int PARAGRAPH = 2;

    /** Action row: up to 5 buttons, or one select menu, or (in a modal) one text input. */
    @SafeVarargs
    public static Map<String, Object> row(Map<String, Object>... children) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("type", ROW);
        out.put("components", new ArrayList<>(List.of(children)));
        return out;
    }

    /** A button that creates an interaction with {@code customId}. */
    public static Map<String, Object> button(int style, String label, String customId) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("type", BUTTON);
        out.put("style", style);
        out.put("label", label);
        out.put("custom_id", customId);
        return out;
    }

    /** A button that opens a URL (http or https) without reaching the bot. */
    public static Map<String, Object> linkButton(String label, String url) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("type", BUTTON);
        out.put("style", LINK);
        out.put("label", label);
        out.put("url", url);
        return out;
    }

    /** One option of a select menu. */
    public static Map<String, Object> selectOption(String label, String value) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("label", label);
        out.put("value", value);
        return out;
    }

    /** A select menu. */
    @SafeVarargs
    public static Map<String, Object> select(String customId, String placeholder, Map<String, Object>... options) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("type", SELECT);
        out.put("custom_id", customId);
        out.put("placeholder", placeholder);
        out.put("options", new ArrayList<>(List.of(options)));
        return out;
    }

    /** A modal text input. */
    public static Map<String, Object> textInput(String customId, String label, int style) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("type", TEXT_INPUT);
        out.put("custom_id", customId);
        out.put("label", label);
        out.put("style", style);
        return out;
    }
}
