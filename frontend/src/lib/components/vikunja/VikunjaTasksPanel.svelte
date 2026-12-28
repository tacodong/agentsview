<!-- ABOUTME: Session details content listing the session's Vikunja tasks, with hand-made links and each task's sessions. -->
<script lang="ts">
  import { Button, Chip, IconButton, TextInput } from "@kenn-io/kit-ui";
  import { onDestroy } from "svelte";
  import { patchApiV1SessionsByIdLabels } from "../../api/generated/sessions/sessions.js";
  import { isAbortError } from "../../api/runtime.js";
  import {
    getVikunjaTaskSessions,
    manualLinkLabel,
    parseTaskInput,
    type VikunjaTask,
    type VikunjaTaskSessions,
  } from "../../api/vikunja.js";
  import { m } from "../../i18n/index.js";
  import { CircleCheckIcon, ListTodoIcon, PlusIcon, XIcon } from "../../icons.js";
  import { router } from "../../stores/router.svelte.js";
  import { vikunjaLinks } from "../../stores/vikunjaLinks.svelte.js";
  import { failureMessage } from "../../utils/failure.js";
  import { formatRelativeTime } from "../../utils/format.js";
  import { LatestRead } from "../../utils/latest-read.js";

  interface Props {
    sessionId: string;
    /** Called after a hand-made link changes the session's labels. */
    onLabelsChanged?: () => void;
  }

  let { sessionId, onLabelsChanged }: Props = $props();

  let tasks = $derived(vikunjaLinks.get(sessionId));

  let adding = $state(false);
  let draft = $state("");
  let invalid = $state(false);
  let saving = $state(false);
  let actionError: string | null = $state(null);

  let openTask: number | null = $state(null);
  let taskSessions: VikunjaTaskSessions | null = $state(null);
  let sessionsError: string | null = $state(null);
  const sessionsRead = new LatestRead();

  // The panel stays mounted across sessions; reset per-session state.
  $effect.pre(() => {
    void sessionId;
    adding = false;
    draft = "";
    invalid = false;
    actionError = null;
    closeSessions();
  });

  onDestroy(() => sessionsRead.cancel());

  function title(task: VikunjaTask): string {
    return task.title
      ? m.vikunja_open_task_titled({ title: task.title, id: String(task.task_id) })
      : m.vikunja_open_task({ id: String(task.task_id) });
  }

  function hasManual(task: VikunjaTask): boolean {
    return task.sources?.includes("manual") ?? false;
  }

  async function changeLabel(change: { add?: string[]; remove?: string[] }) {
    saving = true;
    actionError = null;
    try {
      await patchApiV1SessionsByIdLabels({ id: sessionId }, change);
      await vikunjaLinks.load([sessionId], { force: true });
      if (openTask !== null) void loadSessions(openTask);
      onLabelsChanged?.();
      return true;
    } catch (e) {
      actionError = m.vikunja_link_failed({ error: failureMessage(e) });
      return false;
    } finally {
      saving = false;
    }
  }

  async function submit() {
    const id = parseTaskInput(draft);
    if (id === null) {
      invalid = true;
      return;
    }
    if (await changeLabel({ add: [manualLinkLabel(id)] })) {
      adding = false;
      draft = "";
      invalid = false;
    }
  }

  function closeSessions() {
    sessionsRead.cancel();
    openTask = null;
    taskSessions = null;
    sessionsError = null;
  }

  async function loadSessions(taskId: number) {
    const signal = sessionsRead.begin();
    sessionsError = null;
    try {
      const res = await getVikunjaTaskSessions(taskId, { signal });
      if (!sessionsRead.isCurrent(signal)) return;
      taskSessions = res;
    } catch (e) {
      if (isAbortError(e) || !sessionsRead.isCurrent(signal)) return;
      sessionsError = m.vikunja_sessions_failed({ error: failureMessage(e) });
    } finally {
      sessionsRead.finish(signal);
    }
  }

  function toggleSessions(taskId: number) {
    if (openTask === taskId) {
      closeSessions();
      return;
    }
    closeSessions();
    openTask = taskId;
    void loadSessions(taskId);
  }
</script>

