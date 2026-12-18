// Client for the REST routes under /api/public/v1.
import type { Channel, ChannelType, Command, Member, Message, MessageData, Role, Server } from "./types.js";

/** Default Nocki API origin used when no custom baseUrl is provided. */
export const DEFAULT_BASE_URL = "https://api.nocki.com.br";

/** Resolves baseUrl from argument, NOCKI_API env var (when present), or DEFAULT_BASE_URL. */
export function resolveBaseUrl(baseUrl?: string): string {
  const envUrl = typeof process !== "undefined" ? process.env?.NOCKI_API : undefined;
  return (baseUrl || envUrl || DEFAULT_BASE_URL).replace(/\/+$/, "");
}

export interface ClientOptions {
  /** Optional Nocki API base URL. Defaults to https://api.nocki.com.br. */
  baseUrl?: string;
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

  constructor(options: ClientOptions | string) {
    const opts = typeof options === "string" ? { token: options } : options;
    this.baseUrl = resolveBaseUrl(opts.baseUrl);
    this.token = opts.token;
    this.maxRetries = opts.maxRetries ?? 3;
    this.onRateLimit = opts.onRateLimit;
    this.fetchImpl = opts.fetch ?? fetch;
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
        payload.error?.message ?? `error ${res.status}`,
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

  /** Creates a text or voice channel in the server (requires ChannelCreate). */
  createChannel(serverId: string, name: string, type: ChannelType = "text"): Promise<Channel> {
    return this.request("POST", `/api/public/v1/servers/${encodeURIComponent(serverId)}/channels`, { name, type });
  }

  /** Lists server members and their assigned role IDs (limit 1..200, default 50). */
  async members(serverId: string, limit?: number): Promise<Member[]> {
    const query = limit ? `?limit=${encodeURIComponent(String(limit))}` : "";
    const out = await this.request<{ members: Member[] }>("GET", `/api/public/v1/servers/${encodeURIComponent(serverId)}/members${query}`);
    return out.members;
  }

  /** Lists the roles defined in a server, ordered by position descending. */
  async roles(serverId: string): Promise<Role[]> {
    const out = await this.request<{ roles: Role[] }>("GET", `/api/public/v1/servers/${encodeURIComponent(serverId)}/roles`);
    return out.roles;
  }

  /** Assigns a role to a server member (requires RoleManage). */
  async addMemberRole(serverId: string, userId: string, roleId: string): Promise<void> {
    await this.request(
      "PUT",
      `/api/public/v1/servers/${encodeURIComponent(serverId)}/members/${encodeURIComponent(userId)}/roles/${encodeURIComponent(roleId)}`,
    );
  }

  /** Removes a role from a server member (requires RoleManage). */
  async removeMemberRole(serverId: string, userId: string, roleId: string): Promise<void> {
    await this.request(
      "DELETE",
      `/api/public/v1/servers/${encodeURIComponent(serverId)}/members/${encodeURIComponent(userId)}/roles/${encodeURIComponent(roleId)}`,
    );
  }

  /** Reads recent messages in a text channel (limit 1..100, default 25, requires ChannelRead). */
  async messages(channelId: string, limit?: number): Promise<Message[]> {
    const query = limit ? `?limit=${encodeURIComponent(String(limit))}` : "";
    const out = await this.request<{ messages: Message[] }>("GET", `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages${query}`);
    return out.messages;
  }

  /** Posts in the channel as the bot. */
  sendMessage(channelId: string, data: MessageData): Promise<Message> {
    return this.request("POST", `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages`, data);
  }

  /** Replaces the text and/or components of one of the bot's messages. */
  async editMessage(channelId: string, messageId: string, data: MessageData): Promise<void> {
    await this.request("PATCH", `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages/${encodeURIComponent(messageId)}`, data);
  }

  /** Deletes a message (bot's own messages, or any message with MessageManage). */
  async deleteMessage(channelId: string, messageId: string): Promise<void> {
    await this.request("DELETE", `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages/${encodeURIComponent(messageId)}`);
  }

  /** Adds an emoji reaction to a message as the bot. */
  async addReaction(channelId: string, messageId: string, emoji: string): Promise<void> {
    await this.request(
      "PUT",
      `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages/${encodeURIComponent(messageId)}/reactions/${encodeURIComponent(emoji)}`,
    );
  }

  /** Removes the bot's emoji reaction from a message. */
  async removeReaction(channelId: string, messageId: string, emoji: string): Promise<void> {
    await this.request(
      "DELETE",
      `/api/public/v1/channels/${encodeURIComponent(channelId)}/messages/${encodeURIComponent(messageId)}/reactions/${encodeURIComponent(emoji)}`,
    );
  }

  /** Pins a message in the channel (requires MessageManage). */
  async pinMessage(channelId: string, messageId: string): Promise<void> {
    await this.request("PUT", `/api/public/v1/channels/${encodeURIComponent(channelId)}/pins/${encodeURIComponent(messageId)}`);
  }

  /** Unpins a message in the channel (requires MessageManage). */
  async unpinMessage(channelId: string, messageId: string): Promise<void> {
    await this.request("DELETE", `/api/public/v1/channels/${encodeURIComponent(channelId)}/pins/${encodeURIComponent(messageId)}`);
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
