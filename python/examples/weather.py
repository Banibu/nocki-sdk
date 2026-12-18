"""Example bot: /weather with autocomplete and deferral, /poll with buttons and a modal.

Environment:
    NOCKI_API         API base URL (default: https://api.nocki.com.br; also accepts NOCKI_URL)
    NOCKI_BOT_TOKEN   the bot token from the portal
    NOCKI_APP_ID      the application id
    NOCKI_PUBLIC_KEY  the application's public key (hex)
    NOCKI_GATEWAY=1   also print gateway events
    EXAMPLE_PORT      HTTP port for /interactions (default: 8787)

Run: python examples/weather.py  (then set http://<this machine>:8787/interactions
as the interactions URL in the portal).
"""

from __future__ import annotations

import asyncio
import os
import random
import sys

from aiohttp import web

import nocki

CITIES = ["Amsterdam", "Berlin", "Lisbon", "London", "Madrid", "New York", "Paris", "Recife", "São Paulo", "Tokyo"]

API_URL = os.environ.get("NOCKI_API") or os.environ.get("NOCKI_URL") or "https://api.nocki.com.br"
BOT_TOKEN = os.environ.get("NOCKI_BOT_TOKEN", "")
APP_ID = os.environ.get("NOCKI_APP_ID", "")
PUBLIC_KEY = os.environ.get("NOCKI_PUBLIC_KEY", "")

if not BOT_TOKEN or not APP_ID or not PUBLIC_KEY:
    sys.exit("set NOCKI_APP_ID, NOCKI_BOT_TOKEN and NOCKI_PUBLIC_KEY (shown in the Developer Portal)")

client = nocki.Client(API_URL, BOT_TOKEN)
server = nocki.InteractionServer(PUBLIC_KEY)

COMMANDS = [
    nocki.command("weather", "Weather in a city", [nocki.option("city", "Which city", required=True, autocomplete=True)]),
    nocki.command("poll", "Start a yes/no poll", [nocki.option("question", "What to ask", required=True)]),
]


@server.autocomplete("weather")
def suggest_cities(interaction: nocki.Interaction):
    _, typed = interaction.focused()
    matches = [city for city in CITIES if city.lower().startswith(typed.lower())]
    return nocki.suggest(*[(city, city) for city in matches])


@server.command("weather")
def weather(interaction: nocki.Interaction):
    city = interaction.string("city")

    async def later() -> None:
        await asyncio.sleep(1)  # a slow upstream call would go here
        await client.follow_up(interaction.token, f"Weather in {city}: {random.randint(12, 34)} °C")

    asyncio.get_running_loop().create_task(later())
    # Answer within 3 seconds; the real reply follows within 15 minutes.
    return nocki.defer()


@server.command("poll")
def poll(interaction: nocki.Interaction):
    question = interaction.string("question")
    return nocki.reply(nocki.message(
        f"**{question}**\nYes: 0 · No: 0",
        components=[nocki.row(
            nocki.button(nocki.BUTTON_SUCCESS, "Yes", "poll:yes"),
            nocki.button(nocki.BUTTON_DANGER, "No", "poll:no"),
            nocki.button(nocki.BUTTON_SECONDARY, "Comment", "poll:comment"),
        )],
    ))


@server.component("poll:comment")
def open_comment(_interaction: nocki.Interaction):
    return nocki.show_modal(
        "comment:poll",
        "Leave a comment",
        nocki.row(nocki.text_input("text", "Your comment", nocki.INPUT_PARAGRAPH, max_length=300)),
    )


@server.component("poll:")
def vote(interaction: nocki.Interaction):
    content = (interaction.message or {}).get("content", "")
    head, _, counts = content.rpartition("\n")
    yes, no = (int(part.split(": ")[1]) for part in counts.split(" · "))
    if interaction.custom_id == "poll:yes":
        yes += 1
    else:
        no += 1
    return nocki.update(nocki.message(f"{head}\nYes: {yes} · No: {no}"))


@server.modal("comment:")
def comment(interaction: nocki.Interaction):
    return nocki.ephemeral(f"Thanks! You wrote: {interaction.modal_value('text')}")


async def on_startup(_app: web.Application) -> None:
    await client.set_global_commands(APP_ID, COMMANDS)
    if os.environ.get("NOCKI_GATEWAY") == "1":
        gateway = nocki.Gateway(API_URL, BOT_TOKEN, intents=nocki.INTENT_SERVER_MESSAGES)
        gateway.on_event(lambda event: print(f"[shard {event.shard}] {event.name}"))
        asyncio.get_running_loop().create_task(gateway.run())


async def on_cleanup(_app: web.Application) -> None:
    await client.close()


app = server.app("/interactions")
app.on_startup.append(on_startup)
app.on_cleanup.append(on_cleanup)

if __name__ == "__main__":
    web.run_app(app, port=int(os.environ.get("EXAMPLE_PORT", "8787")))
