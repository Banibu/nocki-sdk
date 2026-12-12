import { generateKeyPairSync, sign } from "node:crypto";
import { WebSocketServer, WebSocket as WsSocket } from "ws";
import { describe, expect, it } from "vitest";
import {
  ApiError,
  button,
  ButtonStyle,
  Client,
  ephemeral,
  FatalCloseError,
  Gateway,
  InteractionServer,
  Intents,
  row,
  shardFor,
  suggest,
  text,
  update,
  verify,
  type GatewayEvent,
} from "../src/index.js";

const { publicKey, privateKey } = generateKeyPairSync("ed25519");
const publicHex = publicKey.export({ format: "der", type: "spki" }).subarray(12).toString("hex");
const now = () => String(Math.floor(Date.now() / 1000));
const signed = (timestamp: string, body: string) => sign(null, Buffer.from(timestamp + body), privateKey).toString("hex");

describe("signature", () => {
  it("checks timestamp + body and refuses tampering and replay", () => {
    const body = '{"type":1}';
    const ts = now();
    expect(verify(publicHex, ts, body, signed(ts, body))).toBe(true);
    expect(verify(publicHex, ts, '{"type":2}', signed(ts, body))).toBe(false);
    const old = String(Math.floor(Date.now() / 1000) - 600);
    expect(verify(publicHex, old, body, signed(old, body))).toBe(false);
  });
});

describe("interaction server", () => {
  const server = new InteractionServer(publicHex)
    .command("weather", (interaction) =>
      interaction.bool("private") ? ephemeral("only you") : text(`Weather in ${interaction.string("city")}`),
    )
    .autocomplete("weather", (interaction) => suggest({ name: interaction.focused().value + "ife", value: "recife" }))
    .component("vote:", (interaction) => update({ content: `voted for ${interaction.customId.slice(5)}` }))
    .modal("new", (interaction) => text(`new: ${interaction.modalValue("text")}`));

  const call = async (body: string, good = true) => {
    const ts = now();
    const out = await server.handle(body, {
      "x-signature-timestamp": ts,
      "x-signature-ed25519": good ? signed(ts, body) : "0".repeat(128),
    });
    return { status: out.status, json: JSON.parse(out.body) };
  };

  it("PING and a wrong signature", async () => {
    expect((await call('{"type":1}')).json).toEqual({ type: 1 });
    expect((await call('{"type":1}', false)).status).toBe(401);
  });

  it("command, ephemeral, autocomplete, click and modal", async () => {
    expect((await call('{"type":2,"data":{"name":"weather","options":[{"name":"city","value":"Recife"}]}}')).json.data.content).toBe(
      "Weather in Recife",
    );
    expect(
      (await call('{"type":2,"data":{"name":"weather","options":[{"name":"city","value":"x"},{"name":"private","value":true}]}}')).json.data
        .ephemeral,
    ).toBe(true);
    const auto = await call('{"type":4,"data":{"name":"weather","options":[{"name":"city","value":"Rec","focused":true}]}}');
    expect(auto.json).toEqual({ type: 8, data: { choices: [{ name: "Recife", value: "recife" }] } });
    expect((await call('{"type":3,"data":{"custom_id":"vote:pizza"}}')).json).toEqual({ type: 7, data: { content: "voted for pizza" } });
    expect((await call('{"type":5,"data":{"custom_id":"new","components":[{"custom_id":"text","value":"Taco"}]}}')).json.data.content).toBe(
      "new: Taco",
    );
    expect((await call('{"type":2,"data":{"name":"other"}}')).json.data.ephemeral).toBe(true);
  });
});

