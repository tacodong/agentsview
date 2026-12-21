import {
  SessionsService,
  type SessionUsageBreakdownResponse as Request,
} from "../../api/generated/index";

export const categories = [
  "messages",
  "calls",
  "results",
  "summary",
  "instructions",
  "project",
  "skills",
  "memory",
  "agents",
  "tools",
  "mcp",
  "deferred",
] as const;

export function measure(row: Request) {
  const evidence = row.codex_context;
  const cached = evidence?.missing_cache ? null : row.cache_read_input_tokens;
  const input = evidence?.missing_input
    ? null
    : row.input_tokens + row.cache_creation_input_tokens + row.cache_read_input_tokens;
  const window = evidence?.window && evidence.window > 0 ? evidence.window : null;
  const free = window !== null && input !== null && input <= window ? window - input : null;
  const parts = categories.map((key) => {
    const bytes = evidence?.[key];
    return { key, bytes, tokens: bytes && bytes > 0 ? Math.ceil(bytes / 4) : null };
  });
  const estimated = parts.reduce((sum, p) => sum + (p.tokens ?? 0), 0);
  // Never scale estimates to fit, or pretend the residual was observed.
  const unknown = input !== null && estimated <= input ? input - estimated : null;
  return {
    input,
    cached,
    uncached: input !== null && cached !== null ? input - cached : null,
    output: evidence?.missing_output ? null : row.output_tokens,
    window,
    free,
    parts,
    unknown,
  };
}

export function thresholdPreview(value: string, window: number | null, input: number | null) {
  if (!window || !/^\d+$/.test(value)) return null;
  const limit = Number(value);
  if (limit < 1 || limit > window) return null;
  return { buffer: window - limit, remaining: input === null ? null : Math.max(0, limit - input) };
}

export type ContextEvent = { position: number; timestamp: string; request?: Request };
export async function readContext(id: string, signal: AbortSignal) {
  const events: ContextEvent[] = [];
  const usage = await SessionsService.getApiV1SessionsByIdUsage(
    { id },
    { breakdown: true },
    { signal },
  );
  for (const request of usage.breakdown) {
    if (
      request.source === "message" &&
      request.message_ordinal !== undefined &&
      !request.subagent_session_id
    ) {
      events.push({ position: request.message_ordinal, timestamp: request.timestamp, request });
    }
  }
  // Read only the boundaries. Never retain summary text or load the full transcript.
  let from = 0;
  let revision: string | undefined;
  for (;;) {
    const page = await SessionsService.getApiV1SessionsByIdMessages(
      { id },
      {
        compact_boundary: true,
        direction: "asc",
        limit: 100,
        from,
        ...(revision ? { expected_revision: revision } : {}),
      },
      { signal },
    );
    revision ??= page.transcript_revision;
    for (const message of page.messages) {
      if (message.is_compact_boundary)
        events.push({ position: message.ordinal, timestamp: message.timestamp });
    }
    const last = page.messages.at(-1);
    if (!last || page.messages.length < 100 || last.ordinal < from) break;
    from = last.ordinal + 1;
  }
  return {
    events: events.sort((a, b) => b.position - a.position),
    configuredLimit: usage.codex_configured_limit ?? null,
  };
}
