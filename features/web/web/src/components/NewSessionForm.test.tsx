import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { NewSessionForm } from "./NewSessionForm";

describe("NewSessionForm", () => {
  it("defaults agent to cursor and sandbox to workspace-write", () => {
    const onCreate = vi.fn();
    render(
      <NewSessionForm disabled={false} agents={["cursor", "claudecode"]} onCreate={onCreate} />,
    );
    expect(screen.getByTestId("agent-select")).toHaveValue("cursor");
    expect(screen.getByTestId("sandbox-mode-select")).toHaveValue("workspace-write");
    expect(screen.getByRole("option", { name: "Cursor" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Claude Code" })).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(onCreate).toHaveBeenCalledWith("workspace-write", "cursor");
  });

  it("submits selected claudecode agent", () => {
    const onCreate = vi.fn();
    render(
      <NewSessionForm disabled={false} agents={["cursor", "claudecode"]} onCreate={onCreate} />,
    );
    fireEvent.change(screen.getByTestId("agent-select"), { target: { value: "claudecode" } });
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(onCreate).toHaveBeenCalledWith("workspace-write", "claudecode");
  });

  it("defaults to the first agent when cursor is absent", () => {
    const onCreate = vi.fn();
    render(<NewSessionForm disabled={false} agents={["claudecode"]} onCreate={onCreate} />);
    expect(screen.getByTestId("agent-select")).toHaveValue("claudecode");
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(onCreate).toHaveBeenCalledWith("workspace-write", "claudecode");
  });

  it("submits cursor when it is the only agent", () => {
    const onCreate = vi.fn();
    render(<NewSessionForm disabled={false} agents={["cursor"]} onCreate={onCreate} />);
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(onCreate).toHaveBeenCalledWith("workspace-write", "cursor");
  });

  it("disables agent, sandbox, and submit when disabled", () => {
    render(<NewSessionForm disabled agents={["cursor"]} onCreate={vi.fn()} />);
    expect(screen.getByTestId("agent-select")).toBeDisabled();
    expect(screen.getByTestId("sandbox-mode-select")).toBeDisabled();
    expect(screen.getByTestId("create-session-btn")).toBeDisabled();
  });
});
