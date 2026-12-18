// Package nocki is the official Go SDK for Nocki bots.
//
// Three pieces, used together or on their own:
//
//   - Client: the REST routes under /api/public/v1 (post, edit, register
//     commands, continue an interaction), with the bot token and honoring
//     rate limits (429 with retry_after).
//   - InteractionServer: the http.Handler for your interactions URL. Checks
//     the Ed25519 signature of each delivery, answers PING and routes each
//     command, click, form or autocomplete to the right handler.
//   - Gateway: the event WebSocket, with shards, heartbeat and RESUME.
//
// Full documentation: <your Nocki>/applications/docs.
package nocki

import (
	"encoding/json"
	"strconv"
	"time"
)

// OptionType is the type of a command option.
type OptionType string

const (
	OptionString  OptionType = "string"
	OptionInteger OptionType = "integer"
	OptionBoolean OptionType = "boolean"
	OptionUser    OptionType = "user"
	OptionChannel OptionType = "channel"
	OptionRole    OptionType = "role"
)

// CommandOption is a declared option of a slash command.
type CommandOption struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Type        OptionType `json:"type"`
	Required    bool       `json:"required,omitempty"`
	// A closed set of values (text or number).
	Choices []string `json:"choices,omitempty"`
	// The bot suggests values while the user types (text or number, without
	// choices). See InteractionServer.Autocomplete.
	Autocomplete bool `json:"autocomplete,omitempty"`
}

// Command is a slash command.
type Command struct {
	ID          string          `json:"id,omitempty"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Options     []CommandOption `json:"options"`
	// Permission bits required to run it (0: anyone who can write in the
	// channel).
	RequiredPermissions uint64 `json:"required_permissions,omitempty"`
	Version             int    `json:"version,omitempty"`
}

// User is an account as the public API shows it.
type User struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName *string `json:"display_name"`
	Nickname    *string `json:"nickname,omitempty"`
	Bot         bool    `json:"bot,omitempty"`
}

// Name is the nickname, else the display name, else the username.
func (u User) Name() string {
	if u.Nickname != nil && *u.Nickname != "" {
		return *u.Nickname
	}
	if u.DisplayName != nil && *u.DisplayName != "" {
		return *u.DisplayName
	}
	return u.Username
}

// Message is a channel message.
type Message struct {
	ID         string      `json:"id"`
	ChannelID  string      `json:"channel_id,omitempty"`
	ServerID   string      `json:"server_id,omitempty"`
	Author     User        `json:"author"`
	Content    string      `json:"content"`
	Components []Component `json:"components,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
	EditedAt   *time.Time  `json:"edited_at,omitempty"`
}

// Server is what the public API shows of a server.
type Server struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"member_count"`
}

// Channel is a server channel.
type Channel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Member is a server member with their assigned role IDs.
type Member struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	DisplayName *string  `json:"display_name,omitempty"`
	Nickname    *string  `json:"nickname,omitempty"`
	Bot         bool     `json:"bot,omitempty"`
	RoleIDs     []string `json:"role_ids"`
}

// Role is a server role with its permission bitmask.
type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color,omitempty"`
	Position    int    `json:"position"`
	Permissions uint64 `json:"permissions"`
	IsDefault   bool   `json:"is_default,omitempty"`
}

// Permission bit flags used in install URLs, roles, and command restrictions.
const (
	PermServerManage  uint64 = 1 << 0
	PermMemberKick    uint64 = 1 << 3
	PermMemberBan     uint64 = 1 << 4
	PermRoleManage    uint64 = 1 << 5
	PermChannelCreate uint64 = 1 << 6
	PermChannelManage uint64 = 1 << 7
	PermChannelDelete uint64 = 1 << 8
	PermChannelRead   uint64 = 1 << 9
	PermChannelWrite  uint64 = 1 << 10
	PermMessageSend   uint64 = 1 << 11
	PermMessageManage uint64 = 1 << 12
)

// CombinePermissions merges multiple permission bits into one mask.
func CombinePermissions(bits ...uint64) uint64 {
	var mask uint64
	for _, b := range bits {
		mask |= b
	}
	return mask
}

// HasPermission reports whether mask includes bit.
func HasPermission(mask, bit uint64) bool {
	return mask&bit == bit
}

/* --------------------------------------------------------------------- */
/* Components                                                             */

// Component types.
const (
	ComponentRow       = 1
	ComponentButton    = 2
	ComponentSelect    = 3
	ComponentTextInput = 4
)

