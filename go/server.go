package nocki

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// MaxTimestampAge is the maximum age of a delivery. Anything older is
// refused: a captured delivery cannot be replayed later.
const MaxTimestampAge = 5 * time.Minute

// Verify checks a delivery's signature: Ed25519 over timestamp + body, with
// the application's public key (hex, as the portal shows it), and a recent
// timestamp. Every bot must do this before trusting a delivery.
func Verify(publicKey ed25519.PublicKey, timestamp string, body []byte, signature string) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	age := time.Since(time.Unix(seconds, 0))
	if age > MaxTimestampAge || age < -time.Minute {
		return false
	}
	raw, err := hex.DecodeString(signature)
	if err != nil || len(raw) != ed25519.SignatureSize || len(publicKey) != ed25519.PublicKeySize {
		return false
	}
	return ed25519.Verify(publicKey, append([]byte(timestamp), body...), raw)
}

// ParsePublicKey reads the public key in hex, as the portal shows it.
func ParsePublicKey(hexKey string) (ed25519.PublicKey, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("nocki: invalid public key (expected 64 hex characters)")
	}
	return ed25519.PublicKey(raw), nil
}

// Handler answers an interaction. It has 3 seconds: slow work answers
// Defer() and continues with Client.FollowUp.
type Handler func(ctx context.Context, in *Interaction) Response

type prefixed struct {
	prefix  string
	handler Handler
}

// InteractionServer is the http.Handler for your interactions URL.
//
//	server := nocki.NewInteractionServer(publicKey)
//	server.Command("weather", func(ctx context.Context, in *nocki.Interaction) nocki.Response {
//		return nocki.Text("Weather in " + in.String("city") + ": 24 °C")
//	})
//	http.Handle("/interactions", server)
type InteractionServer struct {
	publicKey    ed25519.PublicKey
	commands     map[string]Handler
	autocomplete map[string]Handler
	components   []prefixed
	modals       []prefixed
	// Fallback answers what no handler took. Default: an ephemeral notice
	// saying the bot can't handle that.
	Fallback Handler
	// ErrorLog receives refused deliveries (bad signature, unreadable body).
	// Nil uses the standard logger.
	ErrorLog *log.Logger
}

// NewInteractionServer builds the server with the application's public key.
func NewInteractionServer(publicKey ed25519.PublicKey) *InteractionServer {
	return &InteractionServer{
		publicKey:    publicKey,
		commands:     map[string]Handler{},
		autocomplete: map[string]Handler{},
	}
}

// Command handles a slash command, by name.
func (s *InteractionServer) Command(name string, handler Handler) *InteractionServer {
	s.commands[name] = handler
	return s
}

// Autocomplete handles suggestions for a command's options. Answer with
// Suggest(...).
func (s *InteractionServer) Autocomplete(command string, handler Handler) *InteractionServer {
	s.autocomplete[command] = handler
	return s
}

// Component handles clicks and selections whose custom_id starts with the
// prefix ("vote:" takes "vote:abc:1"). The first matching prefix wins.
func (s *InteractionServer) Component(prefix string, handler Handler) *InteractionServer {
	s.components = append(s.components, prefixed{prefix, handler})
	return s
}

// Modal handles modal submissions whose custom_id starts with the prefix.
func (s *InteractionServer) Modal(prefix string, handler Handler) *InteractionServer {
	s.modals = append(s.modals, prefixed{prefix, handler})
	return s
}

func (s *InteractionServer) logf(format string, args ...any) {
	if s.ErrorLog != nil {
		s.ErrorLog.Printf(format, args...)
	} else {
		log.Printf(format, args...)
	}
}

func (s *InteractionServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	}
	// The signature first, always: without it, anyone who finds the URL can
	// send commands on Nocki's behalf — and Nocki won't even save a URL that
	// accepts a wrong signature.
	if !Verify(s.publicKey, r.Header.Get("X-Signature-Timestamp"), body, r.Header.Get("X-Signature-Ed25519")) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	var in Interaction
	if err := json.Unmarshal(body, &in); err != nil {
		s.logf("nocki: unreadable delivery: %v", err)
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	response := s.dispatch(r.Context(), &in)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *InteractionServer) dispatch(ctx context.Context, in *Interaction) Response {
	var handler Handler
	switch in.Type {
	case InteractionPing:
		return Response{Type: ResponsePong}
	case InteractionCommand:
		handler = s.commands[in.Data.Name]
	case InteractionAutocomplete:
		handler = s.autocomplete[in.Data.Name]
		if handler == nil {
			return Suggest()
		}
	case InteractionComponent:
		handler = match(s.components, in.Data.CustomID)
	case InteractionModalSubmit:
		handler = match(s.modals, in.Data.CustomID)
	}
	if handler == nil {
		handler = s.Fallback
	}
	if handler == nil {
		return Ephemeral("This bot can't handle that.")
	}
	return handler(ctx, in)
}

func match(list []prefixed, customID string) Handler {
	for _, item := range list {
		if strings.HasPrefix(customID, item.prefix) {
			return item.handler
		}
	}
	return nil
}
