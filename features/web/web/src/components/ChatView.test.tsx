import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { SessionInfo } from "../api/client";
import { ChatMessage } from "../api/sessions";
import { ChatView } from "./ChatView";

const sampleSession: SessionInfo = {
  id: "S1",
  agent_name: "cursor",
  status: "active",
  work_dir: "/ws-a",
};

describe("ChatView", () => {
  it("renders messages, collapsible tool blocks, error alert, and usage", () => {
    const messages: ChatMessage[] = [
      { id: "1", role: "user", content: "ファイルを読んで" },
      {
        id: "2",
        role: "assistant",
        content: "確認しました",
        tools: [{ id: "t1", name: "read_file", input: '{"path":"a.go"}', output: "package main" }],
      },
    ];

    render(
      <ChatView
        session={sampleSession}
        messages={messages}
        streaming={false}
        error="一時的なエラー"
        usage={{ input_tokens: 12, output_tokens: 34 }}
        onSend={vi.fn()}
        onCancel={vi.fn()}
      />,
    );

    expect(screen.getByText("ファイルを読んで")).toBeInTheDocument();
    expect(screen.getByText("確認しました")).toBeInTheDocument();
    expect(screen.getAllByTestId("chat-message-body")[1].className).toContain("chat-message-body");
    const toolBlock = screen.getByTestId("tool-block") as HTMLDetailsElement;
    expect(toolBlock.open).toBe(false);
    expect(screen.getByText("ツール: read_file")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("一時的なエラー");
    expect(screen.getByTestId("chat-usage")).toHaveTextContent("in=12 / out=34");
  });

  it("keeps newlines in assistant message text content", () => {
    render(
      <ChatView
        session={sampleSession}
        messages={[
          {
            id: "a1",
            role: "assistant",
            content: "- `a.go`\n- `b.go`\n- `c.go`",
          },
        ]}
        streaming={false}
        error={null}
        usage={null}
        onSend={vi.fn()}
        onCancel={vi.fn()}
      />,
    );

    const body = screen.getByTestId("chat-message-body");
    expect(body.textContent).toBe("- `a.go`\n- `b.go`\n- `c.go`");
    expect(body).toHaveClass("chat-message-body");
  });

  it("calls onSend when submitting a message and shows cancel button while streaming", () => {
    const onSend = vi.fn();
    const onCancel = vi.fn();

    const { rerender } = render(
      <ChatView
        session={sampleSession}
        messages={[]}
        streaming={false}
        error={null}
        usage={null}
        onSend={onSend}
        onCancel={onCancel}
      />,
    );

    fireEvent.change(screen.getByTestId("chat-input"), { target: { value: "こんにちは" } });
    fireEvent.click(screen.getByTestId("chat-send"));
    expect(onSend).toHaveBeenCalledWith("こんにちは");

    rerender(
      <ChatView
        session={sampleSession}
        messages={[]}
        streaming={true}
        error={null}
        usage={null}
        onSend={onSend}
        onCancel={onCancel}
      />,
    );

    expect(screen.queryByTestId("chat-send")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("chat-cancel"));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it("keeps Enter as newline; Ctrl+Enter sends multiline text", () => {
    const onSend = vi.fn();

    render(
      <ChatView
        session={sampleSession}
        messages={[]}
        streaming={false}
        error={null}
        usage={null}
        onSend={onSend}
        onCancel={vi.fn()}
      />,
    );

    const input = screen.getByTestId("chat-input") as HTMLTextAreaElement;
    expect(input.tagName).toBe("TEXTAREA");

    fireEvent.change(input, { target: { value: "一行目\n二行目" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onSend).not.toHaveBeenCalled();
    expect(input.value).toBe("一行目\n二行目");

    fireEvent.keyDown(input, { key: "Enter", ctrlKey: true });
    expect(onSend).toHaveBeenCalledWith("一行目\n二行目");
    expect(input.value).toBe("");
  });
});
