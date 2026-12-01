import type { Meta, StoryObj } from "@storybook/html-vite";
import { button } from "../../web/src/components/button";
import {
  area,
  choice,
  field,
  labeledField,
  setFieldError,
} from "../../web/src/components/input";
import { m, setLocale, setText } from "../../web/src/i18n";
import { bilingual, fixture, group, validationCopy } from "./fixtures";

const meta = { title: "Components/Input" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Controls: Story = {
  render() {
    const { root } = fixture(bilingual("Native fields", "原生表单字段"));
    const row = () => group(root, "story-field");
    const validation = validationCopy();
    const name = field(m("Device name"), row(), "text", {
      help: validation.help,
    });
    button(row(), bilingual("Validate device name", "验证设备名称"), {
      variant: "secondary",
      action() {
        if (!name.value.trim()) setFieldError(name, validation.error);
      },
    }).dataset.testid = "validate";
    field(bilingual("Passphrase", "口令"), row(), "password").dataset.testid =
      "password";
    area(m("Text to save"), row(), {
      help: m("UTF-8 text, up to 1 MiB."),
    }).dataset.testid = "text";
    choice(bilingual("Remember this device", "记住此设备"), row());

    const type = document.createElement("select");
    type.append(new Option("", "mobile"), new Option("", "desktop"));
    setText(type.options[0], bilingual("Mobile", "移动设备"));
    setText(type.options[1], bilingual("Desktop", "桌面设备"));
    labeledField(
      row(),
      bilingual("Device type", "设备类型"),
      type,
    ).dataset.testid = "device-type";

    const file = field(bilingual("Text file", "文本文件"), row(), "file");
    file.accept = ".txt,text/plain";
    file.dataset.testid = "file";
    const output = area(bilingual("Read-only preview", "只读预览"), row());
    output.readOnly = true;
    output.value = "Sample text";
    output.dataset.testid = "read-only";
    const disabled = field(bilingual("Unavailable field", "不可用字段"), row());
    disabled.disabled = true;
    disabled.dataset.testid = "disabled";

    const language = document.createElement("select");
    language.append(
      new Option("English", "en"),
      new Option("简体中文", "zh-CN"),
    );
    language.options[0].lang = "en";
    language.options[1].lang = "zh-CN";
    language.value = document.documentElement.lang;
    language.onchange = () => setLocale(language.value);
    labeledField(
      row(),
      bilingual("Preview language", "预览语言"),
      language,
    ).dataset.testid = "language";
    return root;
  },
};
