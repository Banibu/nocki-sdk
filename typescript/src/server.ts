// The interactions URL: checks the signature, answers PING and routes each
// command, click, form or autocomplete to the right handler.
import { createPublicKey, verify as cryptoVerify, type KeyObject } from "node:crypto";
import type { IncomingMessage, ServerResponse } from "node:http";
import { ephemeral, Interaction, InteractionType, ResponseType, suggest, type RawInteraction, type Response } from "./types.js";

/** Maximum age of a delivery: older ones are refused (against replay). */
export const MAX_TIMESTAMP_AGE_SECONDS = 5 * 60;

// DER prefix of an Ed25519 public key (SubjectPublicKeyInfo): Node reads the
// key in this form, and the portal shows only the 32 bytes in hex.
const ED25519_SPKI_PREFIX = Buffer.from("302a300506032b6570032100", "hex");

/** Reads the public key in hex, as the portal shows it. */
export function parsePublicKey(hex: string): KeyObject {
  const raw = Buffer.from(hex.trim(), "hex");
  if (raw.length !== 32) throw new Error("nocki: invalid public key (expected 64 hex characters)");
  return createPublicKey({ key: Buffer.concat([ED25519_SPKI_PREFIX, raw]), format: "der", type: "spki" });
}

/** Checks the Ed25519 signature over timestamp + body, and that the timestamp is recent. */
export function verify(publicKey: KeyObject | string, timestamp: string, body: string | Buffer, signature: string): boolean {
  const key = typeof publicKey === "string" ? parsePublicKey(publicKey) : publicKey;
  const seconds = Number(timestamp);
  if (!Number.isInteger(seconds)) return false;
  const age = Date.now() / 1000 - seconds;
  if (age > MAX_TIMESTAMP_AGE_SECONDS || age < -60) return false;
  if (!/^[0-9a-f]{128}$/i.test(signature)) return false;
  const message = Buffer.concat([Buffer.from(timestamp), typeof body === "string" ? Buffer.from(body) : body]);
  try {
    return cryptoVerify(null, message, key, Buffer.from(signature, "hex"));
  } catch {
    return false;
  }
}

/** Answers an interaction. It has 3 seconds: slow work uses deferReply() and client.followUp. */
export type Handler = (interaction: Interaction) => Response | Promise<Response>;

export class InteractionServer {
  private readonly key: KeyObject;
  private readonly commands = new Map<string, Handler>();
  private readonly suggestions = new Map<string, Handler>();
  private readonly components: [string, Handler][] = [];
  private readonly modals: [string, Handler][] = [];
  /** Answers what no handler took. Default: an ephemeral notice to the caller. */
  fallback?: Handler;

  constructor(publicKeyHex: string) {
    this.key = parsePublicKey(publicKeyHex);
  }

  /** A slash command, by name. */
  command(name: string, handler: Handler): this {
    this.commands.set(name, handler);
    return this;
  }

  /** Suggestions for a command's options (answer with suggest()). */
  autocomplete(command: string, handler: Handler): this {
    this.suggestions.set(command, handler);
    return this;
  }

  /** Clicks and selections whose custom_id starts with the prefix. */
  component(prefix: string, handler: Handler): this {
    this.components.push([prefix, handler]);
    return this;
  }

  /** Modal submissions whose custom_id starts with the prefix. */
  modal(prefix: string, handler: Handler): this {
    this.modals.push([prefix, handler]);
    return this;
  }

  /**
   * The core, without an HTTP server: takes the raw body and the headers and
   * returns the status and JSON. Works with any framework (Express, Fastify,
   * a serverless function).
   */
  async handle(body: string | Buffer, headers: Record<string, string | string[] | undefined>): Promise<{ status: number; body: string }> {
    const header = (name: string) => {
      const value = headers[name] ?? headers[name.toLowerCase()];
      return Array.isArray(value) ? value[0] : (value ?? "");
    };
    // The signature first, always: Nocki won't even save a URL that accepts
    // a wrong signature.
    if (!verify(this.key, header("x-signature-timestamp"), body, header("x-signature-ed25519"))) {
      return { status: 401, body: JSON.stringify({ error: "invalid signature" }) };
    }
    let raw: RawInteraction;
    try {
      raw = JSON.parse(typeof body === "string" ? body : body.toString("utf8"));
    } catch {
      return { status: 400, body: JSON.stringify({ error: "JSON inválido" }) };
    }
    const response = await this.dispatch(new Interaction(raw));
    return { status: 200, body: JSON.stringify(response) };
  }

  private async dispatch(interaction: Interaction): Promise<Response> {
    let handler: Handler | undefined;
    switch (interaction.type) {
      case InteractionType.Ping:
        return { type: ResponseType.Pong };
      case InteractionType.Command:
        handler = this.commands.get(interaction.data.name ?? "");
        break;
      case InteractionType.Autocomplete:
        handler = this.suggestions.get(interaction.data.name ?? "");
        if (!handler) return suggest();
        break;
      case InteractionType.Component:
        handler = this.components.find(([prefix]) => interaction.customId.startsWith(prefix))?.[1];
        break;
      case InteractionType.ModalSubmit:
        handler = this.modals.find(([prefix]) => interaction.customId.startsWith(prefix))?.[1];
        break;
    }
    handler ??= this.fallback;
    if (!handler) return ephemeral("This bot can't handle that.");
    return handler(interaction);
  }

  /** A listener for http.createServer (or Express's app.post). */
  listener() {
    return (req: IncomingMessage, res: ServerResponse) => {
      if (req.method !== "POST") {
        res.writeHead(405).end("use POST");
        return;
      }
      const chunks: Buffer[] = [];
      let size = 0;
      req.on("data", (chunk: Buffer) => {
        size += chunk.length;
        if (size > 1 << 20) req.destroy();
        else chunks.push(chunk);
      });
      req.on("end", () => {
        void this.handle(Buffer.concat(chunks), req.headers)
          .then((out) => res.writeHead(out.status, { "Content-Type": "application/json" }).end(out.body))
          .catch(() => res.writeHead(500).end());
      });
    };
  }
}
