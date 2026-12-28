import { orvalFetch, type ApiRequestOptions } from "./runtime.js";

/**
 * Client for GET /api/v1/attention. The route is hidden from the OpenAPI
 * contract (see internal/server/attention.go), so these types mirror
 * internal/attention by hand instead of coming from the generated client.
 */
export type AttentionKind = "question" | "error" | "pending" | "stalled" | "finished";
export type AttentionEvidence = "confirmed" | "inferred";

export interface AttentionItem {
  session_id: string;
  agent: string;
  project: string;
  machine: string;
  title: string;
  cwd?: string;
  git_branch?: string;
  kind: AttentionKind;
  evidence: AttentionEvidence;
  signal: string;
  detail?: string;
  last_activity: string;
  quiet_minutes: number;
}

export interface AttentionReport {
  generated_at: string;
  window_hours: number;
  pending_after_minutes: number;
  stalled_after_minutes: number;
  truncated: boolean;
  items: AttentionItem[];
}

export function getAttention(options: ApiRequestOptions = {}): Promise<AttentionReport> {
  return orvalFetch<AttentionReport>("/api/v1/attention", { ...options, method: "GET" });
}
