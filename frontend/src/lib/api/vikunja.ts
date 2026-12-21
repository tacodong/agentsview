import { orvalFetch, type ApiRequestOptions } from "./runtime.js";

/**
 * Client for the Vikunja task link routes. They are hidden from the OpenAPI
 * contract (see internal/server/vikunja.go), so these types mirror the Go
 * response structs by hand instead of coming from the generated client.
 */
export type VikunjaLinkSource = "agent" | "manual";

export interface VikunjaTask {
  task_id: number;
  /** Absent on the task a sessions listing describes. */
  sources?: VikunjaLinkSource[];
  /** Absent when no Vikunja URL is configured. */
  url?: string;
  /** Title and done are set only when Vikunja returned the task. */
  title?: string;
  done?: boolean;
}

export interface VikunjaLinks {
  base_url: string;
  titles: boolean;
  sessions: Record<string, VikunjaTask[]>;
}

export interface VikunjaTaskSession {
  id: string;
  title: string;
  agent: string;
  project: string;
  started_at?: string;
  ended_at?: string;
  sources: VikunjaLinkSource[];
}

export interface VikunjaTaskSessions {
  base_url: string;
  task: VikunjaTask;
  sessions: VikunjaTaskSession[];
  truncated: boolean;
}

export function getVikunjaLinks(
  sessionIds: string[],
  options: ApiRequestOptions = {},
): Promise<VikunjaLinks> {
  const query = new URLSearchParams();
  for (const id of sessionIds) query.append("session", id);
  return orvalFetch<VikunjaLinks>(`/api/v1/vikunja/links?${query}`, {
    ...options,
    method: "GET",
  });
}

export function getVikunjaTaskSessions(
  taskId: number,
  options: ApiRequestOptions = {},
): Promise<VikunjaTaskSessions> {
  return orvalFetch<VikunjaTaskSessions>(
    `/api/v1/vikunja/tasks/${encodeURIComponent(String(taskId))}/sessions`,
    { ...options, method: "GET" },
  );
}

/** The session label that links a session to a task by hand. */
export function manualLinkLabel(taskId: number): string {
  return `vikunja=${taskId}`;
}

/**
 * Reads a task ID from what a person typed: "42", "#42", or a task URL such
 * as https://vikunja.example.com/tasks/42. Returns null for anything else.
 */
export function parseTaskInput(input: string): number | null {
  const text = input.trim();
  const match = /^#?(\d+)$/.exec(text) ?? /\/tasks\/(\d+)(?:[/?#].*)?$/.exec(text);
  if (!match) return null;
  const id = Number(match[1]);
  return Number.isSafeInteger(id) && id > 0 ? id : null;
}
