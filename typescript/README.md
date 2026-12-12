# Nocki SDK for TypeScript (`@nocki/sdk`)

Official, typed client for the Nocki bot API on Node 22+: REST, Ed25519
signature checks, an interactions server and a sharded gateway with RESUME.
No runtime dependencies.

```sh
npm install @nocki/sdk
```

```ts
import { createServer } from "node:http";
import { Client, InteractionServer, text } from "@nocki/sdk";

const client = new Client({ baseUrl: "https://nocki.example", token: process.env.NOCKI_BOT_TOKEN! });
await client.setGlobalCommands(appId, [{ name: "ping", description: "Replies with pong" }]);

const server = new InteractionServer(process.env.NOCKI_PUBLIC_KEY!).command("ping", () => text("pong"));
createServer(server.listener()).listen(8788);
```

- `Client`: servers, channels, messages (with components), commands,
  `followUp`/`editOriginal`, `gatewayBot`. Retries a 429 after `retry_after`;
  errors are thrown as `ApiError`.
- `InteractionServer`: `command`, `autocomplete`, `component(prefix)`,
  `modal(prefix)`; `handle(body, headers)` works with any framework and
  `listener()` with `http.createServer`.
- `Gateway`: `run()`/`stop()`, `intents`, `shards`, `onlyShards`; `shardFor`
  computes a server's shard the same way Nocki does.

Example: [`examples/dice.ts`](examples/dice.ts) (`npm run example`).
Documentation: `/applications/docs` on your Nocki.

Tests: `npm test`. License: MIT.
