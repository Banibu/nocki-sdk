"""Client for the REST routes under ``/api/public/v1``."""

from __future__ import annotations

import asyncio
import json
import math
import os
from dataclasses import dataclass
from typing import Any, Callable
from urllib.parse import quote

import aiohttp

USER_AGENT = "nocki-sdk-python/0.1"
DEFAULT_BASE_URL = "https://api.nocki.com.br"


def resolve_base_url(base_url: str | None = None) -> str:
    raw = (base_url or os.environ.get("NOCKI_API") or DEFAULT_BASE_URL).strip()
    return raw.rstrip("/")


@dataclass
class RateLimit:
    """What the ``X-RateLimit-*`` headers of the last response said."""

    limit: int
    remaining: int
    reset_after: float
    bucket: str


class APIError(Exception):
    """An API refusal: status, error code and message."""

    def __init__(self, status: int, code: str = "", message: str = "", retry_after: float = 0.0, is_global: bool = False):
        super().__init__(f"nocki: {status} {code}: {message}")
        self.status = status
        self.code = code
        self.message = message
        #: On a 429: how many seconds to wait.
        self.retry_after = retry_after
        #: On a 429: whether it was the bot-wide limit (not the route's).
        self.is_global = is_global


def _path(value: str) -> str:
    return quote(value, safe="")


