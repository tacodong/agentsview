<script lang="ts">
  import { Button, Chip, EmptyState, StatusDot } from "@kenn-io/kit-ui";
  import { onDestroy, onMount } from "svelte";
  import LibraryPageHeader from "../shared/LibraryPageHeader.svelte";
  import LoadError from "../shared/LoadError.svelte";
  import LoadingState from "../shared/LoadingState.svelte";
  import { m } from "../../i18n/index.js";
  import { NetworkIcon } from "../../icons.js";
  import { getFleet, type FleetMachine, type FleetSession, type FleetView } from "../../api/fleet.js";
  import type { AttentionKind } from "../../api/attention.js";
  import { isAbortError } from "../../api/runtime.js";
  import { router } from "../../stores/router.svelte.js";
  import { failureMessage } from "../../utils/failure.js";
  import { formatCount, formatRelativeTime, formatTokenUsage } from "../../utils/format.js";
  import { LatestRead } from "../../utils/latest-read.js";
  import { sessionStatusLabel } from "../../utils/sessionStatus.js";
  import { groupFleetSessions, type FleetGroup } from "./groups.js";

  /** How often the view refreshes while the page is open. The hub reuses a
   * host's snapshot for a minute, so a faster poll would only re-read it. */
  const REFRESH_MS = 30_000;

  let view = $state<FleetView | null>(null);
  let loading = $state(true);
  let loadError: string | null = $state(null);
  const read = new LatestRead();
  let timer: ReturnType<typeof setInterval> | undefined;

  const remoteCount = $derived(view ? view.machines.filter((mc) => !mc.local).length : 0);

  async function load() {
    const signal = read.begin();
    loading = true;
    try {
      const next = await getFleet({ signal });
      if (!read.isCurrent(signal)) return;
      view = next;
      loadError = null;
    } catch (e) {
      if (isAbortError(e) || !read.isCurrent(signal)) return;
      loadError = failureMessage(e);
    } finally {
      if (read.finish(signal)) loading = false;
    }
  }

  onMount(() => {
    void load();
    timer = setInterval(() => void load(), REFRESH_MS);
  });

  onDestroy(() => {
    clearInterval(timer);
    read.cancel();
  });

  function open(event: MouseEvent, session: FleetSession) {
    // Let modified clicks open a new tab or window as usual.
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    event.preventDefault();
    router.navigateToSession(session.session_id);
  }

  function groupLabel(group: FleetGroup): string {
    switch (group) {
      case "needs":
        return m.fleet_group_needs();
      case "active":
        return m.fleet_group_active();
      case "finished":
        return m.fleet_group_finished();
    }
  }

  function attentionLabel(kind: AttentionKind): string {
    switch (kind) {
      case "question":
        return m.attention_kind_question();
      case "error":
        return m.attention_kind_error();
      case "pending":
        return m.attention_kind_pending();
      case "stalled":
        return m.attention_kind_stalled();
      case "finished":
        return m.attention_kind_finished();
    }
  }

  function stateChip(machine: FleetMachine): { tone: "info" | "danger"; label: string } | null {
    if (machine.state === "pending") return { tone: "info", label: m.fleet_state_pending() };
    if (machine.state === "error") return { tone: "danger", label: m.fleet_state_error() };
    return null;
  }

  function tokens(session: FleetSession): string | null {
    return formatTokenUsage(
      session.peak_context_tokens,
      session.has_token_data && session.peak_context_tokens > 0,
      session.total_output_tokens,
      session.has_token_data,
    );
  }
</script>

