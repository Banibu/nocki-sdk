"""Official Nocki SDK for bots.

Three pieces, used together or on their own:

- ``Client``: the REST routes under ``/api/public/v1`` (post, edit, register
  commands, continue an interaction), honoring rate limits.
- ``InteractionServer``: your interactions URL. Checks the Ed25519 signature,
  answers PING and routes each command, click, modal or autocomplete to the
  right handler.
- ``Gateway``: the event WebSocket, with shards, heartbeat and RESUME.

Full documentation: ``<your Nocki>/applications/docs``.
"""

from .client import APIError, Client, RateLimit
from .gateway import (
    INTENT_MESSAGE_CONTENT,
    INTENT_SERVER_MEMBERS,
    INTENT_SERVER_MESSAGES,
    INTENT_SERVER_REACTIONS,
    INTENT_SERVERS,
    Event,
    FatalClose,
    Gateway,
    shard_for,
)
from .server import MAX_TIMESTAMP_AGE, InteractionServer, parse_public_key, verify
from .types import *  # noqa: F401,F403  (builders and constants)
from .types import Interaction, Response

__version__ = "0.2.0"

__all__ = [
    "APIError",
    "Client",
    "RateLimit",
    "Event",
    "FatalClose",
    "Gateway",
    "shard_for",
    "INTENT_SERVERS",
    "INTENT_SERVER_MEMBERS",
    "INTENT_SERVER_MESSAGES",
    "INTENT_SERVER_REACTIONS",
    "INTENT_MESSAGE_CONTENT",
    "InteractionServer",
    "MAX_TIMESTAMP_AGE",
    "parse_public_key",
    "verify",
    "Interaction",
    "Response",
    "Permissions",
    "CommandBuilder",
    "MessageBuilder",
    "ModalBuilder",
]
