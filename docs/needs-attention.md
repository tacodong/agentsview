---
title: Needs Attention
description: See which agent sessions are waiting on you, and whether a transcript record confirms it
---

Use the **Needs Attention** page to see which recent agent sessions need you:
an agent asked you a question, a run stopped on an error, a turn went quiet
before it finished, or an agent finished its turn. Open it from the **Needs
Attention** tab in the header, or go directly to `/attention`.

The page lists top-level sessions whose last activity falls in the last 48
hours, grouped by what they need, most urgent first. Subagent sessions don't
appear on their own; while a subagent is still writing, its parent counts as
active. The list refreshes every 30 seconds while the page is open.

## Confirmed and inferred

Each row says how AgentsView judged it:

- **Confirmed** means the agent wrote a record that states it, such as a
  finished turn or an API-error notice.
- **Inferred** means only silence suggests it. Transcripts don't record a
  permission prompt that is still open or a process that died, so an
  unfinished turn that has gone quiet could be waiting for approval, running a
  long tool, or stopped.

| Group                       | Evidence  | Signal                                                                                                                                             |
| --------------------------- | --------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Asked you a question        | Confirmed | Claude Code `AskUserQuestion` call with no answer, or Codex `request_user_input_async` call in a turn that has finished                            |
| Stopped on an error         | Confirmed | Claude Code API-error notice (for example a rate limit or a failed sign-in) as the last record                                                     |
| May be waiting for approval | Inferred  | Unanswered tool call or unfinished turn, quiet for at least 2 minutes                                                                              |
| Stalled mid-turn            | Inferred  | Unfinished turn, quiet for at least 30 minutes                                                                                                     |
| Finished its turn           | Confirmed | Claude `end_turn`, Codex `task_complete`, or a completed Antigravity IDE reply, in a session a person can answer (not automated runs or subagents) |

Agents that record no turn status are not listed. Codex rollouts record no
approval or error events, so a Codex session waiting for approval appears as
inferred.

## Repository, branch, and worktree

Each row names the session's repository and the branch its transcript
recorded. A session in a linked worktree shows a worktree icon, and the
worktree's name when it differs from the branch. Hover the row's branch to
see the full branch, the worktree, and the folder the session ran in.

Choose **Repository** at the top of the page to group sessions by repository
instead of by what they need. The repository with the most sessions comes
first, and sessions in the same worktree or branch sit together, so agents
working in the same checkout read as one block. The choice is stored in this
browser.

The worktree is derived from the folder path the transcript recorded. Folders
under `.claude/worktrees/`, `.codex/worktrees/`, `.superset/worktrees/`,
`conductor/workspaces/`, and a repository's `.worktrees/` count as worktrees,
and so does a folder named after its branch, such as `web.fix-login` on
`fix-login`. AgentsView reads no files and runs no git commands for this, so a
worktree in another layout shows only its branch. The session list, the
session header, and the session's vitals panel show the same repository,
branch, and worktree.

## Reviewed sessions

Select **Mark reviewed**, or open the session from the list, to hide it. It
comes back when the session has new activity. Reviewed marks are stored in
this browser only, so another browser or computer keeps its own. Turn on
**Show reviewed** to list them again.

## API

The page reads `GET /api/v1/attention`. The response holds `items`, each with
the session, `kind` (`question`, `error`, `pending`, `stalled`, or
`finished`), `evidence` (`confirmed` or `inferred`), the `signal` behind it,
and a short `detail` such as the question or error text. The route is not part
of the OpenAPI contract and may change.
