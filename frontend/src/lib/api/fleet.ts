import { orvalFetch, type ApiRequestOptions } from "./runtime.js";
import type { AttentionEvidence, AttentionKind } from "./attention.js";
import type { SessionStatus } from "../stores/sessionStatus.svelte.js";

/**
 * Client for GET /api/v1/fleet. The route is hidden from the OpenAPI
 * contract (see internal/server/fleet.go), so these types mirror
 * internal/fleet by hand instead of coming from the generated client.
 * Sessions carry metadata only; no transcript text crosses machines.
 */
export type FleetStatus = SessionStatus;
export type FleetMachineState = "ok" | "pending" | "error";

export interface FleetSession {
  session_id: string;
  agent: string;
  project: string;
  machine: string;
  git_branch?: string;
  status: FleetStatus;
  attention?: AttentionKind;
  evidence?: AttentionEvidence;
  signal?: string;
  automated: boolean;
  started_at?: string;
  last_activity: string;
  message_count: number;
  user_message_count: number;
  total_output_tokens: number;
  peak_context_tokens: number;
  has_token_data: boolean;
}

export interface FleetMachine {
  name: string;
  local: boolean;
  state: FleetMachineState;
  error?: string;
  fetched_at?: string;
  truncated: boolean;
  sessions: FleetSession[];
}

export interface FleetView {
  generated_at: string;
  window_hours: number;
  machines: FleetMachine[];
}

export function getFleet(options: ApiRequestOptions = {}): Promise<FleetView> {
  return orvalFetch<FleetView>("/api/v1/fleet", { ...options, method: "GET" });
}
