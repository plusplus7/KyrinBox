import type { Meta, StoryObj } from "@storybook/html-vite";
import { button } from "../src/components/button";
import {
  area,
  choice,
  field,
  labeledField,
  setFieldError,
} from "../src/components/input";
import { bilingual, bindLocaleSelect, setText } from "../src/i18n";
import { canvas, group, validationCopy } from "./examples";

const meta = { title: "Components/Input" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

function hasProjectName(value: string) {
  return value.trim().length > 0;
}

export const Controls: Story = {
  render() {
    const { root } = canvas(bilingual("Native fields", "原生表单字段"));
    const row = () => group(root, "story-field");
    const validation = validationCopy();
    const name = field(bilingual("Project name", "项目名称"), row(), "text", {
      help: validation.help,
      clearErrorWhen: hasProjectName,
    });
    button(row(), bilingual("Validate project name", "验证项目名称"), {
      variant: "secondary",
      action() {
        if (!hasProjectName(name.value)) setFieldError(name, validation.error);
      },
    }).dataset.testid = "validate";
    field(bilingual("Passphrase", "口令"), row(), "password").dataset.testid =
      "password";
    area(bilingual("Notes", "备注"), row(), {
      help: bilingual("Add context for this example.", "为此示例添加说明。"),
    }).dataset.testid = "text";
    choice(bilingual("Include notes", "包含备注"), row());

    const type = document.createElement("select");
    type.append(new Option("", "draft"), new Option("", "final"));
    setText(type.options[0], bilingual("Draft", "草稿"));
    setText(type.options[1], bilingual("Final", "定稿"));
    labeledField(
      row(),
      bilingual("Document status", "文档状态"),
      type,
    ).dataset.testid = "document-status";

    const file = field(bilingual("Text file", "文本文件"), row(), "file");
    file.accept = ".txt,text/plain";
    file.dataset.testid = "file";
    const output = area(bilingual("Read-only preview", "只读预览"), row());
    output.readOnly = true;
    output.value = "Alpha 123";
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
    bindLocaleSelect(language);
    labeledField(
      row(),
      bilingual("Preview language", "预览语言"),
      language,
    ).dataset.testid = "language";
    return root;
  },
};
