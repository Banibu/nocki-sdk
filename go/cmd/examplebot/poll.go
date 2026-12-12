package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"

	nocki "github.com/Banibu/nocki-sdk/go"
)

// The poll: one message with a button per option, "Suggest option" (opens a
// modal) and "Close" (creator only). Every click updates the same message.
//
// State lives in the bot's memory, and the poll id travels inside each
// custom_id ("vote:<id>:<option>"): a click says which poll it belongs to
// without the bot storing message ids. Restarting the bot loses open polls —
// it's an example.

type poll struct {
	question string
	options  []string
	owner    string
	votes    map[string]int // user → option
	closed   bool
}

var (
	pollsMu sync.Mutex
	polls   = map[string]*poll{}
)

func registerPoll(server *nocki.InteractionServer) {
	server.Command("poll", func(ctx context.Context, in *nocki.Interaction) nocki.Response {
		options := []string{}
		for _, part := range strings.Split(in.String("options"), ",") {
			if part = strings.TrimSpace(part); part != "" && len(options) < 4 {
				options = append(options, part)
			}
		}
		if len(options) < 2 {
			return nocki.Ephemeral("Send at least two options, comma-separated.")
		}
		buf := make([]byte, 4)
		_, _ = rand.Read(buf)
		id := hex.EncodeToString(buf)
		p := &poll{question: in.String("question"), options: options, owner: in.User.ID, votes: map[string]int{}}
		pollsMu.Lock()
		polls[id] = p
		pollsMu.Unlock()
		return nocki.Reply(p.render(id))
	})

	server.Component("vote:", withPoll(func(id string, p *poll, in *nocki.Interaction, option string) nocki.Response {
		index, err := strconv.Atoi(option)
		if err != nil || index < 0 || index >= len(p.options) || p.closed {
			return nocki.Ephemeral("Invalid option.")
		}
		p.votes[in.User.ID] = index // voting again changes the vote
		return nocki.Update(p.render(id))
	}))
	server.Component("suggest:", withPoll(func(id string, p *poll, in *nocki.Interaction, _ string) nocki.Response {
		input := nocki.TextInput("text", "New option", nocki.InputShort)
		max := 40
		input.MaxLength, input.Placeholder = &max, "e.g. Tacos"
		return nocki.ShowModal(nocki.Modal{CustomID: "new:" + id, Title: "Suggest an option", Components: []nocki.Component{nocki.Row(input)}})
	}))
	server.Modal("new:", withPoll(func(id string, p *poll, in *nocki.Interaction, _ string) nocki.Response {
		if value := strings.TrimSpace(in.ModalValue("text")); value != "" && len(p.options) < 4 && !p.closed {
			p.options = append(p.options, value)
		}
		return nocki.Update(p.render(id))
	}))
	server.Component("close:", withPoll(func(id string, p *poll, in *nocki.Interaction, _ string) nocki.Response {
		if in.User.ID != p.owner {
			return nocki.Ephemeral("Only the poll's creator can close it.")
		}
		p.closed = true
		return nocki.Update(p.render(id))
	}))
}

// withPoll finds the poll from the custom_id ("kind:id[:option]") and holds
// the lock while the handler changes it.
func withPoll(fn func(id string, p *poll, in *nocki.Interaction, option string) nocki.Response) nocki.Handler {
	return func(ctx context.Context, in *nocki.Interaction) nocki.Response {
		_, rest, _ := strings.Cut(in.Data.CustomID, ":")
		id, option, _ := strings.Cut(rest, ":")
		pollsMu.Lock()
		defer pollsMu.Unlock()
		p, ok := polls[id]
		if !ok {
			return nocki.Ephemeral("This poll no longer exists (the example bot restarted).")
		}
		return fn(id, p, in, option)
	}
}

func (p *poll) render(id string) nocki.MessageData {
	counts := make([]int, len(p.options))
	for _, option := range p.votes {
		counts[option]++
	}
	var text strings.Builder
	fmt.Fprintf(&text, "📊 **%s**", p.question)
	if p.closed {
		text.WriteString(" (closed)")
	}
	for i, option := range p.options {
		fmt.Fprintf(&text, "\n%s — %d", option, counts[i])
	}
	fmt.Fprintf(&text, "\n%d vote(s)", len(p.votes))
	if p.closed {
		return nocki.MessageData{Content: text.String(), Components: []nocki.Component{}}
	}
	buttons := []nocki.Component{}
	for i, option := range p.options {
		buttons = append(buttons, nocki.Button(nocki.ButtonPrimary, fmt.Sprintf("%s · %d", option, counts[i]), "vote:"+id+":"+strconv.Itoa(i)))
	}
	controls := []nocki.Component{}
	if len(p.options) < 4 {
		controls = append(controls, nocki.Button(nocki.ButtonSecondary, "Suggest option", "suggest:"+id))
	}
	controls = append(controls, nocki.Button(nocki.ButtonDanger, "Close", "close:"+id))
	return nocki.MessageData{Content: text.String(), Components: []nocki.Component{nocki.Row(buttons...), nocki.Row(controls...)}}
}