class Client:
    """Typed REST with the bot token, honoring rate limits.

    Use it as a context manager (``async with Client(...) as client``) or call
    ``await client.close()`` when done.
    """

    def __init__(
        self,
        token_or_base_url: str,
        token: str | None = None,
        *,
        base_url: str | None = None,
        max_retries: int = 3,
        timeout: float = 15.0,
        on_rate_limit: Callable[[RateLimit], None] | None = None,
        session: aiohttp.ClientSession | None = None,
    ):
        if token is None:
            resolved_token = token_or_base_url
            resolved_base = resolve_base_url(base_url)
        else:
            resolved_token = token
            resolved_base = resolve_base_url(token_or_base_url)
        self.base_url = resolved_base
        self.token = resolved_token
        #: How many times to retry a call that got a 429, waiting retry_after.
        self.max_retries = max_retries
        self.on_rate_limit = on_rate_limit
        self._timeout = aiohttp.ClientTimeout(total=timeout)
        self._session = session
        self._owns_session = session is None

    async def __aenter__(self) -> "Client":
        return self

    async def __aexit__(self, *_exc: object) -> None:
        await self.close()

    async def close(self) -> None:
        if self._session is not None and self._owns_session:
            await self._session.close()
            self._session = None

    def _http(self) -> aiohttp.ClientSession:
        if self._session is None:
            self._session = aiohttp.ClientSession(timeout=self._timeout)
        return self._session

    async def request(self, method: str, path: str, body: Any = None, *, auth: bool = True) -> Any:
        """Raw call: returns the response JSON (or ``None``)."""
        headers = {"User-Agent": USER_AGENT}
        payload = None
        if body is not None:
            headers["Content-Type"] = "application/json"
            payload = json.dumps(body).encode()
        if auth:
            headers["Authorization"] = f"Bot {self.token}"
        attempt = 0
        while True:
            async with self._http().request(method, self.base_url + path, data=payload, headers=headers) as res:
                raw = await res.read()
                if self.on_rate_limit and res.headers.get("X-RateLimit-Bucket"):
                    self.on_rate_limit(
                        RateLimit(
                            limit=int(res.headers.get("X-RateLimit-Limit", "0") or 0),
                            remaining=int(res.headers.get("X-RateLimit-Remaining", "0") or 0),
                            reset_after=float(res.headers.get("X-RateLimit-Reset-After", "0") or 0),
                            bucket=res.headers.get("X-RateLimit-Bucket", ""),
                        )
                    )
                if 200 <= res.status < 300:
                    return json.loads(raw) if raw else None
                error = _api_error(res.status, raw)
                if res.status == 429 and attempt < self.max_retries:
                    attempt += 1
                    await asyncio.sleep(error.retry_after if error.retry_after > 0 else 1.0)
                    continue
                raise error

    # --- servers and messages ---

    async def server(self, server_id: str) -> dict[str, Any]:
        """A server the bot is installed in."""
        return await self.request("GET", f"/api/public/v1/servers/{_path(server_id)}")

    async def channels(self, server_id: str) -> list[dict[str, Any]]:
        out = await self.request("GET", f"/api/public/v1/servers/{_path(server_id)}/channels")
        return (out or {}).get("channels", [])

    async def create_channel(self, server_id: str, name: str, type: str = "text") -> dict[str, Any]:
        """Creates a text or voice channel in the server (requires CHANNEL_CREATE)."""
        return await self.request("POST", f"/api/public/v1/servers/{_path(server_id)}/channels", {"name": name, "type": type})

    async def members(self, server_id: str, *, limit: int | None = None) -> list[dict[str, Any]]:
        """Lists server members and their role IDs (limit 1..200)."""
        query = f"?limit={limit}" if limit else ""
        out = await self.request("GET", f"/api/public/v1/servers/{_path(server_id)}/members{query}")
        return (out or {}).get("members", [])

    async def roles(self, server_id: str) -> list[dict[str, Any]]:
        """Lists the roles defined in a server."""
        out = await self.request("GET", f"/api/public/v1/servers/{_path(server_id)}/roles")
        return (out or {}).get("roles", [])

    async def add_member_role(self, server_id: str, user_id: str, role_id: str) -> None:
        """Assigns a role to a server member (requires ROLE_MANAGE)."""
        await self.request(
            "PUT",
            f"/api/public/v1/servers/{_path(server_id)}/members/{_path(user_id)}/roles/{_path(role_id)}",
        )

    async def remove_member_role(self, server_id: str, user_id: str, role_id: str) -> None:
        """Removes a role from a server member (requires ROLE_MANAGE)."""
        await self.request(
            "DELETE",
            f"/api/public/v1/servers/{_path(server_id)}/members/{_path(user_id)}/roles/{_path(role_id)}",
        )

    async def messages(self, channel_id: str, *, limit: int | None = None) -> list[dict[str, Any]]:
        """Reads recent messages in a text channel (limit 1..100, requires CHANNEL_READ)."""
        query = f"?limit={limit}" if limit else ""
        out = await self.request("GET", f"/api/public/v1/channels/{_path(channel_id)}/messages{query}")
        return (out or {}).get("messages", [])

    async def send_message(self, channel_id: str, data: dict[str, Any] | str) -> dict[str, Any]:
        """Posts in the channel as the bot. ``data``: text or ``message(...)``."""
        body = {"content": data} if isinstance(data, str) else data
        return await self.request("POST", f"/api/public/v1/channels/{_path(channel_id)}/messages", body)

    async def edit_message(self, channel_id: str, message_id: str, data: dict[str, Any] | str) -> None:
        """Replaces the text and/or components of one of the bot's messages."""
        body = {"content": data} if isinstance(data, str) else data
        await self.request("PATCH", f"/api/public/v1/channels/{_path(channel_id)}/messages/{_path(message_id)}", body)

    async def delete_message(self, channel_id: str, message_id: str) -> None:
        """Deletes a message (bot's own messages, or any message with MESSAGE_MANAGE)."""
        await self.request("DELETE", f"/api/public/v1/channels/{_path(channel_id)}/messages/{_path(message_id)}")

    async def add_reaction(self, channel_id: str, message_id: str, emoji: str) -> None:
        """Adds an emoji reaction to a message as the bot."""
        await self.request(
            "PUT",
            f"/api/public/v1/channels/{_path(channel_id)}/messages/{_path(message_id)}/reactions/{_path(emoji)}",
        )

    async def remove_reaction(self, channel_id: str, message_id: str, emoji: str) -> None:
        """Removes the bot's emoji reaction from a message."""
        await self.request(
            "DELETE",
            f"/api/public/v1/channels/{_path(channel_id)}/messages/{_path(message_id)}/reactions/{_path(emoji)}",
        )

    async def pin_message(self, channel_id: str, message_id: str) -> None:
        """Pins a message in the channel (requires MESSAGE_MANAGE)."""
        await self.request("PUT", f"/api/public/v1/channels/{_path(channel_id)}/pins/{_path(message_id)}")

    async def unpin_message(self, channel_id: str, message_id: str) -> None:
        """Unpins a message in the channel (requires MESSAGE_MANAGE)."""
        await self.request("DELETE", f"/api/public/v1/channels/{_path(channel_id)}/pins/{_path(message_id)}")

    # --- commands ---

    async def global_commands(self, app_id: str) -> list[dict[str, Any]]:
        out = await self.request("GET", f"/api/public/v1/applications/{_path(app_id)}/commands")
        return (out or {}).get("commands", [])

    async def set_global_commands(self, app_id: str, commands: list[dict[str, Any]]) -> list[dict[str, Any]]:
        """Replaces the global commands with the full list. Idempotent: call it on startup."""
        out = await self.request("PUT", f"/api/public/v1/applications/{_path(app_id)}/commands", commands or [])
        return (out or {}).get("commands", [])

    async def set_server_commands(self, app_id: str, server_id: str, commands: list[dict[str, Any]]) -> list[dict[str, Any]]:
        """Commands for one server only (handy for testing before going global)."""
        out = await self.request(
            "PUT",
            f"/api/public/v1/applications/{_path(app_id)}/servers/{_path(server_id)}/commands",
            commands or [],
        )
        return (out or {}).get("commands", [])

    # --- interaction follow-ups (authenticated by the interaction token) ---

    async def follow_up(self, interaction_token: str, data: dict[str, Any] | str) -> None:
        """Continues an interaction (up to 15 minutes). After ``defer()``, this is the answer."""
        body = {"content": data} if isinstance(data, str) else data
        await self.request("POST", f"/api/public/v1/interactions/{_path(interaction_token)}/messages", body, auth=False)

    async def edit_original(self, interaction_token: str, data: dict[str, Any] | str) -> None:
        """Edits the interaction's public response (on a click, the button's message)."""
        body = {"content": data} if isinstance(data, str) else data
        await self.request(
            "PATCH", f"/api/public/v1/interactions/{_path(interaction_token)}/messages/original", body, auth=False
        )

    async def gateway_bot(self) -> dict[str, Any]:
        """Where to connect the gateway and how many shards to use."""
        return await self.request("GET", "/api/public/v1/gateway/bot")


def _api_error(status: int, raw: bytes) -> APIError:
    try:
        envelope = json.loads(raw) if raw else {}
    except ValueError:
        envelope = {}
    error = envelope.get("error") or {}
    retry_after = float(envelope.get("retry_after") or 0)
    # Rounded up to the millisecond, like the other SDKs.
    retry_after = math.ceil(retry_after * 1000) / 1000
    return APIError(
        status,
        error.get("code", ""),
        error.get("message", ""),
        retry_after=retry_after,
        is_global=bool(envelope.get("global")),
    )
