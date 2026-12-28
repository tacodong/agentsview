import type { AttentionItem, AttentionKind } from "../../api/attention.js";
import { checkoutKey, sessionCheckout } from "../../utils/checkout.js";

export type AttentionGroupMode = "status" | "repository";

export interface AttentionGroup {
  /** The status kind or the repository name. */
  key: string;
  items: AttentionItem[];
}

const KIND_ORDER: AttentionKind[] = ["question", "error", "pending", "stalled", "finished"];

const MODE_KEY = "agentsview-attention-group";

export function loadGroupMode(): AttentionGroupMode {
  try {
    return localStorage.getItem(MODE_KEY) === "repository" ? "repository" : "status";
  } catch {
    return "status";
  }
}

export function saveGroupMode(mode: AttentionGroupMode): void {
  try {
    localStorage.setItem(MODE_KEY, mode);
  } catch {
    // Storage can be blocked; the choice then lasts for this page only.
  }
}

/**
 * Groups the report's items. By status, the groups follow the kind order the
 * server ranks by. By repository, the repository with the most sessions comes
 * first, and inside it sessions in the same worktree or branch sit together
 * so agents sharing a checkout read as one block; the server's order (most
 * urgent first) decides within a checkout and between checkouts.
 */
export function groupAttentionItems(
  items: AttentionItem[],
  mode: AttentionGroupMode,
): AttentionGroup[] {
  if (mode === "status") {
    return KIND_ORDER.map((kind) => ({
      key: kind,
      items: items.filter((item) => item.kind === kind),
    })).filter((group) => group.items.length > 0);
  }
  const byRepo = new Map<string, AttentionItem[][]>();
  const checkoutIndex = new Map<string, number>();
  for (const item of items) {
    const checkouts = byRepo.get(item.project) ?? [];
    byRepo.set(item.project, checkouts);
    const key = `${item.project}\u0000${checkoutKey(sessionCheckout(item))}`;
    let index = checkoutIndex.get(key);
    if (index === undefined) {
      index = checkouts.length;
      checkoutIndex.set(key, index);
      checkouts.push([]);
    }
    checkouts[index]!.push(item);
  }
  return [...byRepo.entries()]
    .map(([key, checkouts]) => ({ key, items: checkouts.flat() }))
    .sort((a, b) => b.items.length - a.items.length || a.key.localeCompare(b.key));
}
