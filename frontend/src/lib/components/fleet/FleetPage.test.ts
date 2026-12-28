// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { mount, unmount } from "svelte";
import { setLocale } from "../../i18n/index.js";
import type { FleetMachine, FleetSession, FleetView } from "../../api/fleet.js";

const mocks = vi.hoisted(() => ({
  getFleet: vi.fn(),
  navigateToSession: vi.fn(),
}));

vi.mock("../../api/fleet.js", () => ({ getFleet: mocks.getFleet }));

vi.mock("../../stores/router.svelte.js", () => ({
  router: {
    buildSessionHref: (id: string) => `/sessions/${id}`,
    navigateToSession: mocks.navigateToSession,
  },
}));

// @ts-ignore
import FleetPage from "./FleetPage.svelte";

function session(overrides: Partial<FleetSession>): FleetSession {
  return {
    session_id: "claude:s1",
    agent: "claude",
    project: "demo-app",
    machine: "desk",
    status: "quiet",
    automated: false,
    last_activity: "2026-03-02T11:00:00Z",
    message_count: 12,
    user_message_count: 3,
    total_output_tokens: 4200,
    peak_context_tokens: 51000,
    has_token_data: true,
    ...overrides,
  };
}

function machine(overrides: Partial<FleetMachine>): FleetMachine {
  return {
    name: "desk",
    local: true,
    state: "ok",
    fetched_at: "2026-03-02T12:00:00Z",
    truncated: false,
    sessions: [],
    ...overrides,
  };
}

function view(machines: FleetMachine[]): FleetView {
  return { generated_at: "2026-03-02T12:00:00Z", window_hours: 48, machines };
}

function groupsOf(section: Element): { heading: string; projects: string[] }[] {
  return [...section.querySelectorAll("h3")].map((h3) => ({
    heading: h3.firstChild!.textContent!.trim(),
    projects: [...h3.nextElementSibling!.querySelectorAll(".fleet-project")].map((el) =>
      el.textContent!.trim(),
    ),
  }));
}

describe("FleetPage", () => {
  let component: ReturnType<typeof mount> | undefined;

  beforeEach(() => {
    vi.clearAllMocks();
    setLocale("en");
  });

  afterEach(async () => {
    if (component) await unmount(component);
    component = undefined;
    document.body.innerHTML = "";
  });

  it("lists each machine with its sessions grouped by what they need", async () => {
    mocks.getFleet.mockResolvedValue(
      view([
        machine({
          sessions: [
            session({ session_id: "claude:done", project: "docs-site" }),
            session({
              session_id: "codex:ask",
              agent: "codex",
              project: "api-server",
              git_branch: "feature/login",
              status: "idle",
              attention: "question",
              evidence: "confirmed",
              signal: "request_user_input",
              last_activity: "2026-03-02T11:55:00Z",
            }),
            session({ session_id: "claude:run", project: "web-app", status: "working" }),
          ],
        }),
        machine({
          name: "laptop",
          local: false,
          sessions: [session({ session_id: "codex:remote", agent: "codex", project: "cli-tool" })],
        }),
      ]),
    );
    component = mount(FleetPage, { target: document.body });

    await vi.waitFor(() => expect(document.querySelectorAll("section")).toHaveLength(2));
    const [desk, laptop] = [...document.querySelectorAll("section")];
    expect(desk!.querySelector("h2")!.textContent).toBe("desk");
    expect(desk!.textContent).toContain("This machine");
    expect(groupsOf(desk!)).toEqual([
      { heading: "Needs you", projects: ["api-server"] },
      { heading: "Active", projects: ["web-app"] },
      { heading: "Finished or quiet", projects: ["docs-site"] },
    ]);
    const asking = desk!.querySelector("li")!.textContent!;
    expect(asking).toContain("Asked you a question");
    expect(asking).toContain("feature/login");
    expect(asking).toContain("12 messages");
    expect(asking).toContain("51.0K ctx / 4.2K out");

    // A remote session has no link: its transcript stays on that machine.
    expect(laptop!.querySelector("h2")!.textContent).toBe("laptop");
    expect(laptop!.querySelector("a")).toBeNull();
    expect(laptop!.querySelector(".fleet-session-id")!.textContent!.trim()).toBe("codex:remote");
    expect(document.body.textContent).not.toContain("[[fleet_hosts]]");
  });

  it("opens a local session in place", async () => {
    mocks.getFleet.mockResolvedValue(view([machine({ sessions: [session({})] })]));
    component = mount(FleetPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelector("li a")).not.toBeNull());

    const link = document.querySelector<HTMLAnchorElement>("li a")!;
    expect(link.getAttribute("href")).toBe("/sessions/claude:s1");
    link.click();

    expect(mocks.navigateToSession).toHaveBeenCalledExactlyOnceWith("claude:s1");
  });

  it("shows a failed host with its last good sessions, and a host still fetching", async () => {
    mocks.getFleet.mockResolvedValue(
      view([
        machine({}),
        machine({
          name: "laptop",
          local: false,
          state: "error",
          error: "SSH remote sync failed: host is unreachable",
          sessions: [session({ session_id: "codex:old", project: "cli-tool" })],
        }),
        machine({ name: "linux-box", local: false, state: "pending", fetched_at: undefined }),
      ]),
    );
    component = mount(FleetPage, { target: document.body });

    await vi.waitFor(() => expect(document.querySelectorAll("section")).toHaveLength(3));
    const [, laptop, linux] = [...document.querySelectorAll("section")];
    expect(laptop!.textContent).toContain("Fetch failed");
    expect(laptop!.textContent).toContain("host is unreachable");
    expect(laptop!.textContent).toContain("last successful fetch");
    expect(laptop!.querySelectorAll("li")).toHaveLength(1);
    expect(linux!.textContent).toContain("Fetching");
    expect(linux!.textContent).toContain("over SSH");
  });

  it("says how to add machines when only this one is listed", async () => {
    mocks.getFleet.mockResolvedValue(view([machine({})]));
    component = mount(FleetPage, { target: document.body });

    await vi.waitFor(() => expect(document.body.textContent).toContain("[[fleet_hosts]]"));
    expect(document.body.textContent).toContain("No sessions in this window");
  });
});
