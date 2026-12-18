// Example bot in TypeScript, built only with the SDK (@nocki/sdk).
//
// Commands demonstrated:
//   - /ping             — quick health check with ephemeral option
//   - /dice [sides]     — rolls a die with a "Roll again" button (updates in place)
//   - /feedback         — opens a modal form and replies privately with the submitted text
//   - Gateway (optional): set NOCKI_GATEWAY=1 to log MESSAGE_CREATE events
//
// Usage (all keys are shown in the Nocki Developer Portal):
//
//   NOCKI_APP_ID=... NOCKI_BOT_TOKEN=nocki_bot_... NOCKI_PUBLIC_KEY=... npm run example
//
// By default it targets https://api.nocki.com.br. Set NOCKI_API=http://localhost:8080
// for local development, and set http://<host>:8788/interactions as the Interactions URL.
import { createServer } from "node:http";
import {
  button,
  ButtonStyle,
  Client,
  ephemeral,
  Gateway,
  InputStyle,
  Intents,
  InteractionServer,
  reply,
  row,
  showModal,
  textInput,
  update,
} from "../src/index.js";

const api = process.env.NOCKI_API ?? process.env.NOCKI_URL ?? "https://api.nocki.com.br";
const appId = process.env.NOCKI_APP_ID ?? "";
const token = process.env.NOCKI_BOT_TOKEN ?? "";
const publicKey = process.env.NOCKI_PUBLIC_KEY ?? "";
if (!appId || !token || !publicKey) {
  console.error("set NOCKI_APP_ID, NOCKI_BOT_TOKEN and NOCKI_PUBLIC_KEY (shown in the Developer Portal)");
  process.exit(1);
}

const client = new Client({ baseUrl: api, token });

// Register the full command list on startup (idempotent).
await client.setGlobalCommands(appId, [
  {
    name: "ping",
    description: "Checks if the bot is responding",
    options: [{ name: "private", description: "Only you see the reply", type: "boolean" }],
  },
  {
    name: "dice",
    description: "Rolls a die (TypeScript SDK example)",
    options: [{ name: "sides", description: "How many sides (default 6)", type: "integer" }],
  },
  {
    name: "feedback",
    description: "Opens a modal form to submit feedback",
  },
]);
console.log(`commands registered against ${api}: /ping, /dice, /feedback`);

const roll = (sides: number) => {
  const value = 1 + Math.floor(Math.random() * sides);
  return {
    content: `🎲 ${sides}-sided die: **${value}**`,
    components: [row(button(ButtonStyle.Secondary, "Roll again", `dice:${sides}`))],
  };
};

const server = new InteractionServer(publicKey)
  .command("ping", (interaction) => {
    const text = "Pong! Bot is online.";
    return interaction.bool("private") ? ephemeral(text) : reply({ content: text });
  })
  .command("dice", (interaction) => {
    const sides = interaction.int("sides") ?? 6;
    if (sides < 2 || sides > 1000) return ephemeral("Pick between 2 and 1000 sides.");
    return reply(roll(sides));
  })
  .command("feedback", () =>
    showModal({
      custom_id: "feedback:submit",
      title: "Send feedback",
      components: [row(textInput("message", "Your message", InputStyle.Paragraph, { max_length: 300 }))],
    }),
  )
  // Clicking "Roll again" updates the same message with a new roll.
  .component("dice:", (interaction) => update(roll(Number(interaction.customId.slice(5)) || 6)))
  .modal("feedback:", (interaction) =>
    ephemeral(`Thanks for your feedback! Received: ${interaction.modalValue("message")}`),
  );

if (process.env.NOCKI_GATEWAY === "1") {
  const gateway = new Gateway({
    baseUrl: api,
    token,
    intents: Intents.ServerMessages,
    onEvent: (event) => console.log(`[shard ${event.shard}] ${event.name}`),
  });
  void gateway.run();
}

const port = Number(process.env.EXAMPLE_PORT ?? 8788);
const listener = server.listener();
createServer((req, res) => {
  if (req.url === "/interactions") listener(req, res);
  else res.writeHead(404).end();
}).listen(port, () => console.log(`example bot (TypeScript) listening on :${port}/interactions`));
