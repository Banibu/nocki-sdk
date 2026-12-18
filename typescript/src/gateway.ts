// The event gateway: one connection per shard, with heartbeat and RESUME.
import { Client, resolveBaseUrl } from "./client.js";
import type { Message } from "./types.js";

export const Intents = {
  Servers: 1 << 0,
  /** Privileged: enable it in the portal. */
  ServerMembers: 1 << 1,
  ServerMessages: 1 << 9,
  ServerReactions: 1 << 10,
  /** Privileged: enable it in the portal. */
  MessageContent: 1 << 15,
} as const;

/** A server's shard: 32-bit FNV-1a of the id, modulo the shard count. */
export function shardFor(serverId: string, shards: number): number {
  if (shards <= 1) return 0;
  let hash = 0x811c9dc5;
  for (const byte of new TextEncoder().encode(serverId)) {
    hash ^= byte;
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return hash % shards;
}

export interface GatewayEvent {
  shard: number;
  /** MESSAGE_CREATE, MESSAGE_REACTION_ADD, SERVER_MEMBER_ADD, READY… */
  name: string;
  /** Sequence (stream id): what RESUME uses. */
  seq: string;
  data: unknown;
}

/** Decodes MESSAGE_CREATE and MESSAGE_UPDATE. */
export const asMessage = (event: GatewayEvent) => event.data as Message & { server_id: string; channel_id: string };

/** A close that retrying cannot fix (invalid token, shard or intents). */
export class FatalCloseError extends Error {
  constructor(
    readonly code: number,
    reason: string,
  ) {
    super(`nocki: gateway closed with ${code}: ${reason}`);
    this.name = "FatalCloseError";
  }
}

const FATAL = new Set([4004, 4010, 4011, 4013, 4014]);

// The minimum WebSocket surface the gateway uses: Node 22's global and the
// `ws` package both fit.
interface SocketLike {
  send(data: string): void;
  close(code?: number): void;
  addEventListener(type: string, listener: (event: any) => void): void;
}
type SocketFactory = new (url: string) => SocketLike;

export interface GatewayOptions {
  /** Optional Nocki API base URL. Defaults to https://api.nocki.com.br. */
  baseUrl?: string;
  token: string;
  intents: number;
  /** 0 or absent: asks GET /gateway/bot. */
  shards?: number;
  /** Only these shards (to split the bot across processes). */
  onlyShards?: number[];
  onEvent: (event: GatewayEvent) => void;
  log?: (message: string) => void;
  /** Another WebSocket implementation (default: Node 22's global). */
  WebSocket?: SocketFactory;
}

export class Gateway {
  private stopped = false;
  private sockets = new Set<SocketLike>();

  constructor(private readonly options: GatewayOptions) {}

  /** Opens the shards. Resolves when stop() is called; rejects on a fatal error. */
  async run(): Promise<void> {
    let shards = this.options.shards ?? 0;
    if (shards <= 0) {
      const info = await new Client({ baseUrl: this.options.baseUrl, token: this.options.token }).gatewayBot();
      shards = info.shards;
    }
    const list = this.options.onlyShards ?? Array.from({ length: shards }, (_, index) => index);
    await Promise.all(list.map((shard) => this.runShard(shard, shards)));
  }

  stop(): void {
    this.stopped = true;
    for (const socket of this.sockets) socket.close(1000);
  }

  private url(): string {
    return resolveBaseUrl(this.options.baseUrl).replace(/^http/, "ws") + "/api/public/v1/gateway";
  }

  private log(message: string) {
    (this.options.log ?? console.log)(message);
  }

  private async runShard(shard: number, shards: number): Promise<void> {
    const state = { sessionId: "", seq: "" };
    let backoff = 1000;
    while (!this.stopped) {
      const outcome = await this.session(shard, shards, state);
      if (outcome.fatal) {
        this.stop();
        throw outcome.fatal;
      }
      if (this.stopped) return;
      if (outcome.ready) backoff = 1000;
      this.log(`nocki: shard ${shard} dropped; reconnecting in ${backoff} ms`);
      await new Promise((resolve) => setTimeout(resolve, backoff));
      backoff = Math.min(backoff * 2, 30_000);
    }
  }

  private session(shard: number, shards: number, state: { sessionId: string; seq: string }) {
    return new Promise<{ ready: boolean; fatal?: FatalCloseError }>((resolve) => {
      const Factory = this.options.WebSocket ?? (globalThis.WebSocket as unknown as SocketFactory);
      const socket = new Factory(this.url());
      this.sockets.add(socket);
      let ready = false;
      let heartbeat: ReturnType<typeof setInterval> | undefined;
      const send = (payload: unknown) => {
        try {
          socket.send(JSON.stringify(payload));
        } catch {
          /* closed: the close handler settles it */
        }
      };

      socket.addEventListener("message", (event: { data: unknown }) => {
        const frame = JSON.parse(String(event.data)) as { op: number; d: any; s?: string | null; t?: string | null };
        switch (frame.op) {
          case 10: {
            const interval = frame.d?.heartbeat_interval ?? 41_250;
            heartbeat = setInterval(() => send({ op: 1, d: state.seq }), interval);
            if (state.sessionId && state.seq) {
              send({ op: 6, d: { token: this.options.token, session_id: state.sessionId, seq: state.seq } });
            } else {
              send({ op: 2, d: { token: this.options.token, intents: this.options.intents, shard: [shard, shards] } });
            }
            break;
          }
          case 0: {
            if (frame.s) state.seq = frame.s;
            const name = frame.t ?? "";
            if (name === "READY") {
              state.sessionId = frame.d?.session_id ?? "";
              ready = true;
            }
            if (name === "RESUMED") ready = true;
            this.options.onEvent({ shard, name, seq: state.seq, data: frame.d });
            break;
          }
          case 7:
            socket.close(4000);
            break;
          case 9:
            state.sessionId = "";
            state.seq = "";
            socket.close(4000);
            break;
        }
      });
      socket.addEventListener("close", (event: { code: number; reason: string }) => {
        if (heartbeat) clearInterval(heartbeat);
        this.sockets.delete(socket);
        resolve({ ready, fatal: FATAL.has(event.code) ? new FatalCloseError(event.code, event.reason) : undefined });
      });
      socket.addEventListener("error", () => {
        /* the close event follows right after */
      });
    });
  }
}
