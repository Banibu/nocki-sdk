// examplebot is an example Nocki bot built only with the Go SDK. It exists to
// exercise the public API; it is not a Nocki bot and is not shipped in the
// server image.
//
// What it shows:
//
//   - /weather city: [private] — reply in the channel or only to the caller;
//     "slow" exercises deferral (Defer + FollowUp); city suggestions while
//     typing (autocomplete);
//   - /poll question: options: — one button per option, "Suggest option"
//     (modal) and "Close": every click updates the same message;
//   - gateway (EXAMPLEBOT_SHARDS=2 or auto): logs the MESSAGE_CREATE each
//     shard receives.
//
// Usage (the portal shows all three keys):
//
//	NOCKI_APP_ID=… NOCKI_BOT_TOKEN=nocki_bot_… NOCKI_PUBLIC_KEY=… go run ./cmd/examplebot
//
// Targets https://api.nocki.com.br by default (set NOCKI_API=http://localhost:8080 for local dev)
// and set http://<host>:8787/interactions as the interactions URL. Without
// NOCKI_PUBLIC_KEY, only the gateway runs.
package main

import (
	"context"
	"fmt"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	nocki "github.com/Banibu/nocki-sdk/go"
)

func main() {
	api := env("NOCKI_API", env("NOCKI_URL", "https://api.nocki.com.br"))
	appID, token := os.Getenv("NOCKI_APP_ID"), os.Getenv("NOCKI_BOT_TOKEN")
	if appID == "" || token == "" {
		log.Fatal("set NOCKI_APP_ID and NOCKI_BOT_TOKEN (the portal shows both)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client := nocki.NewClient(api, token)

	if shards := os.Getenv("EXAMPLEBOT_SHARDS"); shards != "" {
		intents := nocki.IntentServerMessages
		if os.Getenv("EXAMPLEBOT_CONTENT") == "1" {
			intents |= nocki.IntentMessageContent
		}
		count, _ := strconv.Atoi(shards) // "auto" becomes 0: asks /gateway/bot
		gateway := &nocki.Gateway{BaseURL: api, Token: token, Intents: intents, Shards: count,
			Handler: func(event nocki.Event) {
				switch event.Name {
				case "READY":
					log.Printf("[shard %d] READY", event.Shard)
				case "MESSAGE_CREATE":
					message, _ := event.Message()
					log.Printf("[shard %d] MESSAGE_CREATE server %s, from %s: %q", event.Shard, message.ServerID, message.Author.Username, message.Content)
				}
			}}
		go func() {
			if err := gateway.Run(ctx); err != nil {
				log.Printf("gateway stopped: %v", err)
			}
		}()
	}

	if os.Getenv("NOCKI_PUBLIC_KEY") == "" {
		<-ctx.Done() // gateway only
		return
	}
	publicKey, err := nocki.ParsePublicKey(os.Getenv("NOCKI_PUBLIC_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	// The full list, every time the bot starts: the same list changes nothing.
	if _, err := client.SetGlobalCommands(ctx, appID, []nocki.Command{
		{Name: "weather", Description: "Shows the weather in a city (made up: this is an example)", Options: []nocki.CommandOption{
			{Name: "city", Description: `Which city ("slow" exercises deferral)`, Type: nocki.OptionString, Required: true, Autocomplete: true},
			{Name: "private", Description: "Only you see the answer", Type: nocki.OptionBoolean},
		}},
		{Name: "poll", Description: "Starts a poll with buttons", Options: []nocki.CommandOption{
			{Name: "question", Description: "What to ask", Type: nocki.OptionString, Required: true},
			{Name: "options", Description: "Up to 4 options, comma-separated", Type: nocki.OptionString, Required: true},
		}},
	}); err != nil {
		log.Fatalf("register commands: %v", err)
	}
	log.Print("commands registered: /weather, /poll")

	server := nocki.NewInteractionServer(publicKey)
	server.Command("weather", func(ctx context.Context, in *nocki.Interaction) nocki.Response {
		city := in.String("city")
		if strings.EqualFold(strings.TrimSpace(city), "slow") {
			// Defer: the caller sees "<bot> is typing"; the answer arrives
			// through the interaction token, up to 15 minutes later.
			private := in.Bool("private")
			go func(token string) {
				time.Sleep(2 * time.Second)
				err := client.FollowUp(context.Background(), token, nocki.MessageData{
					Content: "Took a while, but here it is: " + forecast("Slowtown"), Ephemeral: private,
				})
				if err != nil {
					log.Printf("follow-up: %v", err)
				}
			}(in.Token)
			return nocki.Defer()
		}
		if in.Bool("private") {
			return nocki.Ephemeral(forecast(city))
		}
		return nocki.Text(forecast(city))
	})
	server.Autocomplete("weather", func(ctx context.Context, in *nocki.Interaction) nocki.Response {
		_, typed := in.Focused()
		return nocki.Suggest(suggestCities(typed)...)
	})
	registerPoll(server)

	http.Handle("/interactions", server)
	addr := env("EXAMPLEBOT_ADDR", ":8787")
	log.Printf("example bot listening on %s/interactions", addr)
	httpServer := &http.Server{Addr: addr}
	go func() {
		<-ctx.Done()
		_ = httpServer.Close()
	}()
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

var conditions = []string{"sunny ☀️", "cloudy ☁️", "light rain 🌦️", "heavy rain 🌧️", "windy 🌬️", "partly cloudy ⛅"}

// forecast makes up a weather report that stays the same for the city all day.
func forecast(city string) string {
	city = strings.TrimSpace(city)
	if city == "" {
		city = "Nowhere"
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(strings.ToLower(city) + time.Now().Format("2006-01-02")))
	sum := hash.Sum32()
	return fmt.Sprintf("Weather in **%s**: %d °C, %s. (made-up weather: this is an example bot)", city, 12+int(sum%22), conditions[int(sum/22)%len(conditions)])
}

var cities = []string{"Amsterdam", "Berlin", "Buenos Aires", "Cairo", "Cape Town", "Chicago", "Dublin", "Lisbon", "London",
	"Los Angeles", "Madrid", "Mexico City", "Mumbai", "New York", "Paris", "Recife", "Rome", "São Paulo", "Seoul", "Singapore",
	"Sydney", "Tokyo", "Toronto", "Vancouver", "Vienna"}

func suggestCities(typed string) []nocki.Choice {
	needle := strings.ToLower(strings.TrimSpace(typed))
	out := []nocki.Choice{}
	for _, city := range cities {
		if needle == "" || strings.Contains(strings.ToLower(city), needle) {
			out = append(out, nocki.Choice{Name: city, Value: city})
		}
	}
	return out
}
