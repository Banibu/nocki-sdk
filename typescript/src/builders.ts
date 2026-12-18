// Fluent builders and permission bit helpers for Nocki bots.
import {
  ButtonStyle,
  InputStyle,
  button,
  linkButton,
  row,
  select,
  textInput,
  type Command,
  type CommandOption,
  type Component,
  type MessageData,
  type Modal,
  type OptionType,
  type SelectOption,
} from "./types.js";

/** Permission bit flags used in install URLs, role permissions, and command restrictions. */
export const Permissions = {
  ServerManage: 1 << 0,
  MemberKick: 1 << 3,
  MemberBan: 1 << 4,
  RoleManage: 1 << 5,
  ChannelCreate: 1 << 6,
  ChannelManage: 1 << 7,
  ChannelDelete: 1 << 8,
  ChannelRead: 1 << 9,
  ChannelWrite: 1 << 10,
  MessageSend: 1 << 11,
  MessageManage: 1 << 12,
  /** Combines multiple permission bits into a single mask. */
  combine: (...bits: number[]): number => bits.reduce((acc, bit) => acc | bit, 0),
  /** Checks whether a permission mask includes a given bit. */
  has: (mask: number, bit: number): boolean => (mask & bit) === bit,
} as const;

export interface OptionExtras {
  required?: boolean;
  choices?: string[];
  autocomplete?: boolean;
}

/** Fluent builder for slash commands. */
export class CommandBuilder {
  private readonly cmd: Command;

  constructor(name: string, description: string) {
    this.cmd = { name, description, options: [] };
  }

  option(name: string, description: string, type: OptionType = "string", extras: OptionExtras = {}): this {
    const opt: CommandOption = { name, description, type, ...extras };
    this.cmd.options!.push(opt);
    return this;
  }

  stringOption(name: string, description: string, extras: OptionExtras = {}): this {
    return this.option(name, description, "string", extras);
  }

  intOption(name: string, description: string, extras: OptionExtras = {}): this {
    return this.option(name, description, "integer", extras);
  }

  boolOption(name: string, description: string, extras: OptionExtras = {}): this {
    return this.option(name, description, "boolean", extras);
  }

  userOption(name: string, description: string, required = false): this {
    return this.option(name, description, "user", { required });
  }

  channelOption(name: string, description: string, required = false): this {
    return this.option(name, description, "channel", { required });
  }

  roleOption(name: string, description: string, required = false): this {
    return this.option(name, description, "role", { required });
  }

  requiredPermissions(...bits: number[]): this {
    this.cmd.required_permissions = Permissions.combine(...bits);
    return this;
  }

  build(): Command {
    return { ...this.cmd, options: [...(this.cmd.options ?? [])] };
  }
}

/** Fluent builder for messages with text, ephemeral flag, and action rows. */
export class MessageBuilder {
  private data: MessageData = {};
  private rows: Component[] = [];
  private clearAllComponents = false;

  content(text: string): this {
    this.data.content = text;
    return this;
  }

  ephemeral(flag = true): this {
    this.data.ephemeral = flag;
    return this;
  }

  addRow(...components: Component[]): this {
    this.rows.push(row(...components));
    this.clearAllComponents = false;
    return this;
  }

  addButtons(...buttons: Array<{ label: string; customId?: string; url?: string; style?: number }>): this {
    const built = buttons.map((b) =>
      b.url ? linkButton(b.label, b.url) : button(b.style ?? ButtonStyle.Primary, b.label, b.customId ?? ""),
    );
    return this.addRow(...built);
  }

  addSelect(customId: string, placeholder: string, options: SelectOption[]): this {
    return this.addRow(select(customId, placeholder, options));
  }

  clearComponents(): this {
    this.rows = [];
    this.clearAllComponents = true;
    return this;
  }

  build(): MessageData {
    const out: MessageData = { ...this.data };
    if (this.clearAllComponents) {
      out.components = [];
    } else if (this.rows.length > 0) {
      out.components = this.rows;
    }
    return out;
  }
}

/** Fluent builder for interaction modals (forms). */
export class ModalBuilder {
  private readonly rows: Component[] = [];

  constructor(
    private readonly customId: string,
    private readonly title: string,
  ) {}

  shortField(customId: string, label: string, extra: Partial<Component> = {}): this {
    this.rows.push(row(textInput(customId, label, InputStyle.Short, extra)));
    return this;
  }

  paragraphField(customId: string, label: string, extra: Partial<Component> = {}): this {
    this.rows.push(row(textInput(customId, label, InputStyle.Paragraph, extra)));
    return this;
  }

  build(): Modal {
    return {
      custom_id: this.customId,
      title: this.title,
      components: this.rows,
    };
  }
}
