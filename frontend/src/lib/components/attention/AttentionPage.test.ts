// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { mount, unmount } from "svelte";
import { setLocale } from "../../i18n/index.js";
import type { AttentionItem, AttentionReport } from "../../api/attention.js";

const mocks = vi.hoisted(() => ({
  getAttention: vi.fn(),
  getVikunjaLinks: vi.fn(),
  navigateToSession: vi.fn(),
}));

vi.mock("../../api/attention.js", () => ({ getAttention: mocks.getAttention }));
vi.mock("../../api/vikunja.js", () => ({ getVikunjaLinks: mocks.getVikunjaLinks }));

vi.mock("../../stores/router.svelte.js", () => ({
  router: {
    buildSessionHref: (id: string) => `/sessions/${id}`,
    navigateToSession: mocks.navigateToSession,
  },
}));

// @ts-ignore
import AttentionPage from "./AttentionPage.svelte";

const STORAGE_KEY = "agentsview-attention-reviewed";

function item(overrides: Partial<AttentionItem>): AttentionItem {
  return {
    session_id: "claude:s1",
    agent: "claude",
    project: "demo-app",
    machine: "laptop",
    title: "Fix the flaky login test",
    kind: "finished",
    evidence: "confirmed",
    signal: "turn_complete",
    last_activity: "2026-03-02T11:50:00Z",
    quiet_minutes: 10,
    ...overrides,
  };
}

function report(items: AttentionItem[]): AttentionReport {
  return {
    generated_at: "2026-03-02T12:00:00Z",
    window_hours: 48,
    pending_after_minutes: 2,
    stalled_after_minutes: 30,
    truncated: false,
    items,
  };
}

const question = item({
  session_id: "codex:q1",
  agent: "codex",
  title: "Ship the release",
  kind: "question",
  signal: "request_user_input",
  detail: "Deploy to staging now or wait for review?",
  git_branch: "release-1.2",
});
const stalled = item({
  session_id: "claude:st1",
  title: "Run the build",
  kind: "stalled",
  evidence: "inferred",
  signal: "tool_call_pending",
  detail: "Bash",
  quiet_minutes: 45,
});
const finished = item({ detail: "The test passes now." });

function rows(): { heading: string; titles: string[] }[] {
  return [...document.querySelectorAll("section")].map((section) => ({
    heading: section.querySelector("h2")!.firstChild!.textContent!.trim(),
    titles: [...section.querySelectorAll("li a")].map((a) => a.textContent!.trim()),
  }));
}

function button(name: string): HTMLButtonElement {
  const found = [...document.querySelectorAll("button")].find(
    (b) => (b.getAttribute("aria-label") ?? b.textContent ?? "").trim() === name,
  );
  expect(found, name).toBeDefined();
  return found as HTMLButtonElement;
}

