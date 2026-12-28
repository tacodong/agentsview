<script lang="ts">
  import { Button, Checkbox, Chip, EmptyState, SegmentedControl } from "@kenn-io/kit-ui";
  import { onDestroy, onMount } from "svelte";
  import LibraryPageHeader from "../shared/LibraryPageHeader.svelte";
  import LoadError from "../shared/LoadError.svelte";
  import LoadingState from "../shared/LoadingState.svelte";
  import CheckoutLabel from "../shared/CheckoutLabel.svelte";
  import { m } from "../../i18n/index.js";
  import { InboxIcon } from "../../icons.js";
  import {
    getAttention,
    type AttentionItem,
    type AttentionKind,
    type AttentionReport,
  } from "../../api/attention.js";
  import { isAbortError } from "../../api/runtime.js";
  import { router } from "../../stores/router.svelte.js";
  import { failureMessage } from "../../utils/failure.js";
  import { formatCount, formatRelativeTime } from "../../utils/format.js";
  import { LatestRead } from "../../utils/latest-read.js";
  import { distinctFolderName, sessionCheckout } from "../../utils/checkout.js";
  import { isReviewed, loadReviewed, markReviewed, type ReviewedMarks } from "./reviewed.js";
  import VikunjaTaskChips from "../vikunja/VikunjaTaskChips.svelte";
  import { vikunjaLinks } from "../../stores/vikunjaLinks.svelte.js";
  import {
    groupAttentionItems,
    loadGroupMode,
    saveGroupMode,
    type AttentionGroupMode,
  } from "./grouping.js";

  /** How often the list refreshes while the page is open. */
  const REFRESH_MS = 30_000;

  let report = $state<AttentionReport | null>(null);
  let loading = $state(true);
  let loadError: string | null = $state(null);
  let showReviewed = $state(false);
  let marks: ReviewedMarks = $state(loadReviewed());
  let groupMode: AttentionGroupMode = $state(loadGroupMode());
  const read = new LatestRead();
  let timer: ReturnType<typeof setInterval> | undefined;

  const items = $derived(report?.items ?? []);
  const reviewedCount = $derived(items.filter((item) => isReviewed(marks, item)).length);
  const visible = $derived(
    showReviewed ? items : items.filter((item) => !isReviewed(marks, item)),
  );
  const groups = $derived(groupAttentionItems(visible, groupMode));
  const groupOptions = $derived([
    { value: "status", label: m.attention_group_status() },
    { value: "repository", label: m.attention_group_repository() },
  ]);

  function setGroupMode(value: string) {
    groupMode = value === "repository" ? "repository" : "status";
    saveGroupMode(groupMode);
  }

  async function load() {
    const signal = read.begin();
    loading = true;
    try {
      const next = await getAttention({ signal });
      if (!read.isCurrent(signal)) return;
      report = next;
      loadError = null;
      // Refresh links with the list, so a task an agent just commented on
      // shows up without reopening the page.
      void vikunjaLinks.load(
        next.items.map((item) => item.session_id),
        { force: true, signal },
      );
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

  function review(item: AttentionItem) {
    marks = markReviewed(marks, item, items);
  }

  function open(event: MouseEvent, item: AttentionItem) {
    review(item);
    // Let modified clicks open a new tab or window as usual.
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    event.preventDefault();
    router.navigateToSession(item.session_id);
  }

  function kindLabel(kind: AttentionKind): string {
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

  function signalLabel(signal: string): string {
    switch (signal) {
      case "ask_user_question":
        return m.attention_signal_ask_user_question();
      case "request_user_input":
        return m.attention_signal_request_user_input();
      case "api_error":
        return m.attention_signal_api_error();
      case "turn_complete":
        return m.attention_signal_turn_complete();
      case "tool_call_pending":
        return m.attention_signal_tool_call_pending();
      case "truncated":
        return m.attention_signal_truncated();
      case "tool_result_last":
        return m.attention_signal_tool_result_last();
    }
    return signal;
  }

  function detailText(item: AttentionItem): string {
    if (!item.detail) return "";
    if (item.kind === "pending" || item.kind === "stalled") {
      return m.attention_pending_tools({ tools: item.detail });
    }
    return item.detail;
  }
</script>

<div class="attention-page">
  <LibraryPageHeader
    title={m.attention_title()}
    description={report
      ? m.attention_description({
          count: report.window_hours,
          countLabel: formatCount(report.window_hours),
        })
      : undefined}
  >
    {#snippet trailing()}
      {#if report && visible.length > 0}
        <span class="attention-count">{formatCount(visible.length)}</span>
      {/if}
    {/snippet}
    {#snippet actions()}
      <div class="attention-actions">
        <SegmentedControl
          options={groupOptions}
          value={groupMode}
          ariaLabel={m.attention_group_by()}
          onchange={setGroupMode}
        />
        {#if reviewedCount > 0 || showReviewed}
          <Checkbox
            bind:checked={showReviewed}
            label={m.attention_show_reviewed({
              count: reviewedCount,
              countLabel: formatCount(reviewedCount),
            })}
          />
        {/if}
        <Button size="sm" surface="outline" busy={loading && report !== null} onclick={() => void load()}>
          {m.attention_refresh()}
        </Button>
      </div>
    {/snippet}
  </LibraryPageHeader>

  {#if loadError && !report}
    <LoadError message={loadError} onRetry={load} />
  {:else if loading && !report}
    <LoadingState label={m.attention_loading()} />
  {:else if visible.length === 0}
    {#if loadError}
      <LoadError message={loadError} onRetry={load} />
    {/if}
    <EmptyState align="top" title={m.attention_empty()} description={m.attention_empty_desc()}>
      {#snippet icon()}
        <InboxIcon size="24" strokeWidth="1.75" />
      {/snippet}
    </EmptyState>
  {:else}
    {#if loadError}
      <LoadError message={loadError} onRetry={load} />
    {/if}
    {#if report?.truncated}
      <p class="attention-note">{m.attention_truncated()}</p>
    {/if}
    {#each groups as group, groupIndex (group.key)}
      <section class="attention-group" aria-labelledby={`attention-group-${groupIndex}`}>
        <h2 id={`attention-group-${groupIndex}`} class="attention-group-title">
          {groupMode === "status" ? kindLabel(group.key as AttentionKind) : group.key}
          <span class="attention-group-count">{formatCount(group.items.length)}</span>
        </h2>
        <ul class="attention-list">
          {#each group.items as item (item.session_id)}
            {@const reviewed = isReviewed(marks, item)}
            {@const detail = detailText(item)}
            {@const checkout = sessionCheckout(item)}
            {@const folder = distinctFolderName(checkout)}
            <li class="attention-row" class:reviewed>
              <div class="attention-row-main">
                <a
                  class="attention-row-title"
                  href={router.buildSessionHref(item.session_id)}
                  onclick={(event) => open(event, item)}
                >
                  {item.title || m.attention_untitled()}
                </a>
                <div class="attention-row-meta">
                  <Chip
                    size="xs"
                    uppercase={false}
                    tone={item.evidence === "confirmed" ? "info" : "warning"}
                  >
                    {item.evidence === "confirmed"
                      ? m.attention_evidence_confirmed()
                      : m.attention_evidence_inferred()}
                  </Chip>
                  {#if groupMode === "repository"}
                    <span class="attention-kind">{kindLabel(item.kind)}</span>
                  {/if}
                  <span class="attention-signal">{signalLabel(item.signal)}</span>
                  <span class="attention-sep" aria-hidden="true">·</span>
                  <span class="attention-agent">{item.agent}</span>
                  {#if groupMode === "status"}
                    <span class="attention-project">{item.project}</span>
                  {/if}
                  <span class="attention-checkout"><CheckoutLabel {checkout} /></span>
                  {#if folder}
                    <span class="attention-folder" title={item.cwd}>{folder}</span>
                  {/if}
                  <span class="attention-sep" aria-hidden="true">·</span>
                  <span class="attention-time">
                    {m.attention_last_activity({ time: formatRelativeTime(item.last_activity) })}
                  </span>
                  <VikunjaTaskChips tasks={vikunjaLinks.get(item.session_id)} showTitles />
                  {#if reviewed}
                    <span class="attention-reviewed">{m.attention_reviewed()}</span>
                  {/if}
                </div>
                {#if detail}
                  <p class="attention-detail">{detail}</p>
                {/if}
              </div>
              {#if !reviewed}
                <Button
                  size="sm"
                  surface="soft"
                  ariaLabel={m.attention_mark_reviewed_label({
                    title: item.title || m.attention_untitled(),
                  })}
                  onclick={() => review(item)}
                >
                  {m.attention_mark_reviewed()}
                </Button>
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}
</div>

<style>
  /* Shared library page frame: a 1040px content column. */
  .attention-page {
    max-width: 1088px;
    margin: 0 auto;
    padding: 28px 24px;
  }

  .attention-count,
  .attention-group-count {
    color: var(--text-muted);
    font-size: 13px;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
  }

  .attention-actions {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .attention-note {
    margin: 0 0 12px;
    font-size: 12px;
    color: var(--text-muted);
  }

  .attention-group + .attention-group {
    margin-top: 20px;
  }

  .attention-group-title {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 0 0 8px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .attention-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .attention-row {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 10px 14px;
    background: var(--bg-surface);
    border: 1px solid var(--border-muted);
    border-radius: 8px;
    transition: border-color 0.15s;
  }

  .attention-row:hover {
    border-color: var(--border-default);
  }

  .attention-row.reviewed {
    opacity: 0.7;
  }

  .attention-row-main {
    flex: 1;
    min-width: 0;
  }

  .attention-row-title {
    display: block;
    overflow: hidden;
    font-size: 13px;
    font-weight: 500;
    color: var(--text-primary);
    text-decoration: none;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .attention-row-title:hover {
    text-decoration: underline;
  }

  .attention-row-meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
    margin-top: 4px;
    font-size: 11px;
    color: var(--text-muted);
  }

  .attention-agent {
    font-weight: 600;
  }

  .attention-kind {
    font-weight: 600;
  }

  .attention-checkout {
    display: inline-flex;
    min-width: 0;
    max-width: 360px;
  }

  .attention-checkout:empty {
    display: none;
  }

  .attention-project,
  .attention-folder {
    max-width: 220px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .attention-folder {
    font-family: var(--font-mono);
  }

  .attention-reviewed {
    font-style: italic;
  }

  .attention-detail {
    display: -webkit-box;
    margin: 6px 0 0;
    overflow: hidden;
    font-size: 12px;
    line-height: 1.45;
    color: var(--text-secondary);
    white-space: pre-line;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
</style>
