import { getLocale, m } from "../i18n/index.js";

/**
 * Share of prompt input read from cache, or null when neither cache counter
 * is above zero: providers that never report cache use record the same zeros
 * as a prompt that missed. Mirrors db.CacheHitRate for totals the browser
 * derives itself; server responses already carry the rate.
 */
export function cacheHitRate(
  uncached: number,
  cacheWrite: number,
  cacheRead: number,
): number | null {
  if (cacheWrite <= 0 && cacheRead <= 0) return null;
  return cacheRead / (uncached + cacheWrite + cacheRead);
}

/** A hit rate as a localized percentage, or "n/a" when there is none. */
export function formatHitRate(rate: number | null | undefined): string {
  if (rate === null || rate === undefined) return m.cache_use_not_available();
  return new Intl.NumberFormat(getLocale(), {
    style: "percent",
    maximumFractionDigits: 1,
  }).format(rate);
}
