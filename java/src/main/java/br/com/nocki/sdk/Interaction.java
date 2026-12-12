package br.com.nocki.sdk;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalLong;

/**
 * A delivery from Nocki to your interactions URL. The full JSON is in {@link #raw()}.
 */
public final class Interaction {
    public static final int PING = 1;
    public static final int COMMAND = 2;
    public static final int COMPONENT = 3;
    public static final int AUTOCOMPLETE = 4;
    public static final int MODAL_SUBMIT = 5;

    private final Map<String, Object> raw;

    public Interaction(Map<String, Object> raw) {
        this.raw = raw;
    }

    public Map<String, Object> raw() {
        return raw;
    }

    public int type() {
        Object type = raw.get("type");
        return type instanceof Number number ? number.intValue() : 0;
    }

    public String id() {
        return text(raw.get("id"));
    }

    /** Interaction token: used to continue it ({@link NockiClient#followUp}). */
    public String token() {
        return text(raw.get("token"));
    }

    public String applicationId() {
        return text(raw.get("application_id"));
    }

    public String serverId() {
        return text(raw.get("server_id"));
    }

    public String channelId() {
        return text(raw.get("channel_id"));
    }

    public Map<String, Object> user() {
        return map(raw.get("user"));
    }

    /** Nickname, else display name, else username. */
    public String userName() {
        Map<String, Object> user = user();
        for (String key : List.of("nickname", "display_name", "username")) {
            String value = text(user.get(key));
            if (!value.isEmpty()) return value;
        }
        return "";
    }

    public Map<String, Object> data() {
        return map(raw.get("data"));
    }

    /** Command name (commands and autocomplete). */
    public String name() {
        return text(data().get("name"));
    }

    /** custom_id of the button, select menu or modal. */
    public String customId() {
        return text(data().get("custom_id"));
    }

    /** What was picked in a select menu. */
    public List<String> values() {
        List<String> out = new ArrayList<>();
        if (data().get("values") instanceof List<?> list) {
            for (Object item : list) out.add(text(item));
        }
        return out;
    }

    /** On a click: the message the button belongs to. */
    public Optional<Map<String, Object>> message() {
        Object message = raw.get("message");
        return message instanceof Map ? Optional.of(map(message)) : Optional.empty();
    }

    /** A text option (or the id of a user, channel or role). Empty when absent. */
    public String string(String name) {
        Map<String, Object> option = option(name);
        Object value = option.get("value");
        return value == null ? "" : value instanceof Double d && d == Math.rint(d) ? Long.toString(d.longValue()) : value.toString();
    }

    /** A number option; empty when absent. */
    public OptionalLong integer(String name) {
        Object value = option(name).get("value");
        if (value instanceof Number number) return OptionalLong.of(number.longValue());
        if (value instanceof String text) {
            try {
                return OptionalLong.of(Long.parseLong(text));
            } catch (NumberFormatException e) {
                return OptionalLong.empty();
            }
        }
        return OptionalLong.empty();
    }

    /** A yes/no option (false when absent). */
    public boolean bool(String name) {
        return Boolean.TRUE.equals(option(name).get("value"));
    }

    /** In autocomplete: the name of the option being typed and what it holds so far. */
    public Map.Entry<String, String> focused() {
        for (Map<String, Object> option : options()) {
            if (Boolean.TRUE.equals(option.get("focused"))) {
                String name = text(option.get("name"));
                return Map.entry(name, string(name));
            }
        }
        return Map.entry("", "");
    }

    /** What was filled in a modal field. */
    public String modalValue(String customId) {
        if (data().get("components") instanceof List<?> list) {
            for (Object item : list) {
                Map<String, Object> field = map(item);
                if (customId.equals(field.get("custom_id"))) return text(field.get("value"));
            }
        }
        return "";
    }

    private List<Map<String, Object>> options() {
        List<Map<String, Object>> out = new ArrayList<>();
        if (data().get("options") instanceof List<?> list) {
            for (Object item : list) out.add(map(item));
        }
        return out;
    }

    private Map<String, Object> option(String name) {
        for (Map<String, Object> option : options()) {
            if (name.equals(option.get("name"))) return option;
        }
        return Collections.emptyMap();
    }

    @SuppressWarnings("unchecked")
    static Map<String, Object> map(Object value) {
        return value instanceof Map ? (Map<String, Object>) value : Collections.emptyMap();
    }

    static String text(Object value) {
        return value == null ? "" : value.toString();
    }
}
