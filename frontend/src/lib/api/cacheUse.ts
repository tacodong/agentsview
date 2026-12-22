/**
 * Prompt-cache fields of `GET /api/v1/sessions/{id}/usage`. The server hides
 * them from the OpenAPI contract (see internal/server/huma_routes_sessions.go),
 * so these types mirror db.SessionCacheUse by hand instead of coming from the
 * generated client.
 */
export interface CacheUseTotals {
  /** Share of prompt input read from cache, 0 to 1. Absent without cache data. */
  hit_rate?: number;
  uncached_input_tokens: number;
  cache_write_tokens: number;
  cache_read_tokens: number;
  rows: number;
  rows_without_cache_data: number;
}

export interface ModelCacheUse extends CacheUseTotals {
  model: string;
}

export interface SessionCacheUse extends CacheUseTotals {
  models: ModelCacheUse[];
}

/** The fields the server adds to a usage response. */
export interface CacheUseFields {
  cache_use?: SessionCacheUse;
}

/** The field the server adds to each breakdown row. */
export interface CacheHitRateField {
  cache_hit_rate?: number;
}