<div class="vikunja-panel">
      {#if tasks.length > 0}
        <ul class="vikunja-list">
          {#each tasks as task (task.task_id)}
            <li class="vikunja-task">
              <div class="vikunja-task-row">
                <svelte:element
                  this={task.url ? "a" : "span"}
                  class="vikunja-task-link"
                  class:done={task.done}
                  href={task.url}
                  target={task.url ? "_blank" : undefined}
                  rel={task.url ? "noopener noreferrer" : undefined}
                  title={title(task)}
                >
                  {#if task.done}
                    <CircleCheckIcon size="11" strokeWidth="2" aria-hidden="true" />
                  {:else}
                    <ListTodoIcon size="11" strokeWidth="2" aria-hidden="true" />
                  {/if}
                  <bdi dir="ltr" class="vikunja-task-id">#{task.task_id}</bdi>
                  {#if task.title}<span class="vikunja-task-title">{task.title}</span>{/if}
                </svelte:element>
                {#if task.done}
                  <Chip size="xs" tone="neutral" uppercase={false}>{m.vikunja_task_done()}</Chip>
                {/if}
                {#if hasManual(task) && !task.sources?.includes("agent")}
                  <Chip size="xs" tone="neutral" uppercase={false} title={m.vikunja_source_manual()}>
                    {m.vikunja_source_manual()}
                  </Chip>
                {/if}
                {#if hasManual(task)}
                  <IconButton
                    size="sm"
                    surface="ghost"
                    ariaLabel={m.vikunja_unlink({ id: String(task.task_id) })}
                    disabled={saving}
                    onclick={() => void changeLabel({ remove: [manualLinkLabel(task.task_id)] })}
                  >
                    <XIcon size="12" />
                  </IconButton>
                {/if}
              </div>
              <button
                type="button"
                class="vikunja-sessions-toggle"
                aria-expanded={openTask === task.task_id}
                onclick={() => toggleSessions(task.task_id)}
              >
                {openTask === task.task_id ? m.vikunja_hide_sessions() : m.vikunja_show_sessions()}
              </button>
              {#if openTask === task.task_id}
                {#if sessionsError}
                  <p class="vikunja-note error" role="alert">{sessionsError}</p>
                {:else if !taskSessions}
                  <p class="vikunja-note">{m.vikunja_sessions_loading()}</p>
                {:else}
                  <ul class="vikunja-sessions">
                    {#each taskSessions.sessions as linked (linked.id)}
                      <li>
                        {#if linked.id === sessionId}
                          <span class="vikunja-session current">
                            <span class="vikunja-session-title">{linked.title || m.vikunja_untitled_session()}</span>
                            <span class="vikunja-session-meta">{m.vikunja_this_session()}</span>
                          </span>
                        {:else}
                          <a
                            class="vikunja-session"
                            href={router.buildSessionHref(linked.id)}
                            onclick={(event) => {
                              if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                              event.preventDefault();
                              router.navigateToSession(linked.id);
                            }}
                          >
                            <span class="vikunja-session-title">{linked.title || m.vikunja_untitled_session()}</span>
                            <span class="vikunja-session-meta">
                              {linked.agent}{#if linked.started_at} · {formatRelativeTime(linked.started_at)}{/if}
                            </span>
                          </a>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                  {#if taskSessions.truncated}
                    <p class="vikunja-note">{m.vikunja_sessions_truncated()}</p>
                  {/if}
                {/if}
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if adding}
        <form
          class="vikunja-add"
          onsubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <TextInput
            size="sm"
            block
            autofocus
            bind:value={draft}
            {invalid}
            placeholder={m.vikunja_link_placeholder()}
            ariaLabel={m.vikunja_link_placeholder()}
            oninput={() => (invalid = false)}
            onkeydown={(event) => {
              if (event.key === "Escape") adding = false;
            }}
          />
          <Button size="sm" type="submit" busy={saving}>{m.vikunja_link_submit()}</Button>
          <Button size="sm" surface="soft" onclick={() => (adding = false)}>{m.vikunja_link_cancel()}</Button>
        </form>
        {#if invalid}
          <p class="vikunja-note error" role="alert">{m.vikunja_link_invalid()}</p>
        {/if}
      {:else}
        <button type="button" class="vikunja-add-toggle" onclick={() => (adding = true)}>
          <PlusIcon size="11" strokeWidth="2" aria-hidden="true" />
          {m.vikunja_link_task()}
        </button>
      {/if}
      {#if actionError}
        <p class="vikunja-note error" role="alert">{actionError}</p>
      {/if}
</div>

<style>
  .vikunja-panel {
    display: grid;
    gap: 4px;
    min-width: 0;
  }

  .vikunja-list,
  .vikunja-sessions {
    display: grid;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .vikunja-task {
    display: grid;
    gap: 2px;
    min-width: 0;
  }

  .vikunja-task-row {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
  }

  .vikunja-task-link {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    color: var(--accent-blue);
    font-size: 12px;
    line-height: 1.35;
    text-decoration: none;
  }

  a.vikunja-task-link:hover,
  a.vikunja-task-link:focus-visible {
    text-decoration: underline;
  }

  .vikunja-task-link :global(svg) {
    flex-shrink: 0;
  }

  .vikunja-task-link.done {
    color: var(--text-muted);
  }

  .vikunja-task-title {
    overflow: hidden;
    color: var(--text-primary);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .vikunja-task-link.done .vikunja-task-title {
    color: var(--text-muted);
    text-decoration: line-through;
  }

  .vikunja-sessions-toggle,
  .vikunja-add-toggle {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    justify-self: start;
    padding: 0;
    color: var(--text-muted);
    font-size: 11px;
    cursor: pointer;
  }

  .vikunja-sessions-toggle:hover,
  .vikunja-add-toggle:hover {
    color: var(--accent-blue);
  }

  .vikunja-sessions {
    padding-left: 15px;
  }

  .vikunja-session {
    display: grid;
    min-width: 0;
    color: var(--text-primary);
    font-size: 11px;
    text-decoration: none;
  }

  a.vikunja-session:hover .vikunja-session-title {
    color: var(--accent-blue);
  }

  .vikunja-session-title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .vikunja-session-meta {
    color: var(--text-muted);
  }

  .vikunja-session.current .vikunja-session-title {
    font-weight: 600;
  }

  .vikunja-add {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 4px;
  }

  .vikunja-note {
    margin: 0;
    color: var(--text-muted);
    font-size: 11px;
  }

  .vikunja-note.error {
    color: var(--accent-red);
  }
</style>
