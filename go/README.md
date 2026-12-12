# Nocki SDK for Go

Official client for the Nocki bot API: typed REST, Ed25519 signature checks,
an interactions server and a sharded gateway with RESUME.

```sh
go get github.com/Banibu/nocki-sdk/go
```

```go
client := nocki.NewClient("https://nocki.example", os.Getenv("NOCKI_BOT_TOKEN"))

// The full command list, every time the bot starts (idempotent).
client.SetGlobalCommands(ctx, appID, []nocki.Command{{Name: "ping", Description: "Replies with pong"}})

key, _ := nocki.ParsePublicKey(os.Getenv("NOCKI_PUBLIC_KEY"))
server := nocki.NewInteractionServer(key)
server.Command("ping", func(ctx context.Context, in *nocki.Interaction) nocki.Response {
	return nocki.Text("pong")
})
http.Handle("/interactions", server)
log.Fatal(http.ListenAndServe(":8787", nil))
```

- `Client`: servers, channels, messages (with components), global and
  per-server commands, interaction follow-ups and `GatewayBot`. Retries a 429
  after `retry_after` (`MaxRetries`); errors come back as `*APIError`.
- `InteractionServer`: checks the signature (401 when wrong), answers PING and
  routes to `Command`, `Autocomplete`, `Component(prefix)` and `Modal(prefix)`.
  Responses: `Text`, `Ephemeral`, `Reply`, `Defer`, `DeferUpdate`, `Update`,
  `ShowModal`, `Suggest`.
- `Gateway`: one connection per shard (`Shards` 0 asks the server;
  `OnlyShards` splits a bot across processes), heartbeat, RESUME and
  reconnect with growing backoff. Fatal closes (token, shard, intents) stop
  with `ErrFatalClose`.

A complete example is in [`cmd/examplebot`](cmd/examplebot) (`/weather` with
autocomplete and deferral, `/poll` with buttons and a modal, optional gateway).
Documentation: `/applications/docs` on your Nocki.

Tests: `go test ./...`. License: MIT.
