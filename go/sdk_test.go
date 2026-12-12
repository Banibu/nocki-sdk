package nocki

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func sign(private ed25519.PrivateKey, timestamp string, body []byte) string {
	return hex.EncodeToString(ed25519.Sign(private, append([]byte(timestamp), body...)))
}

func now() string { return strconv.FormatInt(time.Now().Unix(), 10) }

func TestVerify(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(rand.Reader)
	body := []byte(`{"type":1}`)
	ts := now()
	if !Verify(public, ts, body, sign(private, ts, body)) {
		t.Fatal("valid signature refused")
	}
	if Verify(public, ts, []byte(`{"type":2}`), sign(private, ts, body)) {
		t.Fatal("tampered body accepted")
	}
	old := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	if Verify(public, old, body, sign(private, old, body)) {
		t.Fatal("old delivery (replay) accepted")
	}
	if _, err := ParsePublicKey(hex.EncodeToString(public)); err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePublicKey("xyz"); err == nil {
		t.Fatal("invalid key accepted")
	}
}

func TestInteractionServer(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(rand.Reader)
	server := NewInteractionServer(public)
	server.Command("weather", func(ctx context.Context, in *Interaction) Response {
		if in.Bool("private") {
			return Ephemeral("only you: " + in.String("city"))
		}
		return Text("Weather in " + in.String("city"))
	})
	server.Autocomplete("weather", func(ctx context.Context, in *Interaction) Response {
		_, typed := in.Focused()
		return Suggest(Choice{Name: typed + "ife", Value: "recife"})
	})
	server.Component("vote:", func(ctx context.Context, in *Interaction) Response {
		return Update(MessageData{Content: "voted for " + strings.TrimPrefix(in.Data.CustomID, "vote:")})
	})
	server.Modal("new", func(ctx context.Context, in *Interaction) Response {
		return Text("new option: " + in.ModalValue("text"))
	})
	api := httptest.NewServer(server)
	t.Cleanup(api.Close)

	post := func(body string, signed bool) (int, map[string]any) {
		t.Helper()
		ts := now()
		req, _ := http.NewRequest("POST", api.URL, strings.NewReader(body))
		req.Header.Set("X-Signature-Timestamp", ts)
		signature := sign(private, ts, []byte(body))
		if !signed {
			signature = strings.Repeat("0", 128)
		}
		req.Header.Set("X-Signature-Ed25519", signature)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	if status, out := post(`{"type":1}`, true); status != 200 || out["type"] != float64(ResponsePong) {
		t.Fatalf("PING: %d %v", status, out)
	}
	if status, _ := post(`{"type":1}`, false); status != http.StatusUnauthorized {
		t.Fatalf("a wrong signature must get 401 (Nocki checks this when saving the URL): %d", status)
	}
	_, out := post(`{"type":2,"data":{"name":"weather","options":[{"name":"city","value":"Recife"}]}}`, true)
	if out["data"].(map[string]any)["content"] != "Weather in Recife" {
		t.Fatalf("command: %v", out)
	}
	_, out = post(`{"type":2,"data":{"name":"weather","options":[{"name":"city","value":"X"},{"name":"private","value":true}]}}`, true)
	if out["data"].(map[string]any)["ephemeral"] != true {
		t.Fatalf("ephemeral: %v", out)
	}
	_, out = post(`{"type":4,"data":{"name":"weather","options":[{"name":"city","value":"Rec","focused":true}]}}`, true)
	if out["type"] != float64(ResponseAutocomplete) || !strings.Contains(toJSON(out), "Recife") {
		t.Fatalf("autocomplete: %v", out)
	}
	_, out = post(`{"type":3,"data":{"custom_id":"vote:pizza"}}`, true)
	if out["type"] != float64(ResponseUpdateMessage) || !strings.Contains(toJSON(out), "voted for pizza") {
		t.Fatalf("click: %v", out)
	}
	_, out = post(`{"type":5,"data":{"custom_id":"new","components":[{"custom_id":"text","value":"Taco"}]}}`, true)
	if !strings.Contains(toJSON(out), "new option: Taco") {
		t.Fatalf("modal: %v", out)
	}
	_, out = post(`{"type":2,"data":{"name":"unknown"}}`, true)
	if out["data"].(map[string]any)["ephemeral"] != true {
		t.Fatalf("a command without a handler answers only the caller: %v", out)
	}
}

func toJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func TestClient(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	var lastBody, lastAuth string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		calls[r.URL.Path]++
		count := calls[r.URL.Path]
		lastBody, lastAuth = string(body), r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Bucket", "bot_post_message")
		w.Header().Set("X-RateLimit-Limit", "5")
		w.Header().Set("X-RateLimit-Remaining", "4")
		switch {
		case strings.HasSuffix(r.URL.Path, "/messages") && strings.Contains(r.URL.Path, "/channels/limited/") && count == 1:
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"rate_limited","message":"slow down"},"retry_after":0.05,"global":false}`))
		case strings.HasSuffix(r.URL.Path, "/messages") && r.Method == "POST":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"123","content":"hi","author":{"id":"b","username":"bot","display_name":null,"bot":true},"created_at":"2026-01-01T00:00:00Z"}`))
		case strings.Contains(r.URL.Path, "/servers/none"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"server not found"}}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(api.Close)
	client := NewClient(api.URL+"/", "nocki_bot_x")
	var limits []RateLimit
	client.OnRateLimit = func(limit RateLimit) { limits = append(limits, limit) }
	ctx := context.Background()

	message, err := client.SendMessage(ctx, "general", MessageData{Content: "hi", Components: []Component{Row(Button(ButtonPrimary, "Yes", "yes"))}})
	if err != nil || message.ID != "123" || !message.Author.Bot {
		t.Fatalf("send: %+v %v", message, err)
	}
	if lastAuth != "Bot nocki_bot_x" || !strings.Contains(lastBody, `"custom_id":"yes"`) {
		t.Fatalf("wrong header or body: %q %s", lastAuth, lastBody)
	}
	if len(limits) == 0 || limits[0].Bucket != "bot_post_message" || limits[0].Remaining != 4 {
		t.Fatalf("rate limit headers missing: %+v", limits)
	}

	// 429 with retry_after: wait and retry, with no error for the caller.
	if _, err := client.SendMessage(ctx, "limited", MessageData{Content: "hi"}); err != nil {
		t.Fatalf("the 429 should be retried after retry_after: %v", err)
	}
	if calls["/api/public/v1/channels/limited/messages"] != 2 {
		t.Fatalf("expected 2 attempts, got %d", calls["/api/public/v1/channels/limited/messages"])
	}

	_, err = client.Server(ctx, "none")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "not_found" {
		t.Fatalf("API error: %v", err)
	}

	// An empty component list removes the buttons; nil leaves them alone.
	if err := client.EditOriginal(ctx, "tok", MessageData{Content: "done", Components: []Component{}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lastBody, `"components":[]`) || lastAuth != "" {
		t.Fatalf("closing must send empty components and no bot token: %s %q", lastBody, lastAuth)
	}
	raw, _ := json.Marshal(MessageData{Content: "text only"})
	if bytes.Contains(raw, []byte("components")) {
		t.Fatalf("without components, the field must be omitted: %s", raw)
	}
}

