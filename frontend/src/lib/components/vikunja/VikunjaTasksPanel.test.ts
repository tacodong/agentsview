// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { flushSync, mount, unmount } from "svelte";
import { setLocale } from "../../i18n/index.js";

const mocks = vi.hoisted(() => ({
  getVikunjaLinks: vi.fn(),
  getVikunjaTaskSessions: vi.fn(),
  patchLabels: vi.fn(),
  navigateToSession: vi.fn(),
}));

vi.mock("../../api/vikunja.js", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api/vikunja.js")>()),
  getVikunjaLinks: mocks.getVikunjaLinks,
  getVikunjaTaskSessions: mocks.getVikunjaTaskSessions,
}));
vi.mock("../../api/generated/sessions/sessions.js", () => ({
  patchApiV1SessionsByIdLabels: mocks.patchLabels,
}));
vi.mock("../../stores/router.svelte.js", () => ({
  router: {
    buildSessionHref: (id: string) => `/sessions/${id}`,
    navigateToSession: mocks.navigateToSession,
  },
}));

// @ts-ignore
import VikunjaTasksPanel from "./VikunjaTasksPanel.svelte";
import { vikunjaLinks } from "../../stores/vikunjaLinks.svelte.js";

const BASE = "https://tasks.example.test";
const agentTask = {
  task_id: 7,
  sources: ["agent"],
  url: `${BASE}/tasks/7`,
  title: "Release notes",
  done: true,
};
const manualTask = { task_id: 12, sources: ["manual"], url: `${BASE}/tasks/12` };

function links(sessions: Record<string, unknown[]>) {
  return { base_url: BASE, titles: true, sessions };
}

function button(name: string): HTMLButtonElement {
  const found = [...document.querySelectorAll("button")].find(
    (b) => (b.getAttribute("aria-label") ?? b.textContent ?? "").trim() === name,
  );
  expect(found, name).toBeDefined();
  return found as HTMLButtonElement;
}

function taskTexts(): string[] {
  return [...document.querySelectorAll(".vikunja-task-link")].map((a) =>
    a.textContent!.replace(/\s+/g, " ").trim(),
  );
}

describe("VikunjaTasksPanel", () => {
  let component: ReturnType<typeof mount> | undefined;
  let onLabelsChanged: ReturnType<typeof vi.fn<() => void>>;

  beforeEach(() => {
    vi.clearAllMocks();
    setLocale("en");
    onLabelsChanged = vi.fn<() => void>();
  });

  afterEach(async () => {
    if (component) await unmount(component);
    component = undefined;
    document.body.innerHTML = "";
  });

  async function show(sessionId: string, initial: Record<string, unknown[]>) {
    mocks.getVikunjaLinks.mockResolvedValueOnce(links(initial));
    await vikunjaLinks.load([sessionId], { force: true });
    component = mount(VikunjaTasksPanel, {
      target: document.body,
      props: { sessionId, onLabelsChanged },
    });
    flushSync();
  }

  it("links a task by number or URL as a session label", async () => {
    await show("s-add", { "s-add": [agentTask] });
    expect(taskTexts()).toEqual(["#7 Release notes"]);
    expect(document.querySelector(".vikunja-task-link")!.getAttribute("href")).toBe(
      `${BASE}/tasks/7`,
    );
    // An agent link cannot be removed by hand.
    expect(document.querySelector('button[aria-label^="Remove"]')).toBeNull();

    button("Link task").click();
    flushSync();
    const input = document.querySelector<HTMLInputElement>("input")!;

    input.value = "release notes";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    button("Link").click();
    flushSync();
    expect(document.querySelector('[role="alert"]')!.textContent).toContain(
      "Enter a task number, #number, or task URL",
    );
    expect(mocks.patchLabels).not.toHaveBeenCalled();

    mocks.patchLabels.mockResolvedValueOnce({});
    mocks.getVikunjaLinks.mockResolvedValueOnce(links({ "s-add": [agentTask, manualTask] }));
    input.value = `${BASE}/tasks/12`;
    input.dispatchEvent(new Event("input", { bubbles: true }));
    button("Link").click();

    await vi.waitFor(() => expect(taskTexts()).toEqual(["#7 Release notes", "#12"]));
    expect(mocks.patchLabels).toHaveBeenCalledExactlyOnceWith(
      { id: "s-add" },
      { add: ["vikunja=12"] },
    );
    expect(onLabelsChanged).toHaveBeenCalledOnce();
    expect(document.querySelector("input")).toBeNull();
  });

  it("removes a hand-made link", async () => {
    await show("s-remove", { "s-remove": [manualTask] });
    mocks.patchLabels.mockResolvedValueOnce({});
    mocks.getVikunjaLinks.mockResolvedValueOnce(links({}));

    button("Remove the hand-made link to task #12").click();

    await vi.waitFor(() => expect(taskTexts()).toEqual([]));
    expect(mocks.patchLabels).toHaveBeenCalledExactlyOnceWith(
      { id: "s-remove" },
      { remove: ["vikunja=12"] },
    );
  });

  it("keeps the links and shows the error when a change fails", async () => {
    await show("s-fail", { "s-fail": [manualTask] });
    mocks.patchLabels.mockRejectedValueOnce(new Error("archive is read-only"));

    button("Remove the hand-made link to task #12").click();

    await vi.waitFor(() =>
      expect(document.querySelector('[role="alert"]')?.textContent).toBe(
        "Could not change the link: archive is read-only",
      ),
    );
    expect(taskTexts()).toEqual(["#12"]);
    expect(onLabelsChanged).not.toHaveBeenCalled();
  });

  it("lists the task's sessions and opens another one", async () => {
    await show("s-current", { "s-current": [agentTask] });
    mocks.getVikunjaTaskSessions.mockResolvedValueOnce({
      base_url: BASE,
      task: { task_id: 7 },
      truncated: false,
      sessions: [
        {
          id: "s-other",
          title: "Draft the notes",
          agent: "codex",
          project: "demo-app",
          sources: ["agent"],
        },
        {
          id: "s-current",
          title: "Polish the notes",
          agent: "claude",
          project: "demo-app",
          sources: ["agent"],
        },
      ],
    });

    button("Sessions on this task").click();

    const other = await vi.waitFor(() => {
      const a = document.querySelector<HTMLAnchorElement>('a[href="/sessions/s-other"]');
      expect(a).not.toBeNull();
      return a!;
    });
    expect(mocks.getVikunjaTaskSessions).toHaveBeenCalledWith(7, expect.anything());
    expect(document.querySelector(".vikunja-session.current")!.textContent).toContain(
      "this session",
    );
    expect(document.querySelector('a[href="/sessions/s-current"]')).toBeNull();

    other.click();
    expect(mocks.navigateToSession).toHaveBeenCalledExactlyOnceWith("s-other");
  });
});
