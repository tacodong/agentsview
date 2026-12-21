---
title: Vikunja Task Links
description: See which Vikunja task a session worked on, and list a task's sessions
---

If your agents track work in [Vikunja](https://vikunja.io), AgentsView shows
which task each session worked on. The links appear in the session header, in
the session details panel, and on the [Needs Attention](/docs/needs-attention/)
page. AgentsView only reads Vikunja: it never creates or edits tasks or
comments.

## Where links come from

A session links to a task in two ways:

- **From the agent.** The session called the Vikunja MCP server to change the
  task: it posted, edited, or deleted a comment, updated the task, or changed
  its assignees. AgentsView reads the `task` argument of those calls, for both
  Claude Code (`mcp__vikunja__task_comments_create` and the like) and Codex
  code-mode scripts (`tools.mcp__vikunja__task_comments_create({task: 42, ...})`).
  Reads, searches, and task creation don't count, because sessions often read
  tasks they don't work on. Task URLs and `#42` mentions in prompts are not
  used either; they name the wrong task too often.
- **By hand.** In the session details panel, select **Link task** and enter a
  task number, `#42`, or a task URL. AgentsView stores the link as the session
  label `vikunja=42`, so a resync never removes it, and you can also set it
  from the CLI:

  ```bash
  agentsview session label <session-id> vikunja=42
  ```

  Remove a hand-made link with the **×** beside it. A link from the agent stays,
  because it is part of the transcript.

Links come from the archive that already holds the sessions, so older
sessions are linked as soon as you upgrade, with no resync. A Codex script
that passes the task as a variable instead of a number is not linked.

## Sessions on a task

In the session details panel, select **Sessions on this task** under a task to
list every archived session linked to it, newest first, and open any of them.

## Titles and status

Without configuration, links show the task number. Add a `[vikunja]` section to
`config.toml` to open tasks in Vikunja and to show their titles and whether
they are done:

```toml
[vikunja]
url = "https://vikunja.example.com"
# Optional: an API token that can read tasks. Without it, links show numbers only.
token = "tk_..."
```

Create the token in Vikunja under **Settings → API Tokens** and give it only
the permission to read one task (`tasks` → `read_one`). AgentsView sends it
only to `url` over HTTPS, in the `Authorization` header of `GET
/api/v1/tasks/{id}` requests. It never writes the token to logs, API
responses, or the browser. Titles are cached for five minutes; when Vikunja is
unreachable or the token lacks access, links fall back to task numbers and
AgentsView tries again a minute later.

## API

The UI reads two routes, both outside the OpenAPI contract and subject to
change:

- `GET /api/v1/vikunja/links?session=<id>&session=<id>` returns each session's
  links (`task_id`, `sources`, and, when available, `url`, `title`, and
  `done`), for up to 200 sessions per request.
- `GET /api/v1/vikunja/tasks/{id}/sessions` returns the sessions linked to a
  task.

Links come from the local archive. A server that reads a PostgreSQL or
ClickHouse mirror returns none.