// Button styles.
const (
	ButtonPrimary   = 1
	ButtonSecondary = 2
	ButtonSuccess   = 3
	ButtonDanger    = 4
	// Link opens a URL and does not create an interaction.
	ButtonLink = 5
)

// Text input styles (modal).
const (
	InputShort     = 1
	InputParagraph = 2
)

// SelectOption is one option of a select menu.
type SelectOption struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
	Default     bool   `json:"default,omitempty"`
}

// Component is a row, a button, a select menu or a text input. Use the
// builders (Row, Button, LinkButton, Select, TextInput).
type Component struct {
	Type        int            `json:"type"`
	Style       int            `json:"style,omitempty"`
	Label       string         `json:"label,omitempty"`
	CustomID    string         `json:"custom_id,omitempty"`
	URL         string         `json:"url,omitempty"`
	Disabled    bool           `json:"disabled,omitempty"`
	Emoji       string         `json:"emoji,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
	Options     []SelectOption `json:"options,omitempty"`
	MinValues   *int           `json:"min_values,omitempty"`
	MaxValues   *int           `json:"max_values,omitempty"`
	Required    *bool          `json:"required,omitempty"`
	MinLength   *int           `json:"min_length,omitempty"`
	MaxLength   *int           `json:"max_length,omitempty"`
	Value       string         `json:"value,omitempty"`
	Components  []Component    `json:"components,omitempty"`
}

// Row is an action row: up to 5 buttons, or one select menu, or (in a
// modal) one text input.
func Row(children ...Component) Component {
	return Component{Type: ComponentRow, Components: children}
}

// Button creates an interaction with customID.
func Button(style int, label, customID string) Component {
	return Component{Type: ComponentButton, Style: style, Label: label, CustomID: customID}
}

// LinkButton opens a URL (http or https) without reaching the bot.
func LinkButton(label, url string) Component {
	return Component{Type: ComponentButton, Style: ButtonLink, Label: label, URL: url}
}

// Select is a select menu.
func Select(customID, placeholder string, options ...SelectOption) Component {
	return Component{Type: ComponentSelect, CustomID: customID, Placeholder: placeholder, Options: options}
}

// TextInput is a modal field.
func TextInput(customID, label string, style int) Component {
	return Component{Type: ComponentTextInput, CustomID: customID, Label: label, Style: style}
}

/* --------------------------------------------------------------------- */
/* Interactions                                                           */

// Interaction types.
const (
	InteractionPing         = 1
	InteractionCommand      = 2
	InteractionComponent    = 3
	InteractionAutocomplete = 4
	InteractionModalSubmit  = 5
)

// Response types.
const (
	ResponsePong           = 1
	ResponseMessage        = 4
	ResponseDeferred       = 5
	ResponseDeferredUpdate = 6
	ResponseUpdateMessage  = 7
	ResponseAutocomplete   = 8
	ResponseModal          = 9
)

// InteractionOption is an option as delivered: already checked and typed
// by Nocki (a user is an id; a number is a number).
type InteractionOption struct {
	Name  string          `json:"name"`
	Type  OptionType      `json:"type"`
	Value json.RawMessage `json:"value"`
	// Autocomplete only: the option being typed.
	Focused bool `json:"focused,omitempty"`
}

// Resolved carries the users, channels and roles referenced by the options.
type Resolved struct {
	Users    map[string]User    `json:"users,omitempty"`
	Channels map[string]Channel `json:"channels,omitempty"`
	Roles    map[string]struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"roles,omitempty"`
}

// ModalValue is a field filled in a modal.
type ModalValue struct {
	CustomID string `json:"custom_id"`
	Value    string `json:"value"`
}

// InteractionData depends on the type: command (Name, Options), click
// (CustomID, Values) or modal (CustomID, Components).
type InteractionData struct {
	ID            string              `json:"id,omitempty"`
	Name          string              `json:"name,omitempty"`
	Version       int                 `json:"version,omitempty"`
	Options       []InteractionOption `json:"options,omitempty"`
	Resolved      Resolved            `json:"resolved,omitempty"`
	CustomID      string              `json:"custom_id,omitempty"`
	ComponentType int                 `json:"component_type,omitempty"`
	Values        []string            `json:"values,omitempty"`
	Components    []ModalValue        `json:"components,omitempty"`
}

// Interaction is a delivery from Nocki to your interactions URL.
type Interaction struct {
	Type          int             `json:"type"`
	ID            string          `json:"id"`
	Token         string          `json:"token"`
	ApplicationID string          `json:"application_id"`
	ServerID      string          `json:"server_id"`
	ChannelID     string          `json:"channel_id"`
	User          User            `json:"user"`
	Data          InteractionData `json:"data"`
	// On a click: the button's message.
	Message *Message `json:"message,omitempty"`
}