<div class="fleet-page">
  <LibraryPageHeader
    title={m.fleet_title()}
    description={view
      ? m.fleet_description({
          count: view.window_hours,
          countLabel: formatCount(view.window_hours),
        })
      : undefined}
  >
    {#snippet actions()}
      <Button size="sm" surface="outline" busy={loading && view !== null} onclick={() => void load()}>
        {m.fleet_refresh()}
      </Button>
    {/snippet}
  </LibraryPageHeader>

  {#if loadError && !view}
    <LoadError message={loadError} onRetry={load} />
  {:else if loading && !view}
    <LoadingState label={m.fleet_loading()} />
  {:else if view}
    {#if loadError}
      <LoadError message={loadError} onRetry={load} />
    {/if}
    {#if remoteCount === 0}
      <p class="fleet-note">{m.fleet_no_hosts()}</p>
    {/if}
    {#each view.machines as machine (machine.name)}
      {@const groups = groupFleetSessions(machine.sessions)}
      {@const chip = stateChip(machine)}
      <section class="fleet-machine" aria-labelledby={`fleet-machine-${machine.name}`}>
        <header class="fleet-machine-header">
          <h2 id={`fleet-machine-${machine.name}`} class="fleet-machine-name">{machine.name}</h2>
          {#if machine.local}
            <Chip size="xs" uppercase={false} tone="muted">{m.fleet_this_machine()}</Chip>
          {/if}
          {#if chip}
            <Chip size="xs" uppercase={false} tone={chip.tone}>{chip.label}</Chip>
          {/if}
          <span class="fleet-machine-counts">
            {#each groups as group (group.group)}
              <span>{groupLabel(group.group)} {formatCount(group.sessions.length)}</span>
            {/each}
          </span>
          {#if machine.fetched_at && !machine.local}
            <span class="fleet-machine-time">
              {m.fleet_fetched({ time: formatRelativeTime(machine.fetched_at) })}
            </span>
          {/if}
        </header>
        {#if machine.error}
          <p class="fleet-error">
            {machine.error}
            {#if machine.sessions.length > 0}
              <span class="fleet-error-note">{m.fleet_last_good()}</span>
            {/if}
          </p>
        {/if}
        {#if machine.truncated}
          <p class="fleet-note">{m.fleet_truncated()}</p>
        {/if}
        {#if machine.state === "pending" && machine.sessions.length === 0}
          <p class="fleet-note">{m.fleet_pending_desc()}</p>
        {:else if machine.sessions.length === 0}
          {#if !machine.error}
            <EmptyState align="top" title={m.fleet_no_sessions()}>
              {#snippet icon()}
                <NetworkIcon size="20" strokeWidth="1.75" />
              {/snippet}
            </EmptyState>
          {/if}
        {:else}
          {#each groups as group (group.group)}
            <h3 class="fleet-group-title">
              {groupLabel(group.group)}
              <span class="fleet-group-count">{formatCount(group.sessions.length)}</span>
            </h3>
            <ul class="fleet-list">
              {#each group.sessions as session (session.session_id)}
                {@const usage = tokens(session)}
                <li class="fleet-row">
                  <span class="fleet-dot">
                    <StatusDot status={session.status} label={sessionStatusLabel(session.status)} size={6} />
                  </span>
                  <div class="fleet-row-main">
                    <div class="fleet-row-title">
                      <span class="fleet-agent">{session.agent}</span>
                      <span class="fleet-project">{session.project}</span>
                      {#if session.git_branch}
                        <span class="fleet-branch">{session.git_branch}</span>
                      {/if}
                      {#if session.attention && session.attention !== "finished"}
                        <Chip
                          size="xs"
                          uppercase={false}
                          tone={session.evidence === "confirmed" ? "info" : "warning"}
                        >
                          {attentionLabel(session.attention)}
                        </Chip>
                      {/if}
                    </div>
                    <div class="fleet-row-meta">
                      <span>{m.attention_last_activity({ time: formatRelativeTime(session.last_activity) })}</span>
                      <span>
                        {m.fleet_messages({
                          count: session.message_count,
                          countLabel: formatCount(session.message_count),
                        })}
                      </span>
                      {#if usage}
                        <span class="fleet-tokens">{usage}</span>
                      {/if}
                      {#if machine.local}
                        <a
                          class="fleet-session-link"
                          href={router.buildSessionHref(session.session_id)}
                          onclick={(event) => open(event, session)}
                        >
                          {m.fleet_open_session()}
                        </a>
                      {:else}
                        <span class="fleet-session-id" title={m.fleet_remote_session({ machine: machine.name })}>
                          {session.session_id}
                        </span>
                      {/if}
                    </div>
                  </div>
                </li>
              {/each}
            </ul>
          {/each}
        {/if}
      </section>
    {/each}
  {/if}
</div>

<style>
  /* Shared library page frame: a 1040px content column. */
  .fleet-page {
    max-width: 1088px;
    margin: 0 auto;
    padding: 28px 24px;
  }

  .fleet-note,
  .fleet-error {
    margin: 0 0 12px;
    font-size: 12px;
    color: var(--text-muted);
  }

  .fleet-error {
    color: var(--accent-red);
  }

  .fleet-error-note {
    color: var(--text-muted);
  }

  .fleet-machine + .fleet-machine {
    margin-top: 28px;
  }

  .fleet-machine-header {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 6px 10px;
    margin-bottom: 10px;
  }

  .fleet-machine-name {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .fleet-machine-counts,
  .fleet-machine-time,
  .fleet-group-count {
    display: inline-flex;
    gap: 10px;
    color: var(--text-muted);
    font-size: 12px;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
  }

  .fleet-group-title {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 14px 0 6px;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .fleet-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .fleet-row {
    display: flex;
    align-items: baseline;
    gap: 10px;
    padding: 9px 14px;
    background: var(--bg-surface);
    border: 1px solid var(--border-muted);
    border-radius: 8px;
    transition: border-color 0.15s;
  }

  .fleet-row:hover {
    border-color: var(--border-default);
  }

  .fleet-dot {
    display: inline-flex;
    flex: none;
    justify-content: center;
    width: 10px;
  }

  .fleet-row-main {
    flex: 1;
    min-width: 0;
  }

  .fleet-row-title {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
    font-size: 13px;
    color: var(--text-primary);
  }

  .fleet-agent {
    font-weight: 600;
  }

  .fleet-project,
  .fleet-branch {
    max-width: 260px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .fleet-branch,
  .fleet-session-id,
  .fleet-tokens {
    font-family: var(--font-mono);
  }

  .fleet-branch {
    color: var(--text-secondary);
    font-size: 12px;
  }

  .fleet-row-meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    margin-top: 4px;
    font-size: 11px;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }

  .fleet-session-id {
    max-width: 200px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .fleet-session-link {
    color: var(--accent-blue);
    text-decoration: none;
  }

  .fleet-session-link:hover {
    text-decoration: underline;
  }
</style>
