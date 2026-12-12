"""Interactions server: signature check, PING and dispatch to handlers."""

from __future__ import annotations

import inspect
import json
import logging
import time
from typing import Any, Awaitable, Callable, Mapping, Union

from aiohttp import web
from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

from .types import (
    INTERACTION_AUTOCOMPLETE,
    INTERACTION_COMMAND,
    INTERACTION_COMPONENT,
    INTERACTION_MODAL_SUBMIT,
    INTERACTION_PING,
    RESPONSE_PONG,
    Interaction,
    Response,
    ephemeral,
    suggest,
)

#: Maximum age of a delivery, in seconds: a captured delivery cannot be
#: replayed later.
MAX_TIMESTAMP_AGE = 5 * 60

log = logging.getLogger("nocki")

Handler = Callable[[Interaction], Union[Response, Awaitable[Response]]]


def parse_public_key(hex_key: str) -> Ed25519PublicKey:
    """The public key in hex, as the portal shows it."""
    try:
        raw = bytes.fromhex(hex_key.strip())
    except ValueError as exc:
        raise ValueError("nocki: invalid public key (expected 64 hex characters)") from exc
    if len(raw) != 32:
        raise ValueError("nocki: invalid public key (expected 64 hex characters)")
    return Ed25519PublicKey.from_public_bytes(raw)


def verify(public_key: Ed25519PublicKey, timestamp: str, body: bytes, signature: str, *, now: float | None = None) -> bool:
    """Checks a delivery's signature: Ed25519 over timestamp + body, and a recent timestamp.

    Every bot must do this before trusting a delivery.
    """
    try:
        seconds = int(timestamp)
        raw = bytes.fromhex(signature)
    except (TypeError, ValueError):
        return False
    age = (time.time() if now is None else now) - seconds
    if age > MAX_TIMESTAMP_AGE or age < -60 or len(raw) != 64:
        return False
    try:
        public_key.verify(raw, timestamp.encode() + body)
    except InvalidSignature:
        return False
    return True


class InteractionServer:
    """The bot's interactions URL.

    ::

        server = InteractionServer(os.environ["NOCKI_PUBLIC_KEY"])

        @server.command("weather")
        async def weather(interaction):
            return text(f"Weather in {interaction.string('city')}: 24 °C")

        web.run_app(server.app(), port=8787)
    """

    def __init__(self, public_key: Ed25519PublicKey | str):
        self.public_key = parse_public_key(public_key) if isinstance(public_key, str) else public_key
        self._commands: dict[str, Handler] = {}
        self._autocomplete: dict[str, Handler] = {}
        self._components: list[tuple[str, Handler]] = []
        self._modals: list[tuple[str, Handler]] = []
        #: Answers what no handler took. Default: an ephemeral notice to the caller.
        self.fallback: Handler | None = None

    # Registrars work as decorators or as direct calls.

    def command(self, name: str, handler: Handler | None = None):
        """A slash command, by name."""
        return self._register(lambda h: self._commands.__setitem__(name, h), handler)

    def autocomplete(self, command: str, handler: Handler | None = None):
        """Suggestions for a command's options. Answer with ``suggest(...)``."""
        return self._register(lambda h: self._autocomplete.__setitem__(command, h), handler)

    def component(self, prefix: str, handler: Handler | None = None):
        """Clicks and selections whose custom_id starts with the prefix. First match wins."""
        return self._register(lambda h: self._components.append((prefix, h)), handler)

    def modal(self, prefix: str, handler: Handler | None = None):
        """Modal submissions whose custom_id starts with the prefix."""
        return self._register(lambda h: self._modals.append((prefix, h)), handler)

    @staticmethod
    def _register(store: Callable[[Handler], None], handler: Handler | None):
        if handler is not None:
            store(handler)
            return handler

        def decorator(fn: Handler) -> Handler:
            store(fn)
            return fn

        return decorator

    async def handle(self, body: bytes, headers: Mapping[str, str]) -> tuple[int, dict[str, Any] | str]:
        """The framework-free core: returns ``(status, body)``.

        Plug it into any web server (FastAPI, Starlette...). ``app()`` already does
        this with aiohttp.
        """
        lower = {key.lower(): value for key, value in headers.items()}
        # The signature first, always: without it, anyone who finds the URL can
        # send commands on Nocki's behalf.
        if not verify(
            self.public_key,
            lower.get("x-signature-timestamp", ""),
            body,
            lower.get("x-signature-ed25519", ""),
        ):
            return 401, "invalid signature"
        try:
            raw = json.loads(body)
        except ValueError:
            log.warning("nocki: unreadable delivery")
            return 400, "invalid JSON"
        response = await self.dispatch(Interaction(raw))
        return 200, response.to_dict()

    async def dispatch(self, interaction: Interaction) -> Response:
        handler: Handler | None = None
        kind = interaction.type
        if kind == INTERACTION_PING:
            return Response(RESPONSE_PONG)
        if kind == INTERACTION_COMMAND:
            handler = self._commands.get(interaction.name)
        elif kind == INTERACTION_AUTOCOMPLETE:
            handler = self._autocomplete.get(interaction.name)
            if handler is None:
                return suggest()
        elif kind == INTERACTION_COMPONENT:
            handler = _match(self._components, interaction.custom_id)
        elif kind == INTERACTION_MODAL_SUBMIT:
            handler = _match(self._modals, interaction.custom_id)
        handler = handler or self.fallback
        if handler is None:
            return ephemeral("This bot can't handle that.")
        result = handler(interaction)
        if inspect.isawaitable(result):
            result = await result
        return result

    async def _aiohttp_handler(self, request: web.Request) -> web.StreamResponse:
        if request.method != "POST":
            return web.Response(status=405, text="use POST")
        body = await request.content.read(1 << 20)
        status, payload = await self.handle(body, request.headers)
        if isinstance(payload, str):
            return web.Response(status=status, text=payload)
        return web.json_response(payload, status=status)

    def app(self, path: str = "/interactions") -> web.Application:
        """A ready ``aiohttp.web.Application`` with the route at ``path``."""
        application = web.Application()
        application.router.add_route("*", path, self._aiohttp_handler)
        return application


def _match(items: list[tuple[str, Handler]], custom_id: str) -> Handler | None:
    for prefix, handler in items:
        if custom_id.startswith(prefix):
            return handler
    return None
