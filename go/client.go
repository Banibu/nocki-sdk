package nocki

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client talks to the REST routes under /api/public/v1.
type Client struct {
	// BaseURL of your Nocki, without a trailing slash: "https://nocki.example".
	BaseURL string
	// Bot token ("nocki_bot_…"). Sent as "Authorization: Bot <token>".
	Token string
	HTTP  *http.Client
	// How many times to retry a call that got a 429, waiting the retry_after
	// Nocki sent. Default: 3.
	MaxRetries int
	// OnRateLimit receives the X-RateLimit-* headers of each response, so the
	// bot can pace itself before hitting a 429.
	OnRateLimit func(RateLimit)
}

// NewClient builds a client.
func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		Token:      token,
		HTTP:       &http.Client{Timeout: 15 * time.Second},
		MaxRetries: 3,
	}
}

// APIError is an API refusal: status, error code and message.
type APIError struct {
	Status  int
	Code    string
	Message string
	// On a 429: how long to wait.
	RetryAfter time.Duration
	// On a 429: whether it was the bot-wide limit (not the route's).
	Global bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("nocki: %d %s: %s", e.Status, e.Code, e.Message)
}

// RateLimit is what the X-RateLimit-* headers of the last response said.
type RateLimit struct {
	Limit      int
	Remaining  int
	ResetAfter time.Duration
	Bucket     string
}

func parseRateLimit(header http.Header) RateLimit {
	limit, _ := strconv.Atoi(header.Get("X-RateLimit-Limit"))
	remaining, _ := strconv.Atoi(header.Get("X-RateLimit-Remaining"))
	resetAfter, _ := strconv.ParseFloat(header.Get("X-RateLimit-Reset-After"), 64)
	return RateLimit{
		Limit:      limit,
		Remaining:  remaining,
		ResetAfter: time.Duration(resetAfter * float64(time.Second)),
		Bucket:     header.Get("X-RateLimit-Bucket"),
	}
}

// do performs the call. auth is false on interaction follow-up routes, which
// authenticate with the interaction token in the path.
func (c *Client) do(ctx context.Context, method, path string, body, out any, auth bool) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	retries := c.MaxRetries
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if auth {
			req.Header.Set("Authorization", "Bot "+c.Token)
		}
		req.Header.Set("User-Agent", "nocki-sdk-go/1")
		client := c.HTTP
		if client == nil {
			client = http.DefaultClient
		}
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if c.OnRateLimit != nil && res.Header.Get("X-RateLimit-Bucket") != "" {
			c.OnRateLimit(parseRateLimit(res.Header))
		}
		if readErr != nil {
			return readErr
		}

		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if out != nil && len(data) > 0 {
				return json.Unmarshal(data, out)
			}
			return nil
		}

		apiErr := &APIError{Status: res.StatusCode}
		var envelope struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			RetryAfter float64 `json:"retry_after"`
			Global     bool    `json:"global"`
		}
		if json.Unmarshal(data, &envelope) == nil {
			apiErr.Code, apiErr.Message = envelope.Error.Code, envelope.Error.Message
			apiErr.Global = envelope.Global
			apiErr.RetryAfter = time.Duration(math.Ceil(envelope.RetryAfter*1000)) * time.Millisecond
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < retries {
			wait := apiErr.RetryAfter
			if wait <= 0 {
				wait = time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		return apiErr
	}
}

// Server reads a server the bot is installed in.
func (c *Client) Server(ctx context.Context, serverID string) (Server, error) {
	var out Server
	err := c.do(ctx, http.MethodGet, "/api/public/v1/servers/"+url.PathEscape(serverID), nil, &out, true)
	return out, err
}

// Channels lists the server's channels.
func (c *Client) Channels(ctx context.Context, serverID string) ([]Channel, error) {
	var out struct {
		Channels []Channel `json:"channels"`
	}
	err := c.do(ctx, http.MethodGet, "/api/public/v1/servers/"+url.PathEscape(serverID)+"/channels", nil, &out, true)
	return out.Channels, err
}

// SendMessage posts in the channel as the bot. Ephemeral does not apply here
// (only in interaction responses).
func (c *Client) SendMessage(ctx context.Context, channelID string, data MessageData) (Message, error) {
	var out Message
	err := c.do(ctx, http.MethodPost, "/api/public/v1/channels/"+url.PathEscape(channelID)+"/messages", data, &out, true)
	return out, err
}

// EditMessage replaces the text and/or components of one of the bot's messages.
func (c *Client) EditMessage(ctx context.Context, channelID, messageID string, data MessageData) error {
	body := map[string]any{}
	if data.Content != "" {
		body["content"] = data.Content
	}
	if data.Components != nil {
		body["components"] = data.Components
	}
	return c.do(ctx, http.MethodPatch,
		"/api/public/v1/channels/"+url.PathEscape(channelID)+"/messages/"+url.PathEscape(messageID), body, nil, true)
}

// GlobalCommands reads the application's global commands.
func (c *Client) GlobalCommands(ctx context.Context, appID string) ([]Command, error) {
	var out struct {
		Commands []Command `json:"commands"`
	}
	err := c.do(ctx, http.MethodGet, "/api/public/v1/applications/"+url.PathEscape(appID)+"/commands", nil, &out, true)
	return out.Commands, err
}

// SetGlobalCommands replaces the global commands with the full list. Sending
// the same list again changes nothing: call it whenever the bot starts.
func (c *Client) SetGlobalCommands(ctx context.Context, appID string, commands []Command) ([]Command, error) {
	var out struct {
		Commands []Command `json:"commands"`
	}
	if commands == nil {
		commands = []Command{}
	}
	err := c.do(ctx, http.MethodPut, "/api/public/v1/applications/"+url.PathEscape(appID)+"/commands", commands, &out, true)
	return out.Commands, err
}

// SetServerCommands replaces the commands of one server only (handy for
// testing before going global).
func (c *Client) SetServerCommands(ctx context.Context, appID, serverID string, commands []Command) ([]Command, error) {
	var out struct {
		Commands []Command `json:"commands"`
	}
	if commands == nil {
		commands = []Command{}
	}
	err := c.do(ctx, http.MethodPut,
		"/api/public/v1/applications/"+url.PathEscape(appID)+"/servers/"+url.PathEscape(serverID)+"/commands",
		commands, &out, true)
	return out.Commands, err
}

// FollowUp continues an interaction (up to 15 minutes later): after Defer,
// the first follow-up is the answer.
func (c *Client) FollowUp(ctx context.Context, interactionToken string, data MessageData) error {
	return c.do(ctx, http.MethodPost, "/api/public/v1/interactions/"+url.PathEscape(interactionToken)+"/messages", data, nil, false)
}

// EditOriginal edits the interaction's public response (on a click, the
// button's own message).
func (c *Client) EditOriginal(ctx context.Context, interactionToken string, data MessageData) error {
	return c.do(ctx, http.MethodPatch,
		"/api/public/v1/interactions/"+url.PathEscape(interactionToken)+"/messages/original", data, nil, false)
}

// GatewayInfo says where to connect and with how many shards.
type GatewayInfo struct {
	URL                string `json:"url"`
	Shards             int    `json:"shards"`
	MaxServersPerShard int    `json:"max_servers_per_shard"`
	HeartbeatInterval  int    `json:"heartbeat_interval"`
}

// GatewayBot asks how many shards this application should use.
func (c *Client) GatewayBot(ctx context.Context) (GatewayInfo, error) {
	var out GatewayInfo
	err := c.do(ctx, http.MethodGet, "/api/public/v1/gateway/bot", nil, &out, true)
	return out, err
}
