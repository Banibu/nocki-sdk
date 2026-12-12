# Nocki SDK for Python

Official client for the Nocki bot API: typed REST, Ed25519 signature checks,
an interactions server and a sharded gateway with RESUME. Built on asyncio.

```sh
pip install nocki
```

Python 3.10+. Dependencies: `aiohttp` and `cryptography`.

## Quick start

```python
import os
from aiohttp import web
import nocki

server = nocki.InteractionServer(os.environ["NOCKI_PUBLIC_KEY"])

@server.command("ping")
async def ping(interaction: nocki.Interaction):
    return nocki.text("pong")

async def register(_app):
    async with nocki.Client(os.environ["NOCKI_URL"], os.environ["NOCKI_BOT_TOKEN"]) as client:
        # The full list, every time the bot starts (idempotent).
        await client.set_global_commands(os.environ["NOCKI_APP_ID"], [nocki.command("ping", "Replies with pong")])

app = server.app("/interactions")
app.on_startup.append(register)
web.run_app(app, port=8787)
```

## What's inside

- `Client`: servers, channels, messages (with components), global and
  per-server commands, interaction follow-ups and `gateway_bot()`. Retries a 429
  after `retry_after` (`max_retries`); errors are raised as `APIError`.
- `InteractionServer`: checks the signature (401 when wrong), answers PING and
  routes to `command`, `autocomplete`, `component(prefix)` and `modal(prefix)`
  handlers (sync or async). Responses: `text`, `ephemeral`, `reply`, `defer`,
  `defer_update`, `update`, `show_modal`, `suggest`. Use `server.app()` with
  aiohttp, or `await server.handle(body, headers)` with any other framework.
- `Gateway`: one connection per shard (`shards=0` asks the server;
  `only_shards` splits a bot across processes), heartbeat, RESUME and
  reconnect with growing backoff. Fatal closes (token, shard, intents) raise
  `FatalClose`.

A complete example is in [`examples/weather.py`](examples/weather.py)
(`/weather` with autocomplete and deferral, a poll with buttons and a modal,
optional gateway). Documentation: `/applications/docs` on your Nocki.

Tests: `python -m unittest discover -s tests`.

License: MIT.
