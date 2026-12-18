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
	"os"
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

// DefaultBaseURL is the official Nocki API base URL used when none is specified.
const DefaultBaseURL = "https://api.nocki.com.br"

func resolveBaseURL(baseURL string) string {
	base := strings.TrimSpace(baseURL)
	if base == "" {
		base = strings.TrimSpace(os.Getenv("NOCKI_API"))
	}
	if base == "" {
		base = DefaultBaseURL
	}
	return strings.TrimRight(base, "/")
}

// New builds a client pointing to the official Nocki API (or NOCKI_API if set).
func New(token string) *Client {
	return NewClient("", token)
}

// NewClient builds a client with an explicit base URL (empty uses DefaultBaseURL).
func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL:    resolveBaseURL(baseURL),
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

// CreateChannel creates a text or voice channel in the server (requires PermChannelCreate).
func (c *Client) CreateChannel(ctx context.Context, serverID, name, channelType string) (Channel, error) {
	if channelType == "" {
		channelType = "text"
	}
	var out Channel
	err := c.do(ctx, http.MethodPost, "/api/public/v1/servers/"+url.PathEscape(serverID)+"/channels",
		map[string]string{"name": name, "type": channelType}, &out, true)
	return out, err
}

// Members lists members of a server (limit 1..200; 0 uses the server default of 50).
func (c *Client) Members(ctx context.Context, serverID string, limit int) ([]Member, error) {
	path := "/api/public/v1/servers/" + url.PathEscape(serverID) + "/members"
	if limit > 0 {
		path += "?limit=" + strconv.Itoa(limit)
	}
	var out struct {
		Members []Member `json:"members"`
	}
	err := c.do(ctx, http.MethodGet, path, nil, &out, true)
	return out.Members, err
}

// Roles lists the roles defined in a server.
func (c *Client) Roles(ctx context.Context, serverID string) ([]Role, error) {
	var out struct {
		Roles []Role `json:"roles"`
	}
	err := c.do(ctx, http.MethodGet, "/api/public/v1/servers/"+url.PathEscape(serverID)+"/roles", nil, &out, true)
	return out.Roles, err
}

// AddMemberRole assigns a role to a member (requires PermRoleManage).
func (c *Client) AddMemberRole(ctx context.Context, serverID, userID, roleID string) error {
	return c.do(ctx, http.MethodPut,
		"/api/public/v1/servers/"+url.PathEscape(serverID)+"/members/"+url.PathEscape(userID)+"/roles/"+url.PathEscape(roleID),
		nil, nil, true)
}

// RemoveMemberRole removes a role from a member (requires PermRoleManage).
func (c *Client) RemoveMemberRole(ctx context.Context, serverID, userID, roleID string) error {
	return c.do(ctx, http.MethodDelete,
		"/api/public/v1/servers/"+url.PathEscape(serverID)+"/members/"+url.PathEscape(userID)+"/roles/"+url.PathEscape(roleID),
		nil, nil, true)
}

// Messages lists recent messages in a text channel (limit 1..100; 0 uses default 25).
func (c *Client) Messages(ctx context.Context, channelID string, limit int) ([]Message, error) {
	path := "/api/public/v1/channels/" + url.PathEscape(channelID) + "/messages"
	if limit > 0 {
		path += "?limit=" + strconv.Itoa(limit)
	}
	var out struct {
		Messages []Message `json:"messages"`
	}
	err := c.do(ctx, http.MethodGet, path, nil, &out, true)
	return out.Messages, err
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

// DeleteMessage deletes a message (bot's own messages, or any message with PermMessageManage).
func (c *Client) DeleteMessage(ctx context.Context, channelID, messageID string) error {
	return c.do(ctx, http.MethodDelete,
		"/api/public/v1/channels/"+url.PathEscape(channelID)+"/messages/"+url.PathEscape(messageID), nil, nil, true)
}

// AddReaction adds an emoji reaction to a message as the bot.
func (c *Client) AddReaction(ctx context.Context, channelID, messageID, emoji string) error {
	return c.do(ctx, http.MethodPut,
		"/api/public/v1/channels/"+url.PathEscape(channelID)+"/messages/"+url.PathEscape(messageID)+"/reactions/"+url.PathEscape(emoji),
		nil, nil, true)
}

// RemoveReaction removes the bot's emoji reaction from a message.
func (c *Client) RemoveReaction(ctx context.Context, channelID, messageID, emoji string) error {
	return c.do(ctx, http.MethodDelete,
		"/api/public/v1/channels/"+url.PathEscape(channelID)+"/messages/"+url.PathEscape(messageID)+"/reactions/"+url.PathEscape(emoji),
		nil, nil, true)
}

// PinMessage pins a message in the channel (requires PermMessageManage).
func (c *Client) PinMessage(ctx context.Context, channelID, messageID string) error {
	return c.do(ctx, http.MethodPut,
		"/api/public/v1/channels/"+url.PathEscape(channelID)+"/pins/"+url.PathEscape(messageID), nil, nil, true)
}

// UnpinMessage unpins a message in the channel (requires PermMessageManage).
func (c *Client) UnpinMessage(ctx context.Context, channelID, messageID string) error {
	return c.do(ctx, http.MethodDelete,
		"/api/public/v1/channels/"+url.PathEscape(channelID)+"/pins/"+url.PathEscape(messageID), nil, nil, true)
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
