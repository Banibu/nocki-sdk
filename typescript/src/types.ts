// Types of Nocki's public API, plus builders for components and responses.

export type OptionType = "string" | "integer" | "boolean" | "user" | "channel" | "role";

export interface CommandOption {
  name: string;
  description: string;
  type: OptionType;
  required?: boolean;
  /** A closed set of values (text or number). */
  choices?: string[];
  /** The bot suggests values while the user types (see InteractionServer.autocomplete). */
  autocomplete?: boolean;
}

export interface Command {
  id?: string;
  name: string;
  description: string;
  options?: CommandOption[];
  /** Permission bits required to run it. */
  required_permissions?: number;
  version?: number;
}

export interface User {
  id: string;
  username: string;
  display_name: string | null;
  nickname?: string | null;
  bot?: boolean;
}

export interface Message {
  id: string;
  channel_id?: string;
  server_id?: string;
  author: User;
  content: string;
  components?: Component[];
  created_at: string;
  edited_at?: string | null;
}

export interface Server {
  id: string;
  name: string;
  member_count: number;
}

export type ChannelType = "text" | "voice";

export interface Channel {
  id: string;
  name: string;
  type: ChannelType | string;
}

export interface Member {
  id: string;
  username: string;
  display_name?: string | null;
  nickname?: string | null;
  bot?: boolean;
  role_ids: string[];
}

export interface Role {
  id: string;
  name: string;
  color?: string;
  position: number;
  permissions: number;
  is_default?: boolean;
}

/* --- components ----------------------------------------------------------- */

export const ComponentType = { Row: 1, Button: 2, Select: 3, TextInput: 4 } as const;
export const ButtonStyle = { Primary: 1, Secondary: 2, Success: 3, Danger: 4, Link: 5 } as const;
export const InputStyle = { Short: 1, Paragraph: 2 } as const;

export interface SelectOption {
  label: string;
  value: string;
  description?: string;
  default?: boolean;
}

export interface Component {
  type: number;
  style?: number;
  label?: string;
  custom_id?: string;
  url?: string;
  disabled?: boolean;
  emoji?: string;
  placeholder?: string;
  options?: SelectOption[];
  min_values?: number;
  max_values?: number;
  required?: boolean;
  min_length?: number;
  max_length?: number;
  value?: string;
  components?: Component[];
}

/** Action row: up to 5 buttons, or one select menu, or (in a modal) one field. */
export const row = (...components: Component[]): Component => ({ type: ComponentType.Row, components });

/** A button that creates an interaction with customId. */
export const button = (style: number, label: string, customId: string): Component => ({
  type: ComponentType.Button,
  style,
  label,
  custom_id: customId,
});

/** A button that opens a URL without reaching the bot. */
export const linkButton = (label: string, url: string): Component => ({
  type: ComponentType.Button,
  style: ButtonStyle.Link,
  label,
  url,
});

/** Select menu. */
export const select = (customId: string, placeholder: string, options: SelectOption[]): Component => ({
  type: ComponentType.Select,
  custom_id: customId,
  placeholder,
  options,
});

/** Modal text field. */
export const textInput = (customId: string, label: string, style: number = InputStyle.Short, extra: Partial<Component> = {}): Component => ({
  type: ComponentType.TextInput,
  custom_id: customId,
  label,
  style,
  ...extra,
});

/* --- interactions --------------------------------------------------------- */

export const InteractionType = { Ping: 1, Command: 2, Component: 3, Autocomplete: 4, ModalSubmit: 5 } as const;
export const ResponseType = {
  Pong: 1,
  Message: 4,
  Deferred: 5,
  DeferredUpdate: 6,
  UpdateMessage: 7,
  Autocomplete: 8,
  Modal: 9,
} as const;

export interface InteractionOption {
  name: string;
  type: OptionType;
  value: unknown;
  /** Autocomplete only: the option being typed. */
  focused?: boolean;
}

export interface RawInteraction {
  type: number;
  id: string;
  token: string;
  application_id: string;
  server_id: string;
  channel_id: string;
  user: User;
  data: {
    id?: string;
    name?: string;
    version?: number;
    options?: InteractionOption[];
    resolved?: { users?: Record<string, User>; channels?: Record<string, Channel>; roles?: Record<string, { id: string; name: string }> };
    custom_id?: string;
    component_type?: number;
    values?: string[];
    components?: { custom_id: string; value: string }[];
  };
  /** On a click: the button's message. */
  message?: Message;
}

/** A delivery from Nocki, with shortcuts to read the options. */
export class Interaction {
  constructor(readonly raw: RawInteraction) {}

  get type() {
    return this.raw.type;
  }
  get token() {
    return this.raw.token;
  }
  get serverId() {
    return this.raw.server_id;
  }
  get channelId() {
    return this.raw.channel_id;
  }
  get user() {
    return this.raw.user;
  }
  get data() {
    return this.raw.data;
  }
  get customId() {
    return this.raw.data.custom_id ?? "";
  }
  get values() {
    return this.raw.data.values ?? [];
  }

  private option(name: string) {
    return this.raw.data.options?.find((option) => option.name === name);
  }

  /** Text, or the id of a user, channel or role. Empty when absent. */
  string(name: string): string {
    const value = this.option(name)?.value;
    return value === undefined || value === null ? "" : String(value);
  }

  /** Number; undefined when absent. */
  int(name: string): number | undefined {
    const value = this.option(name)?.value;
    if (value === undefined || value === null || value === "") return undefined;
    const number = Number(value);
    return Number.isInteger(number) ? number : undefined;
  }

  /** Yes or no (false when absent). */
  bool(name: string): boolean {
    return this.option(name)?.value === true;
  }

  /** In autocomplete: the option being typed and what it holds so far. */
  focused(): { name: string; value: string } {
    const option = this.raw.data.options?.find((item) => item.focused);
    return { name: option?.name ?? "", value: option ? String(option.value ?? "") : "" };
  }

  /** What was filled in a modal field. */
  modalValue(customId: string): string {
    return this.raw.data.components?.find((field) => field.custom_id === customId)?.value ?? "";
  }
}

/* --- responses ------------------------------------------------------------ */

export interface MessageData {
  content?: string;
  /** Only the caller sees it (interaction responses only). */
  ephemeral?: boolean;
  /** Absent leaves them alone; an empty list removes all components. */
  components?: Component[];
}

export interface Response {
  type: number;
  data?: unknown;
}

export interface Modal {
  custom_id: string;
  title: string;
  components: Component[];
}

export interface Choice {
  name: string;
  value: string | number;
}

/** A message in the channel, as the bot. */
export const reply = (data: MessageData): Response => ({ type: ResponseType.Message, data });
/** Text in the channel. */
export const text = (content: string): Response => reply({ content });
/** Only to the caller. */
export const ephemeral = (content: string): Response => reply({ content, ephemeral: true });
/** Answer later: the caller sees "<bot> is typing"; use client.followUp within 15 min. */
export const deferReply = (): Response => ({ type: ResponseType.Deferred });
/** Acknowledges a click without sending or changing anything. */
export const deferUpdate = (): Response => ({ type: ResponseType.DeferredUpdate });
/** Edits the message whose button was clicked. */
export const update = (data: MessageData): Response => ({ type: ResponseType.UpdateMessage, data });
/** Opens a form. */
export const showModal = (modal: Modal): Response => ({ type: ResponseType.Modal, data: modal });
/** Autocomplete suggestions (up to 25). */
export const suggest = (...choices: Choice[]): Response => ({
  type: ResponseType.Autocomplete,
  data: { choices: choices.slice(0, 25) },
});