describe("REST client", () => {
  it("authenticates, sends components, retries the 429 and throws ApiError", async () => {
    const calls: { url: string; init: RequestInit }[] = [];
    let limitedOnce = false;
    const fakeFetch = (async (url: string, init: RequestInit) => {
      calls.push({ url, init });
      const headers = { "Content-Type": "application/json", "X-RateLimit-Bucket": "bot_post_message", "X-RateLimit-Remaining": "4" };
      if (url.includes("/channels/limited/") && !limitedOnce) {
        limitedOnce = true;
        return new Response(JSON.stringify({ error: { code: "rate_limited", message: "slow down" }, retry_after: 0.02, global: false }), {
          status: 429,
          headers,
        });
      }
      if (url.includes("/servers/none")) {
        return new Response(JSON.stringify({ error: { code: "not_found", message: "server not found" } }), { status: 404, headers });
      }
      return new Response(JSON.stringify({ id: "1", content: "hi", author: { id: "b", username: "bot", display_name: null } }), {
        status: 201,
        headers,
      });
    }) as unknown as typeof fetch;
    const limits: number[] = [];
    const client = new Client({ baseUrl: "http://nocki.test/", token: "nocki_bot_x", fetch: fakeFetch, onRateLimit: (l) => limits.push(l.remaining) });

    const message = await client.sendMessage("general", { content: "hi", components: [row(button(ButtonStyle.Primary, "Yes", "yes"))] });
    expect(message.id).toBe("1");
    expect((calls[0].init.headers as Record<string, string>).Authorization).toBe("Bot nocki_bot_x");
    expect(String(calls[0].init.body)).toContain('"custom_id":"yes"');
    expect(limits).toEqual([4]);

    await client.sendMessage("limited", { content: "hi" });
    expect(calls.filter((call) => call.url.includes("/limited/"))).toHaveLength(2);

    await expect(client.server("none")).rejects.toMatchObject({ status: 404, code: "not_found" });
    await expect(client.server("none")).rejects.toBeInstanceOf(ApiError);

    // Follow-ups don't carry the bot token: they authenticate with the interaction's.
    await client.followUp("tok", { content: "done", components: [] });
    const last = calls.at(-1)!;
    expect((last.init.headers as Record<string, string>).Authorization).toBeUndefined();
    expect(String(last.init.body)).toContain('"components":[]');
  });
});

describe("gateway", () => {
  it("identifies with the shard, drops, resumes with the sequence", async () => {
    const wss = new WebSocketServer({ port: 0 });
    const port = (wss.address() as { port: number }).port;
    const first: unknown[] = [];
    let connections = 0;
    wss.on("connection", (socket) => {
      connections++;
      const n = connections;
      socket.send(JSON.stringify({ op: 10, d: { heartbeat_interval: 60_000 } }));
      socket.once("message", (raw) => {
        first.push(JSON.parse(String(raw)));
        if (n === 1) {
          socket.send(JSON.stringify({ op: 0, t: "READY", s: null, d: { session_id: "sess" } }));
          socket.send(JSON.stringify({ op: 0, t: "MESSAGE_CREATE", s: "10-0", d: { content: "one" } }));
          setTimeout(() => socket.close(1011), 50);
        } else {
          socket.send(JSON.stringify({ op: 0, t: "RESUMED", s: null, d: {} }));
          socket.send(JSON.stringify({ op: 0, t: "MESSAGE_CREATE", s: "11-0", d: { content: "two" } }));
        }
      });
    });

    const seen: string[] = [];
    const gateway = new Gateway({
      baseUrl: `http://127.0.0.1:${port}`,
      token: "nocki_bot_x",
      intents: Intents.ServerMessages,
      shards: 2,
      onlyShards: [1],
      log: () => {},
      WebSocket: WsSocket as never,
      onEvent: (event: GatewayEvent) => {
        if (event.name !== "MESSAGE_CREATE") return;
        seen.push((event.data as { content: string }).content);
        if (seen.length === 2) gateway.stop();
      },
    });
    await gateway.run();
    wss.close();

    expect(first[0]).toMatchObject({ op: 2, d: { shard: [1, 2], intents: Intents.ServerMessages } });
    expect(first[1]).toMatchObject({ op: 6, d: { session_id: "sess", seq: "10-0" } });
    expect(seen).toEqual(["one", "two"]);
  });

  it("stops with an error on a fatal close (intent not enabled)", async () => {
    const wss = new WebSocketServer({ port: 0 });
    const port = (wss.address() as { port: number }).port;
    wss.on("connection", (socket) => {
      socket.send(JSON.stringify({ op: 10, d: { heartbeat_interval: 60_000 } }));
      socket.once("message", () => socket.close(4014, "intents"));
    });
    const gateway = new Gateway({
      baseUrl: `http://127.0.0.1:${port}`,
      token: "x",
      intents: Intents.MessageContent,
      shards: 1,
      log: () => {},
      WebSocket: WsSocket as never,
      onEvent: () => {},
    });
    await expect(gateway.run()).rejects.toBeInstanceOf(FatalCloseError);
    wss.close();
  });

  it("computes the same shard as the server", () => {
    expect(shardFor("2593601e-14fe-4c73-823d-ed0be8321641", 2)).toBe(1);
    expect(shardFor("c95f957c-943c-466c-acb4-810fe8270bd7", 2)).toBe(0);
  });
});
