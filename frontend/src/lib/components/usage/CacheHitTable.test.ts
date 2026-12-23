// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { mount, tick, unmount } from "svelte";
import type { UsageSummaryResponse } from "../../api/generated/index";
import { usage } from "../../stores/usage.svelte.js";
import { testMoney } from "../../test/money.js";
import CacheHitTable from "./CacheHitTable.svelte";

const { getVikunjaUsage } = vi.hoisted(() => ({ getVikunjaUsage: vi.fn() }));
vi.mock("../../api/vikunjaUsage.js", () => ({ getVikunjaUsage }));
vi.mock("../../utils/telemetry.js", () => ({
  reportErrorShown: vi.fn(),
  reportTelemetry: vi.fn(),
}));

let component: ReturnType<typeof mount> | undefined;

function project(name: string, input: number, write: number, read: number) {
  return {
    project_key: `key-${name}`,
    project: name,
    inputTokens: input,
    cacheCreationTokens: write,
    cacheReadTokens: read,
    outputTokens: 1,
    cost: testMoney(2),
  };
}

function rows(): string[][] {
  return [...document.querySelectorAll("tbody tr")].map((row) =>
    [...row.children].map((cell) => cell.textContent!.trim()),
  );
}

async function showTasks(): Promise<void> {
  const control = [...document.querySelectorAll<HTMLElement>("button, [role=radio], label")].find(
    (el) => el.textContent?.trim() === "Task",
  );
  control!.click();
  await vi.waitFor(() => expect(getVikunjaUsage).toHaveBeenCalled());
  await tick();
  await tick();
}

beforeEach(() => {
  usage.lastFetchStartedAt = 1;
  usage.summary = {
    projectTotals: [
      project("small", 50, 0, 50),
      project("large", 100, 100, 800),
      project("no-cache", 40, 0, 0),
      project("cost-only", 0, 0, 0),
    ],
  } as unknown as UsageSummaryResponse;
});

afterEach(() => {
  if (component) void unmount(component);
  component = undefined;
  usage.summary = null;
  usage.lastFetchStartedAt = 0;
  usage.excludedAgents = "";
  getVikunjaUsage.mockReset();
  document.body.innerHTML = "";
});

describe("CacheHitTable", () => {
  it("lists each project's hit rate, most prompt input first", async () => {
    component = mount(CacheHitTable, { target: document.body });
    await tick();
    expect(rows()).toEqual([
      ["large", "80%", "100", "100", "800", "$2.00"],
      ["small", "50%", "50", "0", "50", "$2.00"],
      ["no-cache", "n/a", "40", "0", "0", "$2.00"],
    ]);
    expect(getVikunjaUsage).not.toHaveBeenCalled();
  });

  it("loads linked tasks with the page's filters and reloads when they change", async () => {
    getVikunjaUsage.mockResolvedValue({
      sessions: 9,
      linked_sessions: 4,
      tasks: [
        {
          task_id: 7,
          url: "https://tasks.example.test/tasks/7",
          title: "Release notes",
          sessions: 4,
          input_tokens: 10,
          output_tokens: 1,
          cache_creation_tokens: 0,
          cache_read_tokens: 90,
          cost: testMoney(3),
        },
      ],
    });
    usage.excludedAgents = "codex";
    component = mount(CacheHitTable, { target: document.body });
    await tick();
    await showTasks();

    expect(getVikunjaUsage.mock.calls[0]![0]).toMatchObject({
      from: usage.from,
      to: usage.to,
      exclude_agent: "codex",
    });
    expect(rows()).toEqual([["#7 Release notes", "90%", "10", "0", "90", "4", "$3.00"]]);
    expect(document.querySelector("tbody a")!.getAttribute("href")).toBe(
      "https://tasks.example.test/tasks/7",
    );
    expect(document.body.textContent).toContain("Linked sessions: 4 of 9.");

    usage.excludedAgents = "claude";
    await vi.waitFor(() => expect(getVikunjaUsage).toHaveBeenCalledTimes(2));
    expect(getVikunjaUsage.mock.calls[1]![0]).toMatchObject({ exclude_agent: "claude" });
  });

  it("offers a retry when tasks fail to load", async () => {
    getVikunjaUsage.mockRejectedValueOnce(new Error("task read failed"));
    component = mount(CacheHitTable, { target: document.body });
    await tick();
    await showTasks();
    await vi.waitFor(() => expect(document.body.textContent).toContain("task read failed"));

    getVikunjaUsage.mockResolvedValueOnce({ tasks: [], sessions: 2, linked_sessions: 0 });
    [...document.querySelectorAll("button")]
      .find((button) => button.textContent?.trim() === "Retry")!
      .click();
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("No sessions linked to a Vikunja task"),
    );
  });
});
