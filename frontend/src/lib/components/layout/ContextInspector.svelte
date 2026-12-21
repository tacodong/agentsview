<script lang="ts">
  import { Button, Disclosure, Modal, TextInput } from "@kenn-io/kit-ui";
  import { m } from "../../i18n/index.js";
  import { sessions } from "../../stores/sessions.svelte.js";
  import type { Session } from "../../api/types.js";
  import { measure, readContext, thresholdPreview, type ContextEvent } from "./contextInspector.js";

  let { session }: { session: Session } = $props();
  let open = $state(false);
  let events = $state.raw<ContextEvent[]>([]);
  let loading = $state(false);
  let failed = $state(false);
  let selected = $state<number | null>(null);
  let limit = $state("");
  let configuredLimit = $state<number | null>(null);
  let count = $state(30);
  const colors = [
    "blue",
    "violet",
    "teal",
    "amber",
    "orange",
    "purple",
    "green",
    "rose",
    "coral",
    "blue",
    "teal",
    "amber",
  ];
  const labels = [
    m.analytics_messages(),
    m.analytics_tool_calls(),
    m.ctx_results(),
    m.ctx_summary(),
    m.ctx_system(),
    m.ctx_project(),
    m.shared_refresh_step_skills(),
    m.ctx_memory(),
    m.ctx_agents(),
    m.ctx_tools(),
    m.ctx_mcp(),
    m.ctx_deferred(),
  ];
  const number = (n: number | null) => (n === null ? m.ctx_unavailable() : n.toLocaleString());
  const current = $derived(events.find((e) => e.position === selected) ?? events[0]);
  const sample = $derived(current?.request ? measure(current.request) : null);
  const effectiveLimit = $derived(limit || configuredLimit?.toString() || "");
  const preview = $derived(
    sample ? thresholdPreview(effectiveLimit, sample.window, sample.input) : null,
  );
  const groups = [
    { title: m.ctx_conversation(), start: 0, end: 4 },
    { title: m.ctx_instructions(), start: 4, end: 9 },
    { title: m.ctx_definitions(), start: 9, end: 12 },
  ];

  $effect(() => {
    if (!open) return;
    const id = session.id;
    // Refresh on a live transcript revision, including a usage-only append.
    void session.transcript_revision;
    void session.message_count;
    void session.total_output_tokens;
    void sessions.activeSessionUsageVersion;
    const controller = new AbortController();
    loading = true;
    failed = false;
    readContext(id, controller.signal)
      .then((rows) => {
        if (!controller.signal.aborted) {
          events = rows.events;
          configuredLimit = rows.configuredLimit;
          loading = false;
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          failed = true;
          loading = false;
        }
      });
    return () => controller.abort();
  });
  function close() {
    open = false;
    selected = null;
    limit = "";
    configuredLimit = null;
    count = 30;
    events = [];
  }
</script>

