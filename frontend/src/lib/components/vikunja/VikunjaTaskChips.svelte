<!-- ABOUTME: Compact Vikunja task links for the session header and Needs Attention rows. -->
<script lang="ts">
  import type { VikunjaTask } from "../../api/vikunja.js";
  import { CircleCheckIcon, ListTodoIcon } from "../../icons.js";
  import { m } from "../../i18n/index.js";

  interface Props {
    tasks: VikunjaTask[];
    /** Show each task's title beside its number. */
    showTitles?: boolean;
  }

  let { tasks, showTitles = false }: Props = $props();

  function tooltip(task: VikunjaTask): string {
    const parts = [
      task.title
        ? m.vikunja_open_task_titled({ title: task.title, id: String(task.task_id) })
        : m.vikunja_open_task({ id: String(task.task_id) }),
    ];
    if (task.done) parts.push(m.vikunja_task_done());
    if (task.sources?.includes("manual") && !task.sources.includes("agent")) {
      parts.push(m.vikunja_source_manual());
    }
    return parts.join(" · ");
  }
</script>

{#if tasks.length > 0}
  <span class="vikunja-chips" role="list" aria-label={m.vikunja_tasks()}>
    {#each tasks as task (task.task_id)}
      <span role="listitem" class="vikunja-chip-item">
        <svelte:element
          this={task.url ? "a" : "span"}
          class="vikunja-chip"
          class:done={task.done}
          href={task.url}
          target={task.url ? "_blank" : undefined}
          rel={task.url ? "noopener noreferrer" : undefined}
          title={tooltip(task)}
        >
          {#if task.done}
            <CircleCheckIcon size="11" strokeWidth="2" aria-hidden="true" />
          {:else}
            <ListTodoIcon size="11" strokeWidth="2" aria-hidden="true" />
          {/if}
          <bdi dir="ltr">#{task.task_id}</bdi>
          {#if showTitles && task.title}
            <span class="vikunja-chip-title">{task.title}</span>
          {/if}
        </svelte:element>
      </span>
    {/each}
  </span>
{/if}

<style>
  .vikunja-chips {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
    min-width: 0;
  }

  .vikunja-chip-item {
    display: inline-flex;
    min-width: 0;
    max-width: 100%;
  }

  .vikunja-chip {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    min-width: 0;
    max-width: 100%;
    padding: 0 5px;
    border: 1px solid var(--border-muted);
    border-radius: 4px;
    color: var(--accent-blue);
    font-size: 11px;
    line-height: 16px;
    text-decoration: none;
    white-space: nowrap;
  }

  a.vikunja-chip:hover,
  a.vikunja-chip:focus-visible {
    border-color: var(--accent-blue);
  }

  .vikunja-chip :global(svg) {
    flex-shrink: 0;
  }

  .vikunja-chip.done {
    color: var(--text-muted);
  }

  .vikunja-chip-title {
    overflow: hidden;
    max-width: 22em;
    color: var(--text-secondary);
    text-overflow: ellipsis;
  }

  .vikunja-chip.done .vikunja-chip-title {
    text-decoration: line-through;
  }
</style>