func (in *Interaction) option(name string) (InteractionOption, bool) {
	for _, option := range in.Data.Options {
		if option.Name == name {
			return option, true
		}
	}
	return InteractionOption{}, false
}

// String returns a text option (or the id of a user, channel or role).
// Empty when absent.
func (in *Interaction) String(name string) string {
	option, ok := in.option(name)
	if !ok {
		return ""
	}
	var text string
	if json.Unmarshal(option.Value, &text) == nil {
		return text
	}
	var number json.Number
	if json.Unmarshal(option.Value, &number) == nil {
		return number.String()
	}
	return ""
}

// Int returns a number option. ok is false when absent.
func (in *Interaction) Int(name string) (int64, bool) {
	option, found := in.option(name)
	if !found {
		return 0, false
	}
	var number int64
	if json.Unmarshal(option.Value, &number) == nil {
		return number, true
	}
	var text string
	if json.Unmarshal(option.Value, &text) == nil {
		if parsed, err := strconv.ParseInt(text, 10, 64); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

// Bool returns a yes/no option (false when absent).
func (in *Interaction) Bool(name string) bool {
	option, ok := in.option(name)
	if !ok {
		return false
	}
	var flag bool
	_ = json.Unmarshal(option.Value, &flag)
	return flag
}

// Focused is the option being typed in autocomplete: its name and what it
// holds so far.
func (in *Interaction) Focused() (name, typed string) {
	for _, option := range in.Data.Options {
		if option.Focused {
			return option.Name, in.String(option.Name)
		}
	}
	return "", ""
}

// ModalValue returns what was filled in a modal field.
func (in *Interaction) ModalValue(customID string) string {
	for _, value := range in.Data.Components {
		if value.CustomID == customID {
			return value.Value
		}
	}
	return ""
}

/* --------------------------------------------------------------------- */
/* Responses                                                              */

// MessageData is the content of a message to send or update.
type MessageData struct {
	Content string `json:"content,omitempty"`
	// Only the caller sees it (not valid on messages posted via REST).
	Ephemeral bool `json:"ephemeral,omitempty"`
	// nil leaves the components as they are; an empty list ([]Component{})
	// removes them all (closing a poll).
	Components []Component `json:"-"`
}

// MarshalJSON sends "components" whenever the list is not nil — including
// empty, which is how buttons are removed.
func (m MessageData) MarshalJSON() ([]byte, error) {
	type plain MessageData
	out := map[string]any{}
	raw, err := json.Marshal(plain(m))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if m.Components != nil {
		out["components"] = m.Components
	}
	return json.Marshal(out)
}

// Response is what a handler returns for a delivery.
type Response struct {
	Type int `json:"type"`
	Data any `json:"data,omitempty"`
}

// Reply answers with a message in the channel, as the bot.
func Reply(data MessageData) Response { return Response{Type: ResponseMessage, Data: data} }

// Text answers with a text message in the channel.
func Text(content string) Response { return Reply(MessageData{Content: content}) }

// Ephemeral answers only to the caller (gone after a reload).
func Ephemeral(content string) Response {
	return Reply(MessageData{Content: content, Ephemeral: true})
}

// Defer says the answer comes later: the caller sees "<bot> is typing…",
// and the bot has 15 minutes to Client.FollowUp.
func Defer() Response { return Response{Type: ResponseDeferred} }

// DeferUpdate acknowledges a click without sending or changing anything now.
func DeferUpdate() Response { return Response{Type: ResponseDeferredUpdate} }

// Update edits the message whose button was clicked (clicks, or modals
// opened by a click).
func Update(data MessageData) Response { return Response{Type: ResponseUpdateMessage, Data: data} }

// Modal is a form shown to whoever clicked or called.
type Modal struct {
	CustomID   string      `json:"custom_id"`
	Title      string      `json:"title"`
	Components []Component `json:"components"`
}

// ShowModal answers by opening a modal. Each row holds one TextInput.
func ShowModal(modal Modal) Response { return Response{Type: ResponseModal, Data: modal} }

// Choice is an autocomplete suggestion.
type Choice struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// Suggest answers autocomplete with up to 25 suggestions.
func Suggest(choices ...Choice) Response {
	if len(choices) > 25 {
		choices = choices[:25]
	}
	return Response{Type: ResponseAutocomplete, Data: map[string]any{"choices": choices}}
}