<Button size="sm" surface="soft" label={m.ctx_title()} onclick={() => (open = true)}/>
{#if open}
  <Modal title={m.ctx_title()} closeLabel={m.perf_close()} width="660px" maxWidth="min(660px, calc(100vw - 32px))" onclose={close}>
    <div class="inspector">
      {#if loading}
        <p role="status">{m.session_breadcrumb_usage_breakdown_loading()}</p>
      {:else if failed}
        <p role="alert">{m.session_breadcrumb_failed()}</p>
      {:else if !current}
        <p>{m.ctx_empty()}</p>
      {:else}
        {#if sample && current.request}
          <div class="row">
            <strong>{m.ctx_request({n:current.request.ordinal})} · {current.request.model}</strong>
            {#if sample.free !== null && sample.window && sample.input !== null}
              <strong>{(sample.input/sample.window).toLocaleString(undefined,{style:"percent",maximumFractionDigits:1})}</strong>
            {/if}
          </div>
          <div class="metrics">
            <div>{m.ctx_measured()}<b>{number(sample.input)}</b></div>
            <div>{m.ctx_window()}<b>{number(sample.window)}</b></div>
            <div>{m.ctx_free()}<b>{number(sample.free)}</b></div>
          </div>
          {@const denominator=sample.free !== null?sample.window:sample.input}
          {#if denominator && sample.input !== null}
            <div class="bar" aria-hidden="true">
              {#if sample.unknown !== null}
                {#each sample.parts as part, i}
                  {#if part.tokens}
                    <span title={labels[i]} style:background={'var(--accent-'+colors[i]+')'} style:width={part.tokens/denominator*100+"%"}></span>
                  {/if}
                {/each}
                <span class="unknown" style:width={sample.unknown/denominator*100+"%"}></span>
              {:else}
                <span style:background="var(--accent-blue)" style:width={sample.input/denominator*100+"%"}></span>
              {/if}
            </div>
            {#if sample.free === null}<p>{m.ctx_input_only()}</p>{/if}
          {/if}
          <div class="row">
            <strong>{m.ctx_estimates()}</strong>
            {#if sample.unknown !== null}<span><i class="unknown"></i>{m.ctx_unknown()} · {number(sample.unknown)}</span>{/if}
          </div>
          {#if sample.unknown === null && sample.input !== null}<p class="warning">{m.ctx_over()}</p>{/if}
          {#each groups as group}
            {@const parts=sample.parts.slice(group.start,group.end)}
            {@const total=parts.reduce((sum,p) => sum+(p.tokens??0),0)}
            <Disclosure variant="plain" title={group.title} open={group.start === 0}>
              {#snippet meta()}<strong>{total?'≈ '+number(total):m.ctx_unavailable()}</strong>{/snippet}
              {#each parts as part, i}
                <div class="row detail">
                  <span><i style:background={'var(--accent-'+colors[group.start+i]+')'}></i>{labels[group.start+i]}</span>
                  <span>{part.tokens?'≈ '+number(part.tokens):m.ctx_unavailable()}</span>
                </div>
              {/each}
            </Disclosure>
          {/each}
          <p>{m.ctx_method()}</p>
          <div class="metrics">
            <div>{m.ctx_cached()}<b>{number(sample.cached)}</b></div>
            <div>{m.ctx_uncached()}<b>{number(sample.uncached)}</b></div>
            <div>{m.usage_output()}<b>{number(sample.output)}</b></div>
          </div>
          <Disclosure variant="plain" title={m.ctx_threshold()} open={configuredLimit !== null}>
            {#snippet meta()}
              {#if configuredLimit !== null && !limit}<strong>{number(configuredLimit)}</strong>{/if}
            {/snippet}
            <p>{configuredLimit === null ? m.ctx_limit_help() : m.ctx_configured({value:number(configuredLimit)})}</p>
            {#if sample.window}
              <TextInput ariaLabel={m.ctx_threshold()} inputmode="numeric" placeholder={configuredLimit === null ? m.ctx_threshold() : number(configuredLimit)} bind:value={limit} invalid={!!limit && !preview}/>
              {#if preview}
                <div class="row"><span>{m.ctx_buffer()}</span><strong>{number(preview.buffer)}</strong></div>
                <div class="row"><span>{m.ctx_remaining()}</span><strong>{number(preview.remaining)}</strong></div>
              {:else if effectiveLimit}<p class="warning">{m.ctx_range({max:number(sample.window)})}</p>{/if}
            {/if}
          </Disclosure>
        {:else}
          <strong>{m.ctx_compact()}</strong>
          <p>{m.ctx_after()}</p>
        {/if}
        <h3>{m.ctx_history()}</h3>
        <div class="history">
          {#each events.slice(0,count) as event (event.position)}
            {@const r=event.request}
            {@const point=r?measure(r):null}
            <div class="entry" class:active={current === event}>
              <Button size="sm" tone={current === event?"info":"neutral"} surface="soft" label={r?m.ctx_request({n:r.ordinal}):m.ctx_compact()} onclick={() => (selected = event.position)}/>
              <span>{event.timestamp?new Date(event.timestamp).toLocaleTimeString():""}</span>
              {#if point}
                <div class="mini" aria-hidden="true">
                  {#if point.window && point.free !== null && point.input !== null}<span style:width={point.input/point.window*100+"%"}></span>{/if}
                </div>
                <strong>{number(point.input)}</strong>
              {/if}
            </div>
          {/each}
          {#if events.length>count}<Button size="sm" label={m.ctx_more()} onclick={() => (count += 30)}/>{/if}
        </div>
      {/if}
    </div>
  </Modal>
{/if}

<style>
  .inspector {
    font-size: var(--font-size-sm);
    color: var(--text-primary);
    font-variant-numeric: tabular-nums;
    line-height: 1.5;
    white-space: normal;
  }
  .row,
  .entry {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    justify-content: space-between;
    min-height: 26px;
    flex-wrap: wrap;
  }
  .metrics {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-2);
    margin: var(--space-3) 0;
    color: var(--text-secondary);
    overflow-wrap: anywhere;
  }
  b {
    display: block;
    font-size: 1.25em;
    color: var(--text-primary);
  }
  .bar,
  .mini {
    display: flex;
    background: var(--bg-surface-hover);
    border-radius: 4px;
    overflow: hidden;
  }
  .bar {
    height: 16px;
    margin-bottom: var(--space-3);
    outline: 1px solid var(--border-muted);
  }
  .mini {
    height: 6px;
    flex: 1;
  }
  .mini span {
    background: var(--accent-blue);
  }
  .unknown {
    background: repeating-linear-gradient(
      120deg,
      var(--text-muted) 0 2px,
      var(--border-muted) 2px 5px
    );
  }
  i {
    display: inline-block;
    width: 10px;
    height: 10px;
    border-radius: 2px;
    margin-right: var(--space-2);
  }
  p,
  .detail,
  .entry {
    color: var(--text-secondary);
    font-size: var(--font-size-xs);
  }
  .detail {
    padding-inline-start: var(--space-5);
  }
  p {
    margin: var(--space-2) 0;
  }
  .warning {
    color: var(--accent-amber);
  }
  h3 {
    font-size: inherit;
    border-top: 1px solid var(--border-muted);
    padding-top: var(--space-3);
    margin: var(--space-3) 0 var(--space-2);
  }
  .history {
    max-height: 180px;
    overflow: auto;
  }
  .entry {
    justify-content: flex-start;
    padding: var(--space-1);
  }
  .entry strong {
    text-align: right;
    min-width: 6em;
  }
  .active {
    background: var(--bg-surface-hover);
    border-radius: 4px;
  }
</style>
