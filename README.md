# Nocki SDKs

Official SDKs for building Nocki bots. Every SDK has the same three pieces:

- a REST **client** for `/api/public/v1` that waits out 429s (`retry_after`);
- an **interaction server** that verifies the Ed25519 signature and routes
  slash commands, button clicks, select menus, forms (modals) and autocomplete;
- a sharded **gateway** for server events, with heartbeat, RESUME and reconnect.

| Language | Install | Folder |
| --- | --- | --- |
| Go 1.22+ | `go get github.com/Banibu/nocki-sdk/go` | [`go`](go) |
| TypeScript / JavaScript (Node 22+) | `npm install @nocki/sdk` | [`typescript`](typescript) |
| Python 3.10+ | `pip install nocki` | [`python`](python) |
| Java 17+ | `br.com.nocki:nocki-sdk` (Maven Central) | [`java`](java) |

Each folder has a README with a quick start and a complete example bot.
Full API documentation: `/applications/docs` on your Nocki.

## Running the tests

```sh
cd go && go test ./...
cd typescript && npm ci && npm test
cd python && python -m unittest discover -s tests
cd java && mvn test
```

License: MIT.
