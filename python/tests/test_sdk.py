"""Python SDK tests. Run: ``python -m unittest discover -s tests`` in sdk/python."""

from __future__ import annotations

import asyncio
import json
import sys
import time
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "src"))

from aiohttp import web  # noqa: E402
from aiohttp.test_utils import TestServer  # noqa: E402
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey  # noqa: E402
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat  # noqa: E402

import nocki  # noqa: E402


def keypair() -> tuple[Ed25519PrivateKey, str]:
    private = Ed25519PrivateKey.generate()
    public_hex = private.public_key().public_bytes(Encoding.Raw, PublicFormat.Raw).hex()
    return private, public_hex


def signed(private: Ed25519PrivateKey, payload: dict, at: int | None = None) -> tuple[bytes, dict[str, str]]:
    body = json.dumps(payload).encode()
    timestamp = str(at if at is not None else int(time.time()))
    signature = private.sign(timestamp.encode() + body).hex()
    return body, {"X-Signature-Ed25519": signature, "X-Signature-Timestamp": timestamp}


class VerifyTest(unittest.TestCase):
    def test_accepts_fresh_and_refuses_tampered_or_old(self):
        private, public_hex = keypair()
        key = nocki.parse_public_key(public_hex)
        body, headers = signed(private, {"type": 1})
        ts, sig = headers["X-Signature-Timestamp"], headers["X-Signature-Ed25519"]
        self.assertTrue(nocki.verify(key, ts, body, sig))
        self.assertFalse(nocki.verify(key, ts, body + b" ", sig), "tampered body")
        old_body, old = signed(private, {"type": 1}, at=int(time.time()) - 6 * 60)
        self.assertFalse(
            nocki.verify(key, old["X-Signature-Timestamp"], old_body, old["X-Signature-Ed25519"]),
            "delivery older than 5 minutes",
        )
        self.assertFalse(nocki.verify(key, "abc", body, sig))

    def test_parse_public_key_rejects_garbage(self):
        with self.assertRaises(ValueError):
            nocki.parse_public_key("zz")


