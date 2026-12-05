import { afterEach, describe, expect, it } from "vitest";
import { clearLaunchParamsFromHistory, parseLaunchParams } from "./launchParams";

describe("launchParams", () => {
  afterEach(() => {
    window.history.replaceState({}, "", "/");
  });

  it("parses work_dir and session from search", () => {
    expect(parseLaunchParams("?work_dir=%2Fws-a&session=S1")).toEqual({
      workDir: "/ws-a",
      sessionId: "S1",
    });
    expect(parseLaunchParams("work_dir=/ws-a&session=S1")).toEqual({
      workDir: "/ws-a",
      sessionId: "S1",
    });
  });

  it("treats empty values as null", () => {
    expect(parseLaunchParams("?session=S1")).toEqual({
      workDir: null,
      sessionId: "S1",
    });
    expect(parseLaunchParams("?work_dir=&session=")).toEqual({
      workDir: null,
      sessionId: null,
    });
  });

  it("clears search via replaceState", () => {
    window.history.replaceState({}, "", "/?work_dir=%2Fws-a&session=S1");
    clearLaunchParamsFromHistory();
    expect(window.location.search).toBe("");
    expect(window.location.pathname).toBe("/");
  });
});
