package nocki

// CommandBuilder constructs a slash Command fluently.
type CommandBuilder struct {
	cmd Command
}

// NewCommand starts building a slash command.
func NewCommand(name, description string) *CommandBuilder {
	return &CommandBuilder{cmd: Command{Name: name, Description: description, Options: []CommandOption{}}}
}

// Option adds an option to the command.
func (b *CommandBuilder) Option(opt CommandOption) *CommandBuilder {
	b.cmd.Options = append(b.cmd.Options, opt)
	return b
}

// StringOption adds a string option.
func (b *CommandBuilder) StringOption(name, description string, required bool) *CommandBuilder {
	return b.Option(CommandOption{Name: name, Description: description, Type: OptionString, Required: required})
}

// IntOption adds an integer option.
func (b *CommandBuilder) IntOption(name, description string, required bool) *CommandBuilder {
	return b.Option(CommandOption{Name: name, Description: description, Type: OptionInteger, Required: required})
}

// BoolOption adds a boolean option.
func (b *CommandBuilder) BoolOption(name, description string, required bool) *CommandBuilder {
	return b.Option(CommandOption{Name: name, Description: description, Type: OptionBoolean, Required: required})
}

// UserOption adds a user mention option.
func (b *CommandBuilder) UserOption(name, description string, required bool) *CommandBuilder {
	return b.Option(CommandOption{Name: name, Description: description, Type: OptionUser, Required: required})
}

// ChannelOption adds a channel option.
func (b *CommandBuilder) ChannelOption(name, description string, required bool) *CommandBuilder {
	return b.Option(CommandOption{Name: name, Description: description, Type: OptionChannel, Required: required})
}

// RoleOption adds a role option.
func (b *CommandBuilder) RoleOption(name, description string, required bool) *CommandBuilder {
	return b.Option(CommandOption{Name: name, Description: description, Type: OptionRole, Required: required})
}

// RequiredPermissions sets the permission bits required to invoke the command.
func (b *CommandBuilder) RequiredPermissions(bits ...uint64) *CommandBuilder {
	b.cmd.RequiredPermissions = CombinePermissions(bits...)
	return b
}

// Build returns the finished Command.
func (b *CommandBuilder) Build() Command {
	return b.cmd
}

// MessageBuilder constructs a MessageData payload fluently.
type MessageBuilder struct {
	data MessageData
}

// NewMessage starts building a message payload.
func NewMessage(content string) *MessageBuilder {
	return &MessageBuilder{data: MessageData{Content: content}}
}

// Ephemeral marks the response as visible only to the caller.
func (b *MessageBuilder) Ephemeral() *MessageBuilder {
	b.data.Ephemeral = true
	return b
}

// AddRow appends an action row of components.
func (b *MessageBuilder) AddRow(children ...Component) *MessageBuilder {
	b.data.Components = append(b.data.Components, Row(children...))
	return b
}

// ClearComponents explicitly strips all components on edit/update.
func (b *MessageBuilder) ClearComponents() *MessageBuilder {
	b.data.Components = []Component{}
	return b
}

// Build returns the finished MessageData.
func (b *MessageBuilder) Build() MessageData {
	return b.data
}

// ModalBuilder constructs an interaction Modal fluently.
type ModalBuilder struct {
	modal Modal
}

// NewModal starts building a modal form.
func NewModal(customID, title string) *ModalBuilder {
	return &ModalBuilder{modal: Modal{CustomID: customID, Title: title}}
}

// ShortField appends a single-line text input row.
func (b *ModalBuilder) ShortField(customID, label string, required bool) *ModalBuilder {
	req := required
	field := TextInput(customID, label, InputShort)
	field.Required = &req
	b.modal.Components = append(b.modal.Components, Row(field))
	return b
}

// ParagraphField appends a multi-line text input row.
func (b *ModalBuilder) ParagraphField(customID, label string, required bool) *ModalBuilder {
	req := required
	field := TextInput(customID, label, InputParagraph)
	field.Required = &req
	b.modal.Components = append(b.modal.Components, Row(field))
	return b
}

// Build returns the finished Modal.
func (b *ModalBuilder) Build() Modal {
	return b.modal
}
