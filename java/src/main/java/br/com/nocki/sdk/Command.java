package br.com.nocki.sdk;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * A slash command, built fluently:
 *
 * <pre>{@code
 * Command.of("weather", "Weather in a city")
 *     .option(Command.Option.string("city", "Which city").required().autocomplete());
 * }</pre>
 */
public final class Command implements Json.JsonWritable {
    private final String name;
    private final String description;
    private final List<Option> options = new ArrayList<>();
    private long requiredPermissions;

    private Command(String name, String description) {
        this.name = name;
        this.description = description;
    }

    public static Command of(String name, String description) {
        return new Command(name, description);
    }

    public Command option(Option option) {
        options.add(option);
        return this;
    }

    /** Permission bits required to run the command (0: anyone who can write in the channel). */
    public Command requiredPermissions(long bits) {
        this.requiredPermissions = bits;
        return this;
    }

    @Override
    public Object toJson() {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("name", name);
        out.put("description", description);
        List<Object> list = new ArrayList<>();
        for (Option option : options) list.add(option.toJson());
        out.put("options", list);
        if (requiredPermissions != 0) out.put("required_permissions", requiredPermissions);
        return out;
    }

    /** A command option. Types: string, integer, boolean, user, channel, role. */
    public static final class Option implements Json.JsonWritable {
        private final String name;
        private final String description;
        private final String type;
        private boolean required;
        private boolean autocomplete;
        private List<String> choices;

        private Option(String name, String description, String type) {
            this.name = name;
            this.description = description;
            this.type = type;
        }

        public static Option string(String name, String description) {
            return new Option(name, description, "string");
        }

        public static Option integer(String name, String description) {
            return new Option(name, description, "integer");
        }

        public static Option bool(String name, String description) {
            return new Option(name, description, "boolean");
        }

        public static Option user(String name, String description) {
            return new Option(name, description, "user");
        }

        public static Option channel(String name, String description) {
            return new Option(name, description, "channel");
        }

        public static Option role(String name, String description) {
            return new Option(name, description, "role");
        }

        public Option required() {
            this.required = true;
            return this;
        }

        /** The bot suggests values while the user types (text or number options, without choices). */
        public Option autocomplete() {
            this.autocomplete = true;
            return this;
        }

        /** A closed set of values. */
        public Option choices(String... values) {
            this.choices = List.of(values);
            return this;
        }

        @Override
        public Object toJson() {
            Map<String, Object> out = new LinkedHashMap<>();
            out.put("name", name);
            out.put("description", description);
            out.put("type", type);
            if (required) out.put("required", true);
            if (autocomplete) out.put("autocomplete", true);
            if (choices != null && !choices.isEmpty()) out.put("choices", choices);
            return out;
        }
    }
}
