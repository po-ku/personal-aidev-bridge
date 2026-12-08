import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { NewSessionForm } from "./NewSessionForm";

describe("NewSessionForm", () => {
  it("defaults sandbox mode to workspace-write and submits that value", () => {
    const onCreate = vi.fn();
    render(<NewSessionForm disabled={false} onCreate={onCreate} />);
    expect(screen.getByTestId("sandbox-mode-select")).toHaveValue("workspace-write");
    fireEvent.click(screen.getByTestId("create-session-btn"));
    expect(onCreate).toHaveBeenCalledWith("workspace-write");
  });
});
