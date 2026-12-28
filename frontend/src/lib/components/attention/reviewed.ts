import type { AttentionItem } from "../../api/attention.js";

/**
 * Per-viewer "reviewed" marks for the Needs Attention view. Each mark
 * records the session's last activity when it was reviewed, so the session
 * comes back once it moves again. The marks live in this browser only; the
 * archive keeps no review state.
 */
export type ReviewedMarks = Record<string, string>;

const STORAGE_KEY = "agentsview-attention-reviewed";

export function loadReviewed(): ReviewedMarks {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return {};
    const marks: ReviewedMarks = {};
    for (const [id, at] of Object.entries(parsed)) {
      if (typeof at === "string") marks[id] = at;
    }
    return marks;
  } catch {
    return {};
  }
}

function saveReviewed(marks: ReviewedMarks): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(marks));
  } catch {
    // Storage can be full or blocked; the marks then last for this page only.
  }
}

/** Timestamps compare as instants, so a mark survives a format change. */
export function isReviewed(marks: ReviewedMarks, item: AttentionItem): boolean {
  const at = marks[item.session_id];
  if (at === undefined) return false;
  return Date.parse(at) >= Date.parse(item.last_activity);
}

/**
 * Marks an item reviewed and drops marks for sessions no longer listed, so
 * storage holds at most one mark per listed session.
 */
export function markReviewed(
  marks: ReviewedMarks,
  item: AttentionItem,
  listed: readonly AttentionItem[],
): ReviewedMarks {
  const next: ReviewedMarks = {};
  for (const other of listed) {
    const at = marks[other.session_id];
    if (at !== undefined) next[other.session_id] = at;
  }
  next[item.session_id] = item.last_activity;
  saveReviewed(next);
  return next;
}