// fakeGateway is a pretend Nocki gateway: HELLO, READY, one event, then it
// drops the first connection so the client has to resume.
func fakeGateway(t *testing.T, closeWith int) (*httptest.Server, chan map[string]any) {
	frames := make(chan map[string]any, 20)
	connections := 0
	var mu sync.Mutex
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		mu.Lock()
		connections++
		n := connections
		mu.Unlock()
		_ = conn.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
		var first map[string]any
		if conn.ReadJSON(&first) != nil {
			return
		}
		frames <- first
		if closeWith != 0 {
			_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(closeWith, "intents"))
			return
		}
		if n == 1 {
			_ = conn.WriteJSON(map[string]any{"op": 0, "t": "READY", "s": nil, "d": map[string]any{"session_id": "sess"}})
			_ = conn.WriteJSON(map[string]any{"op": 0, "t": "MESSAGE_CREATE", "s": "10-0", "d": map[string]any{"id": "1", "content": "one", "server_id": "s"}})
			time.Sleep(50 * time.Millisecond)
			return // drop
		}
		_ = conn.WriteJSON(map[string]any{"op": 0, "t": "RESUMED", "s": nil, "d": map[string]any{}})
		_ = conn.WriteJSON(map[string]any{"op": 0, "t": "MESSAGE_CREATE", "s": "11-0", "d": map[string]any{"id": "2", "content": "two"}})
		time.Sleep(time.Second)
	}))
	return server, frames
}

func TestGatewayIdentifiesAndResumes(t *testing.T) {
	server, frames := fakeGateway(t, 0)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var mu sync.Mutex
	var contents []string
	g := &Gateway{BaseURL: server.URL, Token: "nocki_bot_x", Intents: IntentServerMessages, Shards: 2, OnlyShards: []int{1},
		Logf: func(string, ...any) {},
		Handler: func(event Event) {
			if event.Name != "MESSAGE_CREATE" {
				return
			}
			message, _ := event.Message()
			mu.Lock()
			contents = append(contents, message.Content)
			if len(contents) == 2 {
				cancel()
			}
			mu.Unlock()
		}}
	_ = g.Run(ctx)

	identify := <-frames
	if identify["op"] != float64(2) || !strings.Contains(toJSON(identify), `"shard":[1,2]`) {
		t.Fatalf("expected IDENTIFY with shard [1,2]: %v", identify)
	}
	resume := <-frames
	if resume["op"] != float64(6) || !strings.Contains(toJSON(resume), `"seq":"10-0"`) || !strings.Contains(toJSON(resume), `"session_id":"sess"`) {
		t.Fatalf("after the drop, expected RESUME of the session with the last sequence: %v", resume)
	}
	if strings.Join(contents, ",") != "one,two" {
		t.Fatalf("events received: %v", contents)
	}
}

func TestGatewayFatalClose(t *testing.T) {
	server, _ := fakeGateway(t, 4014)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := (&Gateway{BaseURL: server.URL, Token: "x", Shards: 1, Logf: func(string, ...any) {}}).Run(ctx)
	var fatal *ErrFatalClose
	if !errors.As(err, &fatal) || fatal.Code != 4014 {
		t.Fatalf("an intent not enabled (4014) should stop with an error: %v", err)
	}
}

func TestShardForMatchesServer(t *testing.T) {
	// Same numbers as Nocki (internal/botgateway): one test server lands on
	// shard 1 of 2, the other on 0.
	if ShardFor("2593601e-14fe-4c73-823d-ed0be8321641", 2) != 1 || ShardFor("c95f957c-943c-466c-acb4-810fe8270bd7", 2) != 0 {
		t.Fatal("the SDK computes a different shard than the server")
	}
}
