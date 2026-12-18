"""Event gateway: one connection per shard, heartbeat, RESUME and reconnect."""

from __future__ import annotations

import asyncio
import inspect
import json
import logging
from dataclasses import dataclass
from typing import Any, Awaitable, Callable, Union

import aiohttp

from .client import Client, resolve_base_url

INTENT_SERVERS = 1 << 0
#: Privileged: enable it in the portal.
INTENT_SERVER_MEMBERS = 1 << 1
INTENT_SERVER_MESSAGES = 1 << 9
INTENT_SERVER_REACTIONS = 1 << 10
#: Privileged: enable it in the portal.
INTENT_MESSAGE_CONTENT = 1 << 15

#: Closes that retrying cannot fix: invalid token, shard or intents.
FATAL_CLOSE_CODES = frozenset({4004, 4010, 4011, 4013, 4014})

log = logging.getLogger("nocki")


def shard_for(server_id: str, shards: int) -> int:
    """A server's shard: 32-bit FNV-1a of the id modulo the shard count (same as Nocki)."""
    if shards <= 1:
        return 0
    value = 0x811C9DC5
    for byte in server_id.encode():
        value ^= byte
        value = (value * 0x01000193) & 0xFFFFFFFF
    return value % shards


@dataclass
class Event:
    """A received event."""

    shard: int
    #: MESSAGE_CREATE, MESSAGE_REACTION_ADD, SERVER_MEMBER_ADD, READY…
    name: str
    #: Sequence (stream id): what RESUME uses.
    seq: str
    data: Any


class FatalClose(Exception):
    """The gateway closed in a way that retrying cannot fix."""

    def __init__(self, code: int, reason: str):
        super().__init__(f"nocki: gateway closed with {code}: {reason}")
        self.code = code
        self.reason = reason


class _Reconnect(Exception):
    pass


EventHandler = Callable[[Event], Union[None, Awaitable[None]]]


class Gateway:
    """Keeps the event connections up, one per shard.

    ::

        gateway = Gateway(base_url, token, intents=INTENT_SERVER_MESSAGES)

        @gateway.on_event
        async def show(event):
            print(event.shard, event.name)

        await gateway.run()
    """

    def __init__(
        self,
        token_or_base_url: str,
        token: str | None = None,
        *,
        base_url: str | None = None,
        intents: int = INTENT_SERVERS,
        shards: int = 0,
        only_shards: list[int] | None = None,
        handler: EventHandler | None = None,
    ):
        if token is None:
            self.token = token_or_base_url
            self.base_url = resolve_base_url(base_url)
        else:
            self.token = token
            self.base_url = resolve_base_url(token_or_base_url)
        self.intents = intents
        #: 0 asks GET /gateway/bot how many to use.
        self.shards = shards
        #: Only these shards (to split the bot across processes). Empty: all.
        self.only_shards = only_shards or []
        self.handler = handler

    def on_event(self, handler: EventHandler) -> EventHandler:
        """Decorator: receives every event, from all shards."""
        self.handler = handler
        return handler

    def url(self) -> str:
        base = self.base_url.replace("https://", "wss://", 1).replace("http://", "ws://", 1)
        return base + "/api/public/v1/gateway"

    async def run(self) -> None:
        """Opens the shards and keeps them up. Only ends on ``FatalClose`` or cancellation."""
        shards = self.shards
        if shards <= 0:
            async with Client(self.base_url, self.token) as client:
                shards = int((await client.gateway_bot()).get("shards") or 1)
        targets = self.only_shards or list(range(shards))
        async with aiohttp.ClientSession() as session:
            tasks = [asyncio.create_task(self._run_shard(session, shard, shards)) for shard in targets]
            try:
                done, _ = await asyncio.wait(tasks, return_when=asyncio.FIRST_EXCEPTION)
                for task in done:
                    task.result()
            finally:
                for task in tasks:
                    task.cancel()
                await asyncio.gather(*tasks, return_exceptions=True)

    async def _run_shard(self, session: aiohttp.ClientSession, shard: int, shards: int) -> None:
        state = {"session_id": "", "seq": ""}
        backoff = 1.0
        while True:
            try:
                ready = await self._session(session, shard, shards, state)
            except FatalClose:
                raise
            except asyncio.CancelledError:
                raise
            except Exception as exc:  # dropped: reconnect
                ready = getattr(exc, "ready", False)
                log.warning("nocki: shard %d dropped (%s); reconnecting in %.0fs", shard, exc, backoff)
            if ready:
                backoff = 1.0
            await asyncio.sleep(backoff)
            backoff = min(backoff * 2, 30.0)

    async def _session(self, session: aiohttp.ClientSession, shard: int, shards: int, state: dict[str, str]) -> bool:
        ready = False
        async with session.ws_connect(self.url()) as ws:
            hello = await ws.receive_json()
            interval = ((hello.get("d") or {}).get("heartbeat_interval") or 41250) / 1000

            if state["session_id"] and state["seq"]:
                await ws.send_json({"op": 6, "d": {"token": self.token, "session_id": state["session_id"], "seq": state["seq"]}})
            else:
                await ws.send_json({"op": 2, "d": {"token": self.token, "intents": self.intents, "shard": [shard, shards]}})

            async def beat() -> None:
                while True:
                    await asyncio.sleep(interval)
                    await ws.send_json({"op": 1, "d": state["seq"]})

            beater = asyncio.create_task(beat())
            try:
                async for frame in ws:
                    if frame.type != aiohttp.WSMsgType.TEXT:
                        continue
                    payload = json.loads(frame.data)
                    op = payload.get("op")
                    if op == 0:
                        if payload.get("s") is not None:
                            state["seq"] = str(payload["s"])
                        name = payload.get("t") or ""
                        if name == "READY":
                            state["session_id"] = (payload.get("d") or {}).get("session_id", "")
                            ready = True
                        elif name == "RESUMED":
                            ready = True
                        await self._emit(Event(shard, name, state["seq"], payload.get("d")))
                    elif op == 7:  # RECONNECT: reconnect and resume
                        raise _with_ready(_Reconnect("Nocki asked to reconnect"), ready)
                    elif op == 9:  # INVALID_SESSION: start over
                        state["session_id"], state["seq"] = "", ""
                        raise _with_ready(_Reconnect("invalid session: identifying again"), ready)
            finally:
                beater.cancel()
            code = ws.close_code or 0
            if code in FATAL_CLOSE_CODES:
                raise FatalClose(code, str(ws.exception() or ""))
            raise _with_ready(_Reconnect(f"connection closed ({code})"), ready)

    async def _emit(self, event: Event) -> None:
        if self.handler is None:
            return
        result = self.handler(event)
        if inspect.isawaitable(result):
            await result


def _with_ready(exc: Exception, ready: bool) -> Exception:
    setattr(exc, "ready", ready)
    return exc
