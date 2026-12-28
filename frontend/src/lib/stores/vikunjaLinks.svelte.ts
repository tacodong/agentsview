import { getVikunjaLinks, type VikunjaTask } from "../api/vikunja.js";
import { isAbortError } from "../api/runtime.js";
import { failureMessage } from "../utils/failure.js";

/** The links route accepts at most this many sessions per request. */
const BATCH = 200;

const EMPTY: VikunjaTask[] = [];

/**
 * Caches the Vikunja tasks each session is linked to, so the session header,
 * the session details panel, and Needs Attention share one read. Links only
 * display; nothing here writes to Vikunja.
 */
class VikunjaLinksStore {
  baseUrl = $state("");
  titles = $state(false);
  error: string | null = $state(null);
  #links: Record<string, VikunjaTask[]> = $state({});
  #known = new Set<string>();
  #inflight = new Map<string, Promise<void>>();

  /** The session's links; empty until loaded or when it has none. */
  get(sessionId: string): VikunjaTask[] {
    return this.#links[sessionId] ?? EMPTY;
  }

  /**
   * Loads links for the sessions not read yet, or for all of them when
   * force is set. A failed read keeps what was loaded before.
   */
  async load(sessionIds: string[], options: { force?: boolean; signal?: AbortSignal } = {}) {
    const ids = [...new Set(sessionIds)].filter(
      (id) => id && (options.force || (!this.#known.has(id) && !this.#inflight.has(id))),
    );
    const waits = [...new Set(sessionIds)].flatMap((id) => {
      const p = this.#inflight.get(id);
      return p && !ids.includes(id) ? [p] : [];
    });
    for (let i = 0; i < ids.length; i += BATCH) {
      const batch = ids.slice(i, i + BATCH);
      const read: Promise<void> = this.#read(batch, options.signal).finally(() => {
        for (const id of batch) if (this.#inflight.get(id) === read) this.#inflight.delete(id);
      });
      for (const id of batch) this.#inflight.set(id, read);
      waits.push(read);
    }
    await Promise.all(waits);
  }

  async #read(ids: string[], signal?: AbortSignal) {
    try {
      const res = await getVikunjaLinks(ids, { signal });
      this.baseUrl = res.base_url;
      this.titles = res.titles;
      const next = { ...this.#links };
      for (const id of ids) {
        next[id] = res.sessions[id] ?? EMPTY;
        this.#known.add(id);
      }
      this.#links = next;
      this.error = null;
    } catch (e) {
      if (!isAbortError(e)) this.error = failureMessage(e);
    }
  }
}

export const vikunjaLinks = new VikunjaLinksStore();
