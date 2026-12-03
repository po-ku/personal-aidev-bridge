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
    const toolBlock = screen.getByTestId("tool-block") as HTMLDetailsElement;
    expect(toolBlock.open).toBe(false);
    expect(screen.getByText("ツール: read_file")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("一時的なエラー");
    expect(screen.getByTestId("chat-usage")).toHaveTextContent("in=12 / out=34");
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
});
