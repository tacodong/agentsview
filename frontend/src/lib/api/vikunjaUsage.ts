import type { Money } from "../money.js";
import { orvalFetch, type ApiRequestOptions } from "./runtime.js";
import type { VikunjaTask } from "./vikunja.js";

/**
 * Usage summed by linked Vikunja task. Like the other Vikunja routes it is
 * hidden from the OpenAPI contract, so these types mirror
 * internal/server/vikunja_usage.go by hand.
 */
export interface VikunjaTaskUsage extends VikunjaTask {
  sessions: number;
  input_tokens: number;
  output_tokens: number;
  cache_creation_tokens: number;
  cache_read_tokens: number;
  cost: Money;
}

export interface VikunjaUsage {
  /** A session linked to several tasks counts in full under each. */
  tasks: VikunjaTaskUsage[];
  sessions: number;
  linked_sessions: number;
}

/** Takes the same filters as the usage summary. */
export function getVikunjaUsage(
  filters: object,
  options: ApiRequestOptions = {},
): Promise<VikunjaUsage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value !== undefined) query.set(key, String(value));
  }
  return orvalFetch<VikunjaUsage>(`/api/v1/vikunja/usage?${query}`, { ...options, method: "GET" });
}
