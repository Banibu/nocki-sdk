// Client for the REST routes under /api/public/v1.
import type { Channel, Command, Message, MessageData, Server } from "./types.js";

export interface ClientOptions {
  /** Your Nocki address, without a trailing slash: "https://nocki.example". */
  baseUrl: string;
  /** Bot token ("nocki_bot_…"). */
  token: string;
  /** How many times to retry a 429, waiting retry_after. Default: 3. */
  maxRetries?: number;
  /** The X-RateLimit-* headers of each response. */
  onRateLimit?: (limit: RateLimit) => void;
  fetch?: typeof fetch;
}

export interface RateLimit {
  limit: number;
  remaining: number;
  resetAfter: number;
  bucket: string;
}

/** An API refusal: status, error code and message. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** On a 429: how many seconds to wait. */
    readonly retryAfter = 0,
    /** On a 429: whether it was the bot-wide limit. */
    readonly global = false,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export interface GatewayInfo {
  url: string;
  shards: number;
  max_servers_per_shard: number;
  heartbeat_interval: number;
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

export class Client {
  readonly baseUrl: string;
  private readonly token: string;
  private readonly maxRetries: number;
  private readonly onRateLimit?: (limit: RateLimit) => void;
  private readonly fetchImpl: typeof fetch;

  constructor(options: ClientOptions) {
    this.baseUrl = options.baseUrl.replace(/\/+$/, "");
    this.token = options.token;
    this.maxRetries = options.maxRetries ?? 3;
    this.onRateLimit = options.onRateLimit;
    this.fetchImpl = options.fetch ?? fetch;
  }

  /** `auth` is false on follow-up routes, which authenticate with the interaction token. */
  private async request<T>(method: string, path: string, body?: unknown, auth = true): Promise<T> {
    for (let attempt = 0; ; attempt++) {
      const headers: Record<string, string> = { "User-Agent": "nocki-sdk-typescript/1" };
      if (body !== undefined) headers["Content-Type"] = "application/json";
      if (auth) headers.Authorization = `Bot ${this.token}`;
      const res = await this.fetchImpl(this.baseUrl + path, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      if (this.onRateLimit && res.headers.get("X-RateLimit-Bucket")) {
        this.onRateLimit({
          limit: Number(res.headers.get("X-RateLimit-Limit") ?? 0),
          remaining: Number(res.headers.get("X-RateLimit-Remaining") ?? 0),
          resetAfter: Number(res.headers.get("X-RateLimit-Reset-After") ?? 0),
          bucket: res.headers.get("X-RateLimit-Bucket") ?? "",
        });
      }
      const text = await res.text();
      if (res.ok) return (text ? JSON.parse(text) : undefined) as T;

      let payload: { error?: { code?: string; message?: string }; retry_after?: number; global?: boolean } = {};
      try {
        payload = JSON.parse(text);
      } catch {
        /* body is not JSON */
      }
      const error = new ApiError(
        res.status,
        payload.error?.code ?? "unknown",
        payload.error?.message ?? `erro ${res.status}`,
        payload.retry_after ?? 0,
        payload.global ?? false,
      );
      if (res.status === 429 && attempt < this.maxRetries) {
        await sleep(Math.max(error.retryAfter, 0.05) * 1000);
        continue;
      }
      throw error;
    }
  }

  server(serverId: string): Promise<Server> {
    return this.request("GET", `/api/public/v1/servers/${encodeURIComponent(serverId)}`);
  }

  async channels(serverId: string): Promise<Channel[]> {
    const out = await this.request<{ channels: Channel[] }>("GET", `/api/public/v1/servers/${encodeURIComponent(serverId)}/channels`);
    return out.channels;
  }

  /** Posts in the channel as the bot. */
  sendMessage(channelId: string, data: MessageData): Promise<Message> {
    return this.request("POST", `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages`, data);
  }

  /** Replaces the text and/or components of one of the bot's messages. */
  async editMessage(channelId: string, messageId: string, data: MessageData): Promise<void> {
    await this.request("PATCH", `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages/${encodeURIComponent(messageId)}`, data);
  }

  async globalCommands(appId: string): Promise<Command[]> {
    const out = await this.request<{ commands: Command[] }>("GET", `/api/public/v1/applications/${encodeURIComponent(appId)}/commands`);
    return out.commands;
  }

  /** Replaces the global commands with the full list (idempotent: call it on startup). */
  async setGlobalCommands(appId: string, commands: Command[]): Promise<Command[]> {
    const out = await this.request<{ commands: Command[] }>(
      "PUT",
      `/api/public/v1/applications/${encodeURIComponent(appId)}/commands`,
      commands.map(withOptions),
    );
    return out.commands;
  }

  /** Commands for one server only (handy for testing before going global). */
  async setServerCommands(appId: string, serverId: string, commands: Command[]): Promise<Command[]> {
    const out = await this.request<{ commands: Command[] }>(
      "PUT",
      `/api/public/v1/applications/${encodeURIComponent(appId)}/servers/${encodeURIComponent(serverId)}/commands`,
      commands.map(withOptions),
    );
    return out.commands;
  }

  /** Continues an interaction (up to 15 min). After a deferral, the first one is the answer. */
  async followUp(interactionToken: string, data: MessageData): Promise<void> {
    await this.request("POST", `/api/public/v1/interactions/${encodeURIComponent(interactionToken)}/messages`, data, false);
  }

  /** Edits the public response (on a click, the button's message). */
  async editOriginal(interactionToken: string, data: MessageData): Promise<void> {
    await this.request("PATCH", `/api/public/v1/interactions/${encodeURIComponent(interactionToken)}/messages/original`, data, false);
  }

  /** How many gateway shards to use. */
  gatewayBot(): Promise<GatewayInfo> {
    return this.request("GET", "/api/public/v1/gateway/bot");
  }
}

const withOptions = (command: Command): Command => ({ ...command, options: command.options ?? [] });