class InteractionServerTest(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        self.private, public_hex = keypair()
        self.server = nocki.InteractionServer(public_hex)

        @self.server.command("weather")
        async def weather(interaction: nocki.Interaction):
            return nocki.text(f"Weather in {interaction.string('city')}: {interaction.integer('degrees')} °C")

        self.server.component("vote:", lambda i: nocki.update(nocki.message(f"voted {i.custom_id}", components=[])))
        self.server.modal("form:", lambda i: nocki.ephemeral(i.modal_value("name")))

    async def call(self, payload: dict):
        body, headers = signed(self.private, payload)
        return await self.server.handle(body, headers)

    async def test_ping_command_component_modal(self):
        self.assertEqual(await self.call({"type": 1}), (200, {"type": 1}))

        status, out = await self.call({
            "type": 2,
            "data": {"name": "weather", "options": [
                {"name": "city", "type": "string", "value": "Recife"},
                {"name": "degrees", "type": "integer", "value": 31},
            ]},
        })
        self.assertEqual(status, 200)
        self.assertEqual(out, {"type": 4, "data": {"content": "Weather in Recife: 31 °C"}})

        _, out = await self.call({"type": 3, "data": {"custom_id": "vote:abc:1"}})
        self.assertEqual(out["type"], 7)
        self.assertEqual(out["data"]["components"], [], "an empty list removes the buttons")

        _, out = await self.call({"type": 5, "data": {"custom_id": "form:1", "components": [{"custom_id": "name", "value": "Ana"}]}})
        self.assertEqual(out, {"type": 4, "data": {"content": "Ana", "ephemeral": True}})

    async def test_unknown_and_autocomplete_defaults(self):
        _, out = await self.call({"type": 2, "data": {"name": "nothing"}})
        self.assertTrue(out["data"]["ephemeral"])
        _, out = await self.call({"type": 4, "data": {"name": "nothing"}})
        self.assertEqual(out, {"type": 8, "data": {"choices": []}})

    async def test_bad_signature_is_401(self):
        body, headers = signed(self.private, {"type": 1})
        headers["X-Signature-Ed25519"] = "00" * 64
        status, _ = await self.server.handle(body, headers)
        self.assertEqual(status, 401)

    async def test_aiohttp_app(self):
        async with TestServer(self.server.app()) as server:
            import aiohttp

            body, headers = signed(self.private, {"type": 1})
            async with aiohttp.ClientSession() as session:
                async with session.post(server.make_url("/interactions"), data=body, headers=headers) as res:
                    self.assertEqual(res.status, 200)
                    self.assertEqual(await res.json(), {"type": 1})
                async with session.post(server.make_url("/interactions"), data=body) as res:
                    self.assertEqual(res.status, 401)


class InteractionTest(unittest.TestCase):
    def test_readers(self):
        interaction = nocki.Interaction({
            "type": 4,
            "user": {"username": "ana", "display_name": None, "nickname": "Annie"},
            "data": {"name": "weather", "options": [
                {"name": "city", "type": "string", "value": "Rec", "focused": True},
                {"name": "n", "type": "integer", "value": "12"},
                {"name": "ok", "type": "boolean", "value": True},
            ]},
        })
        self.assertEqual(interaction.focused(), ("city", "Rec"))
        self.assertEqual(interaction.integer("n"), 12)
        self.assertTrue(interaction.boolean("ok"))
        self.assertIsNone(interaction.integer("missing"))
        self.assertEqual(nocki.display_name(interaction.user), "Annie")

    def test_suggest_caps_at_25(self):
        response = nocki.suggest(*[(str(i), i) for i in range(30)])
        self.assertEqual(len(response.data["choices"]), 25)


class ClientTest(unittest.IsolatedAsyncioTestCase):
    async def test_auth_retry_on_429_and_error(self):
        calls = {"n": 0}
        seen_auth = []

        async def messages(request: web.Request):
            seen_auth.append(request.headers.get("Authorization"))
            calls["n"] += 1
            if calls["n"] == 1:
                return web.json_response({"error": {"code": "rate_limited", "message": "slow down"}, "retry_after": 0.05}, status=429)
            body = await request.json()
            return web.json_response({"id": "1", "content": body["content"]})

        async def forbidden(_request: web.Request):
            return web.json_response({"error": {"code": "missing_access", "message": "missing access"}}, status=403)

        async def follow_up(request: web.Request):
            seen_auth.append(request.headers.get("Authorization"))
            return web.Response(status=204)

        app = web.Application()
        app.router.add_post("/api/public/v1/channels/c1/messages", messages)
        app.router.add_get("/api/public/v1/servers/s1", forbidden)
        app.router.add_post("/api/public/v1/interactions/tok/messages", follow_up)
        async with TestServer(app) as server:
            async with nocki.Client(str(server.make_url("")), "nocki_bot_x") as client:
                sent = await client.send_message("c1", "hi")
                self.assertEqual(sent["content"], "hi")
                self.assertEqual(calls["n"], 2, "retried after the 429")
                self.assertEqual(seen_auth[0], "Bot nocki_bot_x")
                with self.assertRaises(nocki.APIError) as caught:
                    await client.server("s1")
                self.assertEqual((caught.exception.status, caught.exception.code), (403, "missing_access"))
                await client.follow_up("tok", "later")
                self.assertIsNone(seen_auth[-1], "follow-ups are sent without the bot token")


class GatewayTest(unittest.IsolatedAsyncioTestCase):
    async def test_ready_event_resume_and_fatal_close(self):
        sessions: list[dict] = []

        async def gateway(request: web.Request):
            ws = web.WebSocketResponse()
            await ws.prepare(request)
            await ws.send_json({"op": 10, "d": {"heartbeat_interval": 60000}})
            first = await ws.receive_json()
            sessions.append(first)
            if len(sessions) == 1:
                await ws.send_json({"op": 0, "t": "READY", "s": "1-0", "d": {"session_id": "sess"}})
                await ws.send_json({"op": 0, "t": "MESSAGE_CREATE", "s": "2-0", "d": {"content": "hi"}})
                await ws.send_json({"op": 7, "d": None})  # RECONNECT
            else:
                await ws.close(code=4004, message=b"token")
            return ws

        app = web.Application()
        app.router.add_get("/api/public/v1/gateway", gateway)
        events: list[nocki.Event] = []
        async with TestServer(app) as server:
            gw = nocki.Gateway(str(server.make_url("")), "tok", intents=nocki.INTENT_SERVER_MESSAGES, shards=2, only_shards=[1])
            gw.on_event(events.append)
            with self.assertRaises(nocki.FatalClose) as caught:
                await asyncio.wait_for(gw.run(), timeout=10)
        self.assertEqual(caught.exception.code, 4004)
        self.assertEqual(sessions[0], {"op": 2, "d": {"token": "tok", "intents": 1 << 9, "shard": [1, 2]}})
        self.assertEqual(sessions[1], {"op": 6, "d": {"token": "tok", "session_id": "sess", "seq": "2-0"}}, "resumed the session")
        self.assertEqual([e.name for e in events], ["READY", "MESSAGE_CREATE"])
        self.assertEqual(events[1].data, {"content": "hi"})

    def test_shard_for_matches_server(self):
        # Same numbers as Nocki and the Go and TypeScript SDKs.
        self.assertEqual(nocki.shard_for("2593601e-14fe-4c73-823d-ed0be8321641", 2), 1)
        self.assertEqual(nocki.shard_for("c95f957c-943c-466c-acb4-810fe8270bd7", 2), 0)


if __name__ == "__main__":
    unittest.main()
