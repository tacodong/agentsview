---
title: Fleet
description: See agent sessions across your own machines without moving any transcript between them
---

Use the **Fleet** page to see what your coding agents are doing on each of your
machines from one place: which sessions are working, which need you, and which
have finished, with each one's agent, project, branch, token totals, and last
activity. Open it from the **Fleet** tab in the header, or go directly to
`/fleet`.

Only metadata crosses machines. Each machine summarizes its own archive and
keeps every transcript. No prompt, reply, question, tool output, session
title, or working directory is sent, and nothing is written into any archive:
the daemon showing the page holds the other machines' summaries in memory.

## What each machine sends

For each top-level session whose last activity falls in the last 48 hours, a
machine sends:

| Field                    | Meaning                                                                                                    |
| ------------------------ | ---------------------------------------------------------------------------------------------------------- |
| Session ID               | The session's ID in that machine's archive                                                                 |
| Agent, project, machine  | The agent, the project the archive assigned, and the machine name the archive recorded                    |
| Git branch               | The branch the session recorded, when it recorded one                                                     |
| Status                   | Working, waiting, idle, stale, unclean, or quiet, as the session list's status dot shows it               |
| Needs Attention kind     | The [Needs Attention](/docs/needs-attention/) group, evidence, and signal, without the quoted text        |
| Automated                | Whether the session is an automated run                                                                    |
| Started and last active  | Timestamps                                                                                                 |
| Message counts           | All messages and user messages                                                                             |
| Token totals             | Output tokens and peak context tokens                                                                      |

Session titles are left out because they usually come from the first prompt.

## Add your machines

On the machine whose daemon you open in the browser, add one `[[fleet_hosts]]`
entry per other machine to `config.toml`, then restart the daemon:

```toml
[[fleet_hosts]]
host = "laptop"                        # the name shown on the Fleet page

[[fleet_hosts]]
host = "linux-box"
destination = "user@linux-box.example.com" # optional; defaults to host
```

`destination` is the argument passed to `ssh`, so it can be a `~/.ssh/config`
alias. Each `host` must be unique.

The Fleet page reaches these machines the way
[SSH remote sync](/docs/remote-access/#ssh-remote-sync) does, with the same key
requirements, binary installation, and limits. Your SSH key is the only
credential: no AgentsView token leaves any machine, and the other machines need
no open port. A daemon started by a service manager needs an SSH agent it can
reach, or a key without a passphrase.

The first fetch from a machine can take a minute while AgentsView installs
itself under `~/.cache/agentsview/bin/` there. The other machine reads its own
archive read-only; it doesn't need a running daemon.

## Refresh and failures

The page refreshes every 30 seconds while it is open. The daemon fetches each
machine at most once a minute and shares one fetch between viewers. A page
waits up to 20 seconds for a fetch and then shows a slower machine as
**Fetching**.

When a fetch fails, the machine shows **Fetch failed** with a short reason,
such as an unreachable host, and keeps the sessions from its last successful
fetch.

Run the same AgentsView release on every machine. The page runs its own
release on each other machine, and that release can't read an archive an older
release wrote. Such a machine reports that it needs an upgrade. A machine whose
`agentsview` on `PATH` predates the Fleet page reports an unknown remote-sync
operation.

Sessions on this machine link to their transcripts. Sessions on other machines
show their session ID only; open AgentsView on that machine to read one.
