// Example bot in TypeScript, built only with the SDK (@nocki/sdk). It exists to
// exercise the public API; it is not a Nocki bot.
//
//   /dice [sides] — rolls a die and answers in the channel, with a "Roll again"
//   button that updates the same message.
//
// Usage (the portal shows all three keys):
//
//   NOCKI_API=http://localhost:8080 NOCKI_APP_ID=… NOCKI_BOT_TOKEN=nocki_bot_… NOCKI_PUBLIC_KEY=… npm run example
//
// and set http://localhost:8788/interactions as the interactions URL.
import { createServer } from "node:http";
import { button, ButtonStyle, Client, ephemeral, InteractionServer, reply, row, update } from "../src/index.js";

const api = process.env.NOCKI_API ?? "http://localhost:8080";
const appId = process.env.NOCKI_APP_ID ?? "";
const token = process.env.NOCKI_BOT_TOKEN ?? "";
const publicKey = process.env.NOCKI_PUBLIC_KEY ?? "";
if (!appId || !token || !publicKey) {
  console.error("set NOCKI_APP_ID, NOCKI_BOT_TOKEN and NOCKI_PUBLIC_KEY (the portal shows all three)");
  process.exit(1);
}

const client = new Client({ baseUrl: api, token });

// The full list, every time the bot starts: the same list changes nothing.
await client.setGlobalCommands(appId, [
  {
    name: "dice",
    description: "Rolls a die (TypeScript SDK example)",
    options: [{ name: "sides", description: "How many sides (default 6)", type: "integer" }],
  },
]);
console.log("commands registered: /dice");

const roll = (sides: number) => {
  const value = 1 + Math.floor(Math.random() * sides);
  return {
    content: `🎲 ${sides}-sided die: **${value}**`,
    components: [row(button(ButtonStyle.Secondary, "Roll again", `dice:${sides}`))],
  };
};

const server = new InteractionServer(publicKey)
  .command("dice", (interaction) => {
    const sides = interaction.int("sides") ?? 6;
    if (sides < 2 || sides > 1000) return ephemeral("Pick between 2 and 1000 sides.");
    return reply(roll(sides));
  })
  // The click updates the same message with a new number.
  .component("dice:", (interaction) => update(roll(Number(interaction.customId.slice(5)) || 6)));

const port = Number(process.env.EXAMPLE_PORT ?? 8788);
const listener = server.listener();
createServer((req, res) => {
  if (req.url === "/interactions") listener(req, res);
  else res.writeHead(404).end();
}).listen(port, () => console.log(`example bot (TypeScript) listening on :${port}/interactions`));