describe("AttentionPage", () => {
  let component: ReturnType<typeof mount> | undefined;

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getVikunjaLinks.mockResolvedValue({ base_url: "", titles: false, sessions: {} });
    localStorage.clear();
    setLocale("en");
  });

  afterEach(async () => {
    if (component) await unmount(component);
    component = undefined;
    document.body.innerHTML = "";
  });

  it("groups sessions by what they need, most urgent first, and labels the evidence", async () => {
    mocks.getAttention.mockResolvedValue(report([question, stalled, finished]));
    component = mount(AttentionPage, { target: document.body });

    await vi.waitFor(() => expect(document.querySelectorAll("section")).toHaveLength(3));
    expect(rows()).toEqual([
      { heading: "Asked you a question", titles: ["Ship the release"] },
      { heading: "Stalled mid-turn", titles: ["Run the build"] },
      { heading: "Finished its turn", titles: ["Fix the flaky login test"] },
    ]);
    const [q, s] = [...document.querySelectorAll("li")].map((li) => li.textContent ?? "");
    expect(q).toContain("Confirmed");
    expect(q).toContain("request_user_input in the last turn");
    expect(q).toContain("Deploy to staging now or wait for review?");
    expect(q).toContain("release-1.2");
    expect(s).toContain("Inferred");
    expect(s).toContain("Waiting on Bash");
    expect(document.body.textContent).toContain("last 48 hours");
  });

  it("groups by repository with sessions in one worktree together, and remembers the choice", async () => {
    const inWorktree = {
      project: "web",
      cwd: "/r/web/.claude/worktrees/brave-otter",
      git_branch: "claude/brave-otter",
    };
    mocks.getAttention.mockResolvedValue(
      report([
        item({
          ...inWorktree,
          session_id: "claude:a",
          title: "Wire the login form",
          kind: "question",
        }),
        item({
          session_id: "codex:b",
          project: "api",
          cwd: "/r/api",
          git_branch: "main",
          title: "Fix the API build",
          kind: "error",
        }),
        item({
          session_id: "claude:c",
          project: "web",
          cwd: "/r/web",
          git_branch: "main",
          title: "Bump deps",
          kind: "pending",
        }),
        item({
          ...inWorktree,
          session_id: "codex:d",
          title: "Review the login form",
          kind: "finished",
        }),
      ]),
    );
    component = mount(AttentionPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(4));

    button("Repository").click();
    await vi.waitFor(() => expect(rows().map((r) => r.heading)).toEqual(["web", "api"]));
    expect(rows()).toEqual([
      { heading: "web", titles: ["Wire the login form", "Review the login form", "Bump deps"] },
      { heading: "api", titles: ["Fix the API build"] },
    ]);
    const first = document.querySelector("li")!.textContent ?? "";
    expect(first).toContain("Asked you a question");
    expect(first).toContain("claude/brave-otter");
    expect(document.querySelector("li .checkout")!.getAttribute("title")).toContain(
      "Worktree: brave-otter (derived from the folder path)",
    );

    await unmount(component);
    component = mount(AttentionPage, { target: document.body });
    await vi.waitFor(() => expect(rows().map((r) => r.heading)).toEqual(["web", "api"]));
  });

  it("hides a reviewed session until it moves again", async () => {
    mocks.getAttention.mockResolvedValue(report([question, finished]));
    component = mount(AttentionPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(2));

    button("Mark reviewed: Fix the flaky login test").click();
    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(1));
    expect(JSON.parse(localStorage.getItem(STORAGE_KEY)!)).toEqual({
      "claude:s1": "2026-03-02T11:50:00Z",
    });

    // The mark survives a reload of the page.
    await unmount(component);
    component = mount(AttentionPage, { target: document.body });
    await vi.waitFor(() => expect(document.body.textContent).toContain("Show 1 reviewed"));
    expect(rows().map((r) => r.heading)).toEqual(["Asked you a question"]);

    // New activity after the mark brings the session back.
    await unmount(component);
    mocks.getAttention.mockResolvedValue(
      report([question, { ...finished, last_activity: "2026-03-02T11:58:00Z" }]),
    );
    component = mount(AttentionPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(2));
  });

  it("shows reviewed sessions on request", async () => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ "claude:s1": "2026-03-02T11:50:00Z" }));
    mocks.getAttention.mockResolvedValue(report([finished]));
    component = mount(AttentionPage, { target: document.body });

    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("Nothing needs you right now"),
    );
    document.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(1));
    expect(document.querySelector("li")!.textContent).toContain("Reviewed");
  });

  it("opens a session and marks it reviewed", async () => {
    mocks.getAttention.mockResolvedValue(report([question]));
    component = mount(AttentionPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelector("li a")).not.toBeNull());

    const link = document.querySelector<HTMLAnchorElement>("li a")!;
    expect(link.getAttribute("href")).toBe("/sessions/codex:q1");
    link.click();

    expect(mocks.navigateToSession).toHaveBeenCalledExactlyOnceWith("codex:q1");
    expect(JSON.parse(localStorage.getItem(STORAGE_KEY)!)).toEqual({
      "codex:q1": "2026-03-02T11:50:00Z",
    });
  });

  it("shows a failed first load with Retry instead of the empty state", async () => {
    mocks.getAttention
      .mockRejectedValueOnce(new Error("archive is busy"))
      .mockResolvedValueOnce(report([finished]));
    component = mount(AttentionPage, { target: document.body });

    const failure = await vi.waitFor(() => {
      const el = document.querySelector('[role="alert"]');
      expect(el).not.toBeNull();
      return el!;
    });
    expect(failure.textContent).toContain("archive is busy");
    expect(document.body.textContent).not.toContain("Nothing needs you right now");

    failure.querySelector<HTMLButtonElement>("button")!.click();
    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(1));
    expect(document.querySelector('[role="alert"]')).toBeNull();
  });

  it("ignores unreadable stored marks", async () => {
    localStorage.setItem(STORAGE_KEY, "{not json");
    mocks.getAttention.mockResolvedValue(report([finished]));
    component = mount(AttentionPage, { target: document.body });

    await vi.waitFor(() => expect(document.querySelectorAll("li")).toHaveLength(1));
  });

  it("shows the Vikunja tasks each session worked on", async () => {
    mocks.getAttention.mockResolvedValue(report([question, finished]));
    mocks.getVikunjaLinks.mockResolvedValue({
      base_url: "https://tasks.example.test",
      titles: true,
      sessions: {
        "codex:q1": [
          {
            task_id: 42,
            sources: ["agent"],
            url: "https://tasks.example.test/tasks/42",
            title: "Release checklist",
            done: false,
          },
        ],
      },
    });
    component = mount(AttentionPage, { target: document.body });

    await vi.waitFor(() =>
      expect(
        document.querySelector('a[href="https://tasks.example.test/tasks/42"]'),
      ).not.toBeNull(),
    );
    expect(mocks.getVikunjaLinks).toHaveBeenCalledWith(
      ["codex:q1", "claude:s1"],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
    const [q, f] = [...document.querySelectorAll("li")];
    const chip = q!.querySelector<HTMLAnchorElement>('a[target="_blank"]')!;
    expect(chip.textContent!.replace(/\s+/g, " ").trim()).toBe("#42 Release checklist");
    expect(chip.title).toBe("Open “Release checklist” (#42) in Vikunja");
    expect(f!.querySelector('a[target="_blank"]')).toBeNull();
  });
});
