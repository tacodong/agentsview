// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";
import { render } from "@testing-library/svelte";
import { setLocale } from "../../i18n/index.js";
import { sessionCheckout, type CheckoutSource } from "../../utils/checkout.js";
import CheckoutLabel from "./CheckoutLabel.svelte";

/** The visible names, without the screen-reader labels. */
function visibleParts(container: HTMLElement): string[] {
  return [...container.querySelectorAll(".checkout-text")].map((el) => el.textContent ?? "");
}

function show(source: CheckoutSource, compact = false) {
  return render(CheckoutLabel, { checkout: sessionCheckout(source), compact });
}

describe("CheckoutLabel", () => {
  beforeEach(() => setLocale("en"));
  afterEach(() => (document.body.innerHTML = ""));

  it("shows the branch alone when the worktree only repeats it, with the folder in the tooltip", () => {
    const { container } = show({
      project: "web",
      cwd: "/r/web/.claude/worktrees/brave-otter",
      git_branch: "claude/brave-otter",
    });
    expect(visibleParts(container)).toEqual(["claude/brave-otter"]);
    expect(container.querySelector(".checkout")!.getAttribute("title")).toBe(
      [
        "Branch: claude/brave-otter",
        "Worktree: brave-otter (derived from the folder path)",
        "Folder: /r/web/.claude/worktrees/brave-otter",
      ].join("\n"),
    );
    expect(container.textContent).toContain("Branch");
  });

  it("names the worktree beside the branch when they differ", () => {
    const { container } = show({
      project: "web",
      cwd: "/r/web/.claude/worktrees/brave-otter",
      git_branch: "codex/monitor-core",
    });
    expect(visibleParts(container)).toEqual(["codex/monitor-core", "brave-otter"]);
  });

  it("keeps to the branch's last segment in compact rows", () => {
    const { container } = show(
      {
        project: "web",
        cwd: "/r/web/.claude/worktrees/brave-otter",
        git_branch: "codex/monitor-core",
      },
      true,
    );
    expect(visibleParts(container)).toEqual(["monitor-core"]);
  });

  it("shows a detached HEAD alone in compact rows and the worktree beside it in full", () => {
    const { container } = show(
      { project: "web", cwd: "/Users/dev/.codex/worktrees/a1b2/web", git_branch: "HEAD" },
      true,
    );
    expect(visibleParts(container)).toEqual(["detached HEAD"]);
    const full = show({
      project: "web",
      cwd: "/Users/dev/.codex/worktrees/a1b2/web",
      git_branch: "HEAD",
    });
    expect(visibleParts(full.container)).toEqual(["detached HEAD", "a1b2"]);
  });

  it("shows the worktree when no branch was recorded", () => {
    const { container } = show(
      { project: "web", cwd: "/Users/dev/.codex/worktrees/a1b2/web", git_branch: "" },
      true,
    );
    expect(visibleParts(container)).toEqual(["a1b2"]);
    expect(container.querySelector(".checkout")!.getAttribute("title")).toContain(
      "No branch recorded",
    );
  });

  it("renders nothing for a session with no branch or worktree", () => {
    const { container } = show({ project: "web", cwd: "/r/web", git_branch: "" });
    expect(container.querySelector(".checkout")).toBeNull();
  });
});
