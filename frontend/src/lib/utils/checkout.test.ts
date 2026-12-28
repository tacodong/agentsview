import { describe, expect, it } from "vite-plus/test";
import {
  checkoutKey,
  distinctFolderName,
  sessionCheckout,
  worktreeRepeatsBranch,
} from "./checkout.js";

describe("sessionCheckout", () => {
  it.each([
    {
      name: "Claude Code worktree",
      project: "web",
      cwd: "/work/acme/web/.claude/worktrees/brave-otter-1a2b3c",
      branch: "claude/brave-otter-1a2b3c",
      want: {
        branch: "claude/brave-otter-1a2b3c",
        detached: false,
        worktree: "brave-otter-1a2b3c",
      },
    },
    {
      name: "folder inside a Claude Code worktree",
      project: "web",
      cwd: "/work/acme/web/.claude/worktrees/brave-otter/frontend",
      branch: "claude/brave-otter",
      want: { branch: "claude/brave-otter", detached: false, worktree: "brave-otter" },
    },
    {
      name: "Claude Code worktree inside another worktree names the inner one",
      project: "web",
      cwd: "/work/wt/acme/web/search/.claude/worktrees/calm-fox",
      branch: "claude/calm-fox",
      want: { branch: "claude/calm-fox", detached: false, worktree: "calm-fox" },
    },
    {
      name: "Codex worktree on a detached HEAD",
      project: "web",
      cwd: "/Users/dev/.codex/worktrees/a1b2/web",
      branch: "HEAD",
      want: { branch: "", detached: true, worktree: "a1b2" },
    },
    {
      name: "Codex worktree folder without the repository below it",
      project: "a1b2",
      cwd: "/Users/dev/.codex/worktrees/a1b2",
      branch: "",
      want: { branch: "", detached: false, worktree: "" },
    },
    {
      name: "Superset worktree",
      project: "web",
      cwd: "/Users/dev/.superset/worktrees/web/fix-nav",
      branch: "fix-nav",
      want: { branch: "fix-nav", detached: false, worktree: "fix-nav" },
    },
    {
      name: ".worktrees folder inside the repository",
      project: "web",
      cwd: "/r/web/.worktrees/trace-context/src",
      branch: "",
      want: { branch: "", detached: false, worktree: "trace-context" },
    },
    {
      name: "checkout folder named after its branch",
      project: "web",
      cwd: "/work/worktrees/acme/web/sports-hub",
      branch: "codex/sports-hub",
      want: { branch: "codex/sports-hub", detached: false, worktree: "sports-hub" },
    },
    {
      name: "repo.branch sibling checkout",
      project: "web",
      cwd: "/work/web.fix-login",
      branch: "fix-login",
      want: { branch: "fix-login", detached: false, worktree: "web.fix-login" },
    },
    {
      name: "main checkout",
      project: "web",
      cwd: "/work/web",
      branch: "main",
      want: { branch: "main", detached: false, worktree: "" },
    },
    {
      name: "subfolder named like a default branch",
      project: "web",
      cwd: "/work/web/dev",
      branch: "dev",
      want: { branch: "dev", detached: false, worktree: "" },
    },
    {
      name: "repository folder whose name matches the branch",
      project: "sports_hub",
      cwd: "/work/sports-hub",
      branch: "feature/sports-hub",
      want: { branch: "feature/sports-hub", detached: false, worktree: "" },
    },
    {
      name: "subfolder with an unrelated branch",
      project: "web",
      cwd: "/work/web/frontend",
      branch: "feature/login",
      want: { branch: "feature/login", detached: false, worktree: "" },
    },
    {
      name: "Windows Claude Code worktree",
      project: "web",
      cwd: "C:\\src\\web\\.claude\\worktrees\\quick-owl",
      branch: "claude/quick-owl",
      want: { branch: "claude/quick-owl", detached: false, worktree: "quick-owl" },
    },
    {
      name: "nothing recorded",
      project: "web",
      cwd: undefined,
      branch: undefined,
      want: { branch: "", detached: false, worktree: "" },
    },
  ])("$name", ({ project, cwd, branch, want }) => {
    const got = sessionCheckout({ project, cwd, git_branch: branch });
    expect({ branch: got.branch, detached: got.detached, worktree: got.worktree }).toEqual(want);
    expect(got.repository).toBe(project);
    expect(got.folder).toBe(cwd ?? "");
  });
});

describe("worktreeRepeatsBranch", () => {
  it.each([
    { cwd: "/r/web/.claude/worktrees/brave-otter", branch: "claude/brave-otter", want: true },
    { cwd: "/r/web.fix-login", branch: "fix-login", want: true },
    { cwd: "/r/web/.claude/worktrees/brave-otter", branch: "codex/monitor-core", want: false },
    { cwd: "/Users/dev/.codex/worktrees/a1b2/web", branch: "HEAD", want: false },
    { cwd: "/r/web", branch: "main", want: false },
  ])("$cwd on $branch -> $want", ({ cwd, branch, want }) => {
    expect(
      worktreeRepeatsBranch(sessionCheckout({ project: "web", cwd, git_branch: branch })),
    ).toBe(want);
  });
});

describe("checkoutKey", () => {
  it("prefers the worktree, then the branch, then the folder", () => {
    expect(
      checkoutKey(
        sessionCheckout({
          project: "web",
          cwd: "/r/web/.claude/worktrees/brave-otter",
          git_branch: "claude/brave-otter",
        }),
      ),
    ).toBe("worktree:brave-otter");
    expect(
      checkoutKey(sessionCheckout({ project: "web", cwd: "/r/web", git_branch: "main" })),
    ).toBe("branch:main");
    expect(
      checkoutKey(sessionCheckout({ project: "web", cwd: "/r/web", git_branch: "HEAD" })),
    ).toBe("folder:/r/web");
  });
});

describe("distinctFolderName", () => {
  it.each([
    { project: "agent_integrations", cwd: "/r/agent-integrations", want: "" },
    { project: "web", cwd: "/r/web/frontend", want: "frontend" },
    { project: "web", cwd: "/r/web/.claude/worktrees/brave-otter", want: "" },
    { project: "web", cwd: "", want: "" },
  ])("$cwd in $project -> '$want'", ({ project, cwd, want }) => {
    expect(distinctFolderName(sessionCheckout({ project, cwd }))).toBe(want);
  });
});
