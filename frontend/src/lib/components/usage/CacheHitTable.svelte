<!-- ABOUTME: Usage panel listing the prompt-cache hit rate of each project or linked Vikunja task. -->
<script lang="ts">
  import { overlayScrollbars, SegmentedControl } from "@kenn-io/kit-ui";
  import { generatedErrorMessage, isAbortError } from "../../api/runtime.js";
  import type { VikunjaTask } from "../../api/vikunja.js";
  import { getVikunjaUsage, type VikunjaUsage } from "../../api/vikunjaUsage.js";
  import { m } from "../../i18n/index.js";
  import { formatMoney, type Money } from "../../money.js";
  import { usage } from "../../stores/usage.svelte.js";
  import { cacheHitRate, formatHitRate } from "../../utils/cacheUse.js";
  import { formatCount } from "../../utils/format.js";
  import LoadError from "../shared/LoadError.svelte";
  import LoadingState from "../shared/LoadingState.svelte";
  import VikunjaTaskChips from "../vikunja/VikunjaTaskChips.svelte";

  type GroupBy = "project" | "task";

  interface Row {
    id: string;
    label: string;
    task?: VikunjaTask;
    sessions?: number;
    uncached: number;
    written: number;
    read: number;
    cost: Money;
  }

  let groupBy = $state<GroupBy>("project");
  let taskUsage = $state<VikunjaUsage | null>(null);
  let taskError = $state<string | null>(null);
  let retries = $state(0);

  const groupOptions = $derived([
    { value: "project" as const, label: m.cache_use_table_project() },
    { value: "task" as const, label: m.cache_use_table_task() },
  ]);

  // Links are read across the whole archive, so tasks load only while shown.
  $effect(() => {
    if (groupBy !== "task" || usage.lastFetchStartedAt === 0) return;
    void retries;
    const filters = usage.requestFilters;
    const controller = new AbortController();
    taskError = null;
    getVikunjaUsage(filters, { signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) taskUsage = data;
      },
      (error: unknown) => {
        if (controller.signal.aborted || isAbortError(error)) return;
        taskUsage = null;
        taskError = generatedErrorMessage(error);
      },
    );
    return () => controller.abort();
  });

  const rows = $derived.by((): Row[] => {
    if (groupBy === "task") {
      return (taskUsage?.tasks ?? []).map((task) => ({
        id: String(task.task_id),
        label: `#${task.task_id}`,
        task,
        sessions: task.sessions,
        uncached: task.input_tokens,
        written: task.cache_creation_tokens,
        read: task.cache_read_tokens,
        cost: task.cost,
      }));
    }
    return (usage.summary?.projectTotals ?? [])
      .map((project) => ({
        id: project.project_key,
        label: project.project || m.insights_page_unassigned_project(),
        uncached: project.inputTokens,
        written: project.cacheCreationTokens,
        read: project.cacheReadTokens,
        cost: project.cost,
      }))
      .filter((row) => promptTokens(row) > 0)
      .sort((a, b) => promptTokens(b) - promptTokens(a));
  });

  function promptTokens(row: Row): number {
    return row.uncached + row.written + row.read;
  }
</script>

<div class="cache-hit-table">
  <div class="panel-header">
    <h3 class="chart-title">{m.cache_use_table_title()}</h3>
    <SegmentedControl
      options={groupOptions}
      value={groupBy}
      ariaLabel={m.cache_use_table_group_by()}
      onchange={(value) => (groupBy = value === "task" ? "task" : "project")}
    />
  </div>

  {#if groupBy === "task" && taskError}
    <LoadError message={taskError} onRetry={() => retries++} telemetry="analytics" />
  {:else if groupBy === "task" && !taskUsage}
    <LoadingState label={m.usage_loading()} />
  {:else if rows.length > 0}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollable region needs keyboard access) -->
    <div
      class="table-scroll"
      role="region"
      tabindex="0"
      aria-label={m.cache_use_table_title()}
      {@attach overlayScrollbars({ axis: "both" })}
    >
      <table>
        <thead>
          <tr>
            <th scope="col" class="name">
              {groupBy === "task" ? m.cache_use_table_task() : m.cache_use_table_project()}
            </th>
            <th scope="col">{m.cache_use_col_rate()}</th>
            <th scope="col">{m.cache_use_col_uncached()}</th>
            <th scope="col">{m.cache_use_col_written()}</th>
            <th scope="col">{m.cache_use_col_read()}</th>
            {#if groupBy === "task"}
              <th scope="col">{m.cache_use_table_sessions()}</th>
            {/if}
            <th scope="col">{m.cache_use_table_cost()}</th>
          </tr>
        </thead>
        <tbody>
          {#each rows as row (row.id)}
            <tr>
              <th scope="row" class="name">
                {#if row.task}
                  <VikunjaTaskChips tasks={[row.task]} showTitles />
                {:else}
                  <bdi>{row.label}</bdi>
                {/if}
              </th>
              <td class="rate">{formatHitRate(cacheHitRate(row.uncached, row.written, row.read))}</td>
              <td>{formatCount(row.uncached)}</td>
              <td>{formatCount(row.written)}</td>
              <td>{formatCount(row.read)}</td>
              {#if row.sessions !== undefined}
                <td>{formatCount(row.sessions)}</td>
              {/if}
              <td>{formatMoney(row.cost)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else if groupBy === "task"}
    <div class="empty">{m.cache_use_table_no_tasks()}</div>
  {:else if usage.summary !== null && !usage.errors.summary && !usage.catchingUp}
    <div class="empty">{m.usage_no_token_data()}</div>
  {/if}

  {#if groupBy === "task" && taskUsage}
    <p class="note">
      {m.cache_use_table_task_note({
        linked: formatCount(taskUsage.linked_sessions),
        total: formatCount(taskUsage.sessions),
      })}
    </p>
  {/if}
</div>

<style>
  .panel-header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 8px;
  }

  .chart-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .table-scroll {
    max-height: 360px;
    overflow: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 11px;
  }

  th,
  td {
    padding: 4px 8px;
    border-bottom: 1px solid var(--border-muted);
    text-align: end;
    white-space: nowrap;
  }

  th {
    color: var(--text-muted);
    font-weight: 500;
  }

  td {
    color: var(--text-secondary);
    font-family: var(--font-mono);
  }

  .name {
    width: 100%;
    text-align: start;
  }

  tbody .name {
    color: var(--text-primary);
  }

  .rate {
    color: var(--text-primary);
    font-weight: 600;
  }

  .note {
    margin-top: 8px;
    color: var(--text-muted);
    font-size: 11px;
  }

  .empty {
    padding: 24px;
    color: var(--text-muted);
    font-size: 12px;
    text-align: center;
  }
</style>
