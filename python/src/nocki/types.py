"""Types and builders: commands, components, interactions and responses.

Everything sent to Nocki is a plain ``dict`` (the API's own JSON, with no
conversion layer to keep in sync): the builders here only save typing and
field-name mistakes. What arrives (an interaction) is wrapped in
``Interaction``, with readers for the options Nocki has already typed.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Literal

__all__ = [
    "OptionType", "option", "command",
    "COMPONENT_ROW", "COMPONENT_BUTTON", "COMPONENT_SELECT", "COMPONENT_TEXT_INPUT",
    "BUTTON_PRIMARY", "BUTTON_SECONDARY", "BUTTON_SUCCESS", "BUTTON_DANGER", "BUTTON_LINK",
    "INPUT_SHORT", "INPUT_PARAGRAPH",
    "row", "button", "link_button", "select_option", "select", "text_input",
    "INTERACTION_PING", "INTERACTION_COMMAND", "INTERACTION_COMPONENT",
    "INTERACTION_AUTOCOMPLETE", "INTERACTION_MODAL_SUBMIT",
    "RESPONSE_PONG", "RESPONSE_MESSAGE", "RESPONSE_DEFERRED", "RESPONSE_DEFERRED_UPDATE",
    "RESPONSE_UPDATE_MESSAGE", "RESPONSE_AUTOCOMPLETE", "RESPONSE_MODAL",
    "display_name", "Interaction", "Response",
    "message", "reply", "text", "ephemeral", "defer", "defer_update", "update", "show_modal", "suggest",
    "Permissions", "CommandBuilder", "MessageBuilder", "ModalBuilder",
]

# --- Command options ----------------------------------------------------------

OptionType = Literal["string", "integer", "boolean", "user", "channel", "role"]


def option(
    name: str,
    description: str,
    type: OptionType = "string",
    *,
    required: bool = False,
    choices: list[str] | None = None,
    autocomplete: bool = False,
) -> dict[str, Any]:
    """A slash command option."""
    out: dict[str, Any] = {"name": name, "description": description, "type": type}
    if required:
        out["required"] = True
    if choices:
        out["choices"] = choices
    if autocomplete:
        out["autocomplete"] = True
    return out


def command(
    name: str,
    description: str,
    options: list[dict[str, Any]] | None = None,
    *,
    required_permissions: int = 0,
) -> dict[str, Any]:
    """A slash command. ``required_permissions``: permission bits required to run it."""
    out: dict[str, Any] = {"name": name, "description": description, "options": options or []}
    if required_permissions:
        out["required_permissions"] = required_permissions
    return out


# --- Components ---------------------------------------------------------------

COMPONENT_ROW = 1
COMPONENT_BUTTON = 2
COMPONENT_SELECT = 3
COMPONENT_TEXT_INPUT = 4

BUTTON_PRIMARY = 1
BUTTON_SECONDARY = 2
BUTTON_SUCCESS = 3
BUTTON_DANGER = 4
#: Opens a URL and does not create an interaction.
BUTTON_LINK = 5

INPUT_SHORT = 1
INPUT_PARAGRAPH = 2


def row(*children: dict[str, Any]) -> dict[str, Any]:
    """Action row: up to 5 buttons, or one select menu, or (in a modal) one text input."""
    return {"type": COMPONENT_ROW, "components": list(children)}


def button(style: int, label: str, custom_id: str, *, disabled: bool = False, emoji: str | None = None) -> dict[str, Any]:
    """A button that creates an interaction with ``custom_id``."""
    out: dict[str, Any] = {"type": COMPONENT_BUTTON, "style": style, "label": label, "custom_id": custom_id}
    if disabled:
        out["disabled"] = True
    if emoji:
        out["emoji"] = emoji
    return out


def link_button(label: str, url: str) -> dict[str, Any]:
    """A button that opens a URL (http or https) without reaching the bot."""
    return {"type": COMPONENT_BUTTON, "style": BUTTON_LINK, "label": label, "url": url}


def select_option(label: str, value: str, *, description: str | None = None, default: bool = False) -> dict[str, Any]:
    out: dict[str, Any] = {"label": label, "value": value}
    if description:
        out["description"] = description
    if default:
        out["default"] = True
    return out


def select(
    custom_id: str,
    placeholder: str,
    *options: dict[str, Any],
    min_values: int | None = None,
    max_values: int | None = None,
) -> dict[str, Any]:
    """A select menu."""
    out: dict[str, Any] = {
        "type": COMPONENT_SELECT,
        "custom_id": custom_id,
        "placeholder": placeholder,
        "options": list(options),
    }
    if min_values is not None:
        out["min_values"] = min_values
    if max_values is not None:
        out["max_values"] = max_values
    return out


def text_input(
    custom_id: str,
    label: str,
    style: int = INPUT_SHORT,
    *,
    required: bool | None = None,
    min_length: int | None = None,
    max_length: int | None = None,
    placeholder: str | None = None,
    value: str | None = None,
) -> dict[str, Any]:
    """A modal text input."""
    out: dict[str, Any] = {"type": COMPONENT_TEXT_INPUT, "custom_id": custom_id, "label": label, "style": style}
    for key, item in (
        ("required", required),
        ("min_length", min_length),
        ("max_length", max_length),
        ("placeholder", placeholder),
        ("value", value),
    ):
        if item is not None:
            out[key] = item
    return out


# --- Interactions -------------------------------------------------------------

INTERACTION_PING = 1
INTERACTION_COMMAND = 2
INTERACTION_COMPONENT = 3
INTERACTION_AUTOCOMPLETE = 4
INTERACTION_MODAL_SUBMIT = 5

RESPONSE_PONG = 1
RESPONSE_MESSAGE = 4
RESPONSE_DEFERRED = 5
RESPONSE_DEFERRED_UPDATE = 6
RESPONSE_UPDATE_MESSAGE = 7
RESPONSE_AUTOCOMPLETE = 8
RESPONSE_MODAL = 9


def display_name(user: dict[str, Any]) -> str:
    """Nickname, else display name, else username."""
    return user.get("nickname") or user.get("display_name") or user.get("username") or ""


@dataclass
class Interaction:
    """A delivery from Nocki to your interactions URL (the JSON is in ``raw``)."""

    raw: dict[str, Any]

    @property
    def type(self) -> int:
        return int(self.raw.get("type", 0))

    @property
    def id(self) -> str:
        return self.raw.get("id", "")

    @property
    def token(self) -> str:
        """Interaction token: used to continue it (``Client.follow_up``)."""
        return self.raw.get("token", "")

    @property
    def application_id(self) -> str:
        return self.raw.get("application_id", "")

    @property
    def server_id(self) -> str:
        return self.raw.get("server_id", "")

    @property
    def channel_id(self) -> str:
        return self.raw.get("channel_id", "")

    @property
    def user(self) -> dict[str, Any]:
        return self.raw.get("user") or {}

    @property
    def data(self) -> dict[str, Any]:
        return self.raw.get("data") or {}

    @property
    def name(self) -> str:
        """Command name (commands and autocomplete)."""
        return self.data.get("name", "")

    @property
    def custom_id(self) -> str:
        """custom_id of the button, select menu or modal."""
        return self.data.get("custom_id", "")

    @property
    def values(self) -> list[str]:
        """What was picked in a select menu."""
        return list(self.data.get("values") or [])

    @property
    def message(self) -> dict[str, Any] | None:
        """On a click: the message the button belongs to."""
        return self.raw.get("message")

    def _option(self, name: str) -> dict[str, Any] | None:
        for item in self.data.get("options") or []:
            if item.get("name") == name:
                return item
        return None

    def string(self, name: str) -> str:
        """A text option (or the id of a user, channel or role). Empty when absent."""
        item = self._option(name)
        if item is None or item.get("value") is None:
            return ""
        value = item["value"]
        return value if isinstance(value, str) else str(value)

    def integer(self, name: str) -> int | None:
        """A number option; ``None`` when absent."""
        item = self._option(name)
        if item is None:
            return None
        value = item.get("value")
        if isinstance(value, bool):
            return None
        if isinstance(value, int):
            return value
        try:
            return int(str(value))
        except (TypeError, ValueError):
            return None

    def boolean(self, name: str) -> bool:
        """A yes/no option (false when absent)."""
        item = self._option(name)
        return bool(item and item.get("value") is True)

    def focused(self) -> tuple[str, str]:
        """In autocomplete: the option being typed and what it holds so far."""
        for item in self.data.get("options") or []:
            if item.get("focused"):
                return item.get("name", ""), self.string(item.get("name", ""))
        return "", ""

    def modal_value(self, custom_id: str) -> str:
        """What was filled in a modal field."""
        for item in self.data.get("components") or []:
            if item.get("custom_id") == custom_id:
                return item.get("value", "")
        return ""


# --- Responses ----------------------------------------------------------------


@dataclass
class Response:
    """What a handler returns for a delivery."""

    type: int
    data: Any = field(default=None)

    def to_dict(self) -> dict[str, Any]:
        return {"type": self.type} if self.data is None else {"type": self.type, "data": self.data}


def message(content: str = "", *, ephemeral: bool = False, components: list[dict[str, Any]] | None = None) -> dict[str, Any]:
    """Message content. ``components=None`` leaves them as they are; ``[]`` removes them all."""
    out: dict[str, Any] = {}
    if content:
        out["content"] = content
    if ephemeral:
        out["ephemeral"] = True
    if components is not None:
        out["components"] = components
    return out


def reply(data: dict[str, Any]) -> Response:
    """A message in the channel, sent as the bot."""
    return Response(RESPONSE_MESSAGE, data)


def text(content: str) -> Response:
    """A text message in the channel."""
    return reply(message(content))


def ephemeral(content: str) -> Response:
    """Only the caller sees it (gone after a reload)."""
    return reply(message(content, ephemeral=True))


def defer() -> Response:
    """The answer comes later: the bot has 15 minutes to ``Client.follow_up``."""
    return Response(RESPONSE_DEFERRED)


def defer_update() -> Response:
    """Acknowledges a click without sending or changing anything now."""
    return Response(RESPONSE_DEFERRED_UPDATE)


def update(data: dict[str, Any]) -> Response:
    """Edits the message whose button was clicked."""
    return Response(RESPONSE_UPDATE_MESSAGE, data)


def show_modal(custom_id: str, title: str, *rows: dict[str, Any]) -> Response:
    """Opens a form. Each row holds one ``text_input``."""
    return Response(RESPONSE_MODAL, {"custom_id": custom_id, "title": title, "components": list(rows)})


def suggest(*choices: tuple[str, Any]) -> Response:
    """Autocomplete: up to 25 suggestions, each ``(name, value)``."""
    return Response(
        RESPONSE_AUTOCOMPLETE,
        {"choices": [{"name": name, "value": value} for name, value in choices[:25]]},
    )


# --- Permissions & fluent builders -------------------------------------------


class Permissions:
    """Permission bit flags used in install URLs, roles, and command restrictions."""

    SERVER_MANAGE = 1 << 0
    MEMBER_KICK = 1 << 3
    MEMBER_BAN = 1 << 4
    ROLE_MANAGE = 1 << 5
    CHANNEL_CREATE = 1 << 6
    CHANNEL_MANAGE = 1 << 7
    CHANNEL_DELETE = 1 << 8
    CHANNEL_READ = 1 << 9
    CHANNEL_WRITE = 1 << 10
    MESSAGE_SEND = 1 << 11
    MESSAGE_MANAGE = 1 << 12

    @staticmethod
    def combine(*bits: int) -> int:
        mask = 0
        for bit in bits:
            mask |= bit
        return mask

    @staticmethod
    def has(mask: int, bit: int) -> bool:
        return (mask & bit) == bit


class CommandBuilder:
    """Fluent builder for slash commands."""

    def __init__(self, name: str, description: str):
        self._name = name
        self._description = description
        self._options: list[dict[str, Any]] = []
        self._required_permissions = 0

    def option(
        self,
        name: str,
        description: str,
        type: OptionType = "string",
        *,
        required: bool = False,
        choices: list[str] | None = None,
        autocomplete: bool = False,
    ) -> "CommandBuilder":
        self._options.append(option(name, description, type, required=required, choices=choices, autocomplete=autocomplete))
        return self

    def required_permissions(self, *bits: int) -> "CommandBuilder":
        self._required_permissions = Permissions.combine(*bits)
        return self

    def build(self) -> dict[str, Any]:
        return command(self._name, self._description, self._options, required_permissions=self._required_permissions)


class MessageBuilder:
    """Fluent builder for messages with text, ephemeral flag, and action rows."""

    def __init__(self, content: str = ""):
        self._content = content
        self._ephemeral = False
        self._rows: list[dict[str, Any]] | None = None

    def content(self, value: str) -> "MessageBuilder":
        self._content = value
        return self

    def ephemeral(self, flag: bool = True) -> "MessageBuilder":
        self._ephemeral = flag
        return self

    def add_row(self, *children: dict[str, Any]) -> "MessageBuilder":
        if self._rows is None:
            self._rows = []
        self._rows.append(row(*children))
        return self

    def clear_components(self) -> "MessageBuilder":
        self._rows = []
        return self

    def build(self) -> dict[str, Any]:
        return message(self._content, ephemeral=self._ephemeral, components=self._rows)


class ModalBuilder:
    """Fluent builder for interaction modals."""

    def __init__(self, custom_id: str, title: str):
        self._custom_id = custom_id
        self._title = title
        self._rows: list[dict[str, Any]] = []

    def short_field(self, custom_id: str, label: str, **kwargs: Any) -> "ModalBuilder":
        self._rows.append(row(text_input(custom_id, label, INPUT_SHORT, **kwargs)))
        return self

    def paragraph_field(self, custom_id: str, label: str, **kwargs: Any) -> "ModalBuilder":
        self._rows.append(row(text_input(custom_id, label, INPUT_PARAGRAPH, **kwargs)))
        return self

    def build_response(self) -> Response:
        return show_modal(self._custom_id, self._title, *self._rows)
