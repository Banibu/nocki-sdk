package nocki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Intents: what the bot wants to receive on the gateway.
const (
	IntentServers         uint64 = 1 << 0
	IntentServerMembers   uint64 = 1 << 1 // privileged: enable it in the portal
	IntentServerMessages  uint64 = 1 << 9
	IntentServerReactions uint64 = 1 << 10
	IntentMessageContent  uint64 = 1 << 15 // privileged: enable it in the portal
)

// ShardFor is a server's shard: 32-bit FNV-1a of the id modulo the shard
// count — the same math Nocki uses.
func ShardFor(serverID string, shards int) int {
	if shards <= 1 {
		return 0
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(serverID))
	return int(hash.Sum32() % uint32(shards))
}

// Event is a received event.
type Event struct {
	Shard int
	// MESSAGE_CREATE, MESSAGE_REACTION_ADD, SERVER_MEMBER_ADD, READY…
	Name string
	// Sequence (stream id): what RESUME uses.
	Seq  string
	Data json.RawMessage
}

// Message decodes MESSAGE_CREATE and MESSAGE_UPDATE.
func (e Event) Message() (Message, error) {
	var message Message
	err := json.Unmarshal(e.Data, &message)
	return message, err
}

// ErrFatalClose is a close that retrying cannot fix: invalid token, invalid
// shard, intent not enabled. Gateway.Run returns it with the code.
type ErrFatalClose struct {
	Code   int
	Reason string
}

func (e *ErrFatalClose) Error() string {
	return fmt.Sprintf("nocki: gateway closed with %d: %s", e.Code, e.Reason)
}

var fatalCodes = map[int]bool{4004: true, 4010: true, 4011: true, 4013: true, 4014: true}

// Gateway keeps the event connections up, one per shard.
type Gateway struct {
	// BaseURL of your Nocki (http or https; the SDK switches to ws/wss).
	BaseURL string
	Token   string
	Intents uint64
	// Shards: 0 asks GET /gateway/bot how many to use.
	Shards int
	// Only these shards (to split the bot across processes). Empty: all.
	OnlyShards []int
	// Handler receives every event (from all shards, on different
	// goroutines: guard your state).
	Handler func(Event)
	Logf    func(format string, args ...any)
	Dialer  *websocket.Dialer
}

func (g *Gateway) logf(format string, args ...any) {
	if g.Logf != nil {
		g.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// Run opens the shards and keeps them up until the context ends. It
// reconnects and resumes the session (RESUME) on drops; it only stops on a
// fatal error.
func (g *Gateway) Run(ctx context.Context) error {
	shards := g.Shards
	if shards <= 0 {
		info, err := NewClient(g.BaseURL, g.Token).GatewayBot(ctx)
		if err != nil {
			return err
		}
		shards = info.Shards
	}
	list := g.OnlyShards
	if len(list) == 0 {
		for i := 0; i < shards; i++ {
			list = append(list, i)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, len(list))
	var wg sync.WaitGroup
	for _, shard := range list {
		wg.Add(1)
		go func(shard int) {
			defer wg.Done()
			if err := g.runShard(ctx, shard, shards); err != nil {
				errs <- err
				cancel()
			}
		}(shard)
	}
	wg.Wait()
	close(errs)
	if err, ok := <-errs; ok {
		return err
	}
	return ctx.Err()
}

func (g *Gateway) url() string {
	base := strings.TrimRight(g.BaseURL, "/")
	base = strings.Replace(base, "https://", "wss://", 1)
	base = strings.Replace(base, "http://", "ws://", 1)
	return base + "/api/public/v1/gateway"
}

type gatewayFrame struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
	S  *string         `json:"s"`
	T  *string         `json:"t"`
}

func (g *Gateway) runShard(ctx context.Context, shard, shards int) error {
	dialer := g.Dialer
	if dialer == nil {
		dialer = websocket.DefaultDialer
	}
	var sessionID, seq string
	backoff := time.Second
	for ctx.Err() == nil {
		resumed, err := g.session(ctx, dialer, shard, shards, &sessionID, &seq)
		var fatal *ErrFatalClose
		if errors.As(err, &fatal) {
			return fatal
		}
		if ctx.Err() != nil {
			return nil
		}
		if resumed {
			backoff = time.Second
		}
		g.logf("nocki: shard %d dropped (%v); reconnecting in %s", shard, err, backoff)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
	return nil
}

// session runs one connection until it drops. resumed says whether it got
// READY or RESUMED (to reset the next backoff).
func (g *Gateway) session(ctx context.Context, dialer *websocket.Dialer, shard, shards int, sessionID, seq *string) (bool, error) {
	conn, _, err := dialer.DialContext(ctx, g.url(), nil)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	var hello struct {
		D struct {
			HeartbeatInterval int `json:"heartbeat_interval"`
		} `json:"d"`
	}
	if err := conn.ReadJSON(&hello); err != nil {
		return false, err
	}

	// The sequence is written by the reader and read by the heartbeat.
	var seqMu sync.Mutex
	currentSeq := func() string {
		seqMu.Lock()
		defer seqMu.Unlock()
		return *seq
	}
	var writeMu sync.Mutex
	write := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(v)
	}

	if *sessionID != "" && *seq != "" {
		err = write(map[string]any{"op": 6, "d": map[string]any{"token": g.Token, "session_id": *sessionID, "seq": *seq}})
	} else {
		err = write(map[string]any{"op": 2, "d": map[string]any{"token": g.Token, "intents": g.Intents, "shard": []int{shard, shards}}})
	}
	if err != nil {
		return false, err
	}

	beats := make(chan struct{})
	defer close(beats)
	interval := time.Duration(hello.D.HeartbeatInterval) * time.Millisecond
	if interval <= 0 {
		interval = 41250 * time.Millisecond
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if write(map[string]any{"op": 1, "d": currentSeq()}) != nil {
					return
				}
			case <-beats:
				return
			}
		}
	}()

	ready := false
	for {
		var frame gatewayFrame
		if err := conn.ReadJSON(&frame); err != nil {
			var closeErr *websocket.CloseError
			if errors.As(err, &closeErr) && fatalCodes[closeErr.Code] {
				return ready, &ErrFatalClose{Code: closeErr.Code, Reason: closeErr.Text}
			}
			return ready, err
		}
		switch frame.Op {
		case 0:
			if frame.S != nil {
				seqMu.Lock()
				*seq = *frame.S
				seqMu.Unlock()
			}
			name := ""
			if frame.T != nil {
				name = *frame.T
			}
			if name == "READY" {
				var data struct {
					SessionID string `json:"session_id"`
				}
				_ = json.Unmarshal(frame.D, &data)
				*sessionID = data.SessionID
				ready = true
			}
			if name == "RESUMED" {
				ready = true
			}
			if g.Handler != nil {
				g.Handler(Event{Shard: shard, Name: name, Seq: currentSeq(), Data: frame.D})
			}
		case 7: // RECONNECT: reconnect and resume
			return ready, errors.New("Nocki asked to reconnect")
		case 9: // INVALID_SESSION: start over
			seqMu.Lock()
			*sessionID, *seq = "", ""
			seqMu.Unlock()
			return ready, errors.New("invalid session: identifying again")
		}
	}
}
