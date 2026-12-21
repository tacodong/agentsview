import { describe, expect, it, vi } from "vite-plus/test";
import type { SessionUsageBreakdownResponse } from "../../api/generated/index";
import { measure, readContext, thresholdPreview } from "./contextInspector.js";

const api = vi.hoisted(() => ({
  getApiV1SessionsByIdUsage: vi.fn(),
  getApiV1SessionsByIdMessages: vi.fn(),
}));
vi.mock("../../api/generated/index", () => ({ SessionsService: api }));
const row: SessionUsageBreakdownResponse = {
  ordinal: 1,
  source: "message",
  model: "example",
  message_ordinal: 2,
  label: "",
  timestamp: "",
  input_tokens: 150,
  cache_read_input_tokens: 800,
  cache_creation_input_tokens: 50,
  output_tokens: 320,
  cost: { microdollars: 0 },
  has_cost: false,
  codex_context: { window: 2000, messages: 400, results: 2400, deferred: 10 },
};
describe("Codex request context", () => {
  it("counts all input once and excludes output", () => {
    const sample = measure(row);
    expect(sample).toMatchObject({
      input: 1000,
      free: 1000,
      cached: 800,
      uncached: 200,
      output: 320,
      unknown: 297,
    });
    expect(sample.parts.find((p) => p.key === "mcp")?.tokens).toBeNull();
  });
  it("keeps missing data distinct from zero, even when estimates exceed occupancy", () => {
    expect(
      measure({
        ...row,
        codex_context: { missing_cache: true, missing_output: true, messages: 5000 },
      }),
    ).toMatchObject({ unknown: null, free: null, cached: null, output: null, uncached: null });
    expect(measure({ ...row, codex_context: { window: 2000, missing_input: true } })).toMatchObject(
      { input: null, free: null, unknown: null },
    );
    expect(measure({ ...row, codex_context: undefined })).toMatchObject({
      input: 1000,
      free: null,
      unknown: 1000,
    });
    expect(measure({ ...row, codex_context: { window: 1000 } }).free).toBe(0);
  });
  it("previews only an explicit threshold within the window", () => {
    expect(thresholdPreview("1700", 2000, 1000)).toEqual({ buffer: 300, remaining: 700 });
    for (const value of ["", "-1", "0", "1.5", "2001"])
      expect(thresholdPreview(value, 2000, 1000)).toBeNull();
  });
  it("shows a trailing compaction and omits descendant calls", async () => {
    api.getApiV1SessionsByIdUsage.mockResolvedValue({
      codex_configured_limit: 1700,
      breakdown: [row, { ...row, subagent_session_id: "other" }],
    });
    api.getApiV1SessionsByIdMessages.mockResolvedValue({
      messages: [{ ordinal: 3, is_compact_boundary: true, timestamp: "", content: "summary" }],
    });
    const { events, configuredLimit } = await readContext("demo", new AbortController().signal);
    expect(configuredLimit).toBe(1700);
    expect(events).toEqual([
      { position: 3, timestamp: "" },
      { position: 2, timestamp: "", request: row },
    ]);
  });
});
