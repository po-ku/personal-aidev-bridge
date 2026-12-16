import { render, screen, waitFor } from "@testing-library/react";
import mermaid from "mermaid";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MermaidBlock } from "./MermaidBlock";

vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn() },
}));

const initializeMock = vi.mocked(mermaid.initialize);
const renderMock = vi.mocked(mermaid.render);

function setMatchMedia(matches: boolean | null) {
  if (matches === null) {
    delete (window as unknown as { matchMedia?: unknown }).matchMedia;
    return;
  }
  Object.defineProperty(window, "matchMedia", {
    configurable: true,
    writable: true,
    value: vi.fn().mockReturnValue({ matches }),
  });
}

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

describe("MermaidBlock", () => {
  beforeEach(() => {
    initializeMock.mockReset();
    renderMock.mockReset();
    setMatchMedia(null);
  });

  afterEach(() => {
    setMatchMedia(null);
  });

  it("renders the svg returned by mermaid with strict security", async () => {
    renderMock.mockResolvedValue({ svg: "<svg data-x='1'></svg>", diagramType: "flowchart" });
    render(<MermaidBlock source={"flowchart LR; A-->B"} />);

    expect(screen.getByTestId("mermaid-pending")).toBeInTheDocument();
    const diagram = await screen.findByTestId("mermaid-diagram");
    expect(diagram.querySelector("svg[data-x='1']")).not.toBeNull();
    expect(initializeMock).toHaveBeenCalledWith(
      expect.objectContaining({ startOnLoad: false, securityLevel: "strict" }),
    );
    expect(renderMock).toHaveBeenCalledWith(expect.stringMatching(/^mermaid-\d+$/), "flowchart LR; A-->B");
  });

  it("shows an error with the source when mermaid rejects", async () => {
    renderMock.mockRejectedValue(new Error("Parse error on line 2\nExpecting X"));
    render(<MermaidBlock source={"flowchart LR; A--"} />);

    const err = await screen.findByTestId("mermaid-error");
    expect(err).toHaveAttribute("role", "alert");
    expect(err).toHaveTextContent("Mermaid の描画に失敗しました");
    expect(err).toHaveTextContent("Parse error on line 2");
    expect(err).not.toHaveTextContent("Expecting X");
    expect(err.querySelector("code")?.textContent).toBe("flowchart LR; A--");
    expect(screen.queryByTestId("mermaid-diagram")).not.toBeInTheDocument();
  });

  it.each([
    [true, "dark"],
    [false, "default"],
    [null, "default"],
  ] as const)("uses theme for prefers-dark=%s", async (matches, theme) => {
    setMatchMedia(matches);
    renderMock.mockResolvedValue({ svg: "<svg></svg>", diagramType: "flowchart" });
    render(<MermaidBlock source="flowchart LR; A-->B" />);
    await screen.findByTestId("mermaid-diagram");
    expect(initializeMock).toHaveBeenCalledWith(expect.objectContaining({ theme }));
  });

  it("serializes concurrent renders", async () => {
    const first = deferred<{ svg: string; diagramType: string }>();
    renderMock
      .mockImplementationOnce(() => first.promise)
      .mockResolvedValueOnce({ svg: "<svg id='second'></svg>", diagramType: "flowchart" });

    render(
      <>
        <MermaidBlock source="graph TD; A-->B" />
        <MermaidBlock source="graph TD; C-->D" />
      </>,
    );

    await waitFor(() => expect(renderMock).toHaveBeenCalledTimes(1));
    // Give the second block a chance to (incorrectly) start.
    await new Promise((r) => setTimeout(r, 20));
    expect(renderMock).toHaveBeenCalledTimes(1);

    first.resolve({ svg: "<svg id='first'></svg>", diagramType: "flowchart" });
    await waitFor(() => expect(renderMock).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.getAllByTestId("mermaid-diagram")).toHaveLength(2));
  });

  it("removes mermaid's temporary DOM node on success and on failure", async () => {
    const ids: string[] = [];
    renderMock.mockImplementation(async (id: string) => {
      ids.push(id);
      const tmp = document.createElement("div");
      tmp.id = `d${id}`;
      document.body.appendChild(tmp);
      if (ids.length === 2) {
        throw new Error("boom");
      }
      return { svg: "<svg></svg>", diagramType: "flowchart" };
    });

    render(<MermaidBlock source="graph TD; A-->B" />);
    await screen.findByTestId("mermaid-diagram");
    expect(document.getElementById(`d${ids[0]}`)).toBeNull();

    render(<MermaidBlock source="graph TD; X-->Y" />);
    await screen.findByTestId("mermaid-error");
    expect(document.getElementById(`d${ids[1]}`)).toBeNull();
  });

  it("does not update state after unmount", async () => {
    const pending = deferred<{ svg: string; diagramType: string }>();
    renderMock.mockImplementation(() => pending.promise);
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    const { unmount } = render(<MermaidBlock source="graph TD; A-->B" />);
    await waitFor(() => expect(renderMock).toHaveBeenCalled());
    unmount();
    pending.resolve({ svg: "<svg></svg>", diagramType: "flowchart" });
    await new Promise((r) => setTimeout(r, 20));
    expect(errorSpy).not.toHaveBeenCalled();
    errorSpy.mockRestore();
  });
});
