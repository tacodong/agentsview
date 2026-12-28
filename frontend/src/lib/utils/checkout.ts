/**
 * Where a session ran: its repository, the branch its transcript recorded,
 * and the linked worktree its recorded folder sits in.
 *
 * Everything comes from fields the session API already carries (project,
 * cwd, git_branch). The worktree is read from the folder path alone: no file
 * is opened and no git command runs, so callers label it as derived. Folders
 * under a protected location, such as a volume mounted under /Volumes on
 * macOS, are never probed by the daemon, which is why the path is the only
 * evidence for most sessions.
 */
export interface SessionCheckout {
  /** The session's project, which already groups worktrees under their repository. */
  repository: string;
  /** The recorded branch; "" when none was recorded or HEAD was detached. */
  branch: string;
  /** The transcript recorded a detached HEAD. */
  detached: boolean;
  /** The linked worktree derived from the folder path; "" when none. */
  worktree: string;
  /** The folder the session recorded. */
  folder: string;
}

export interface CheckoutSource {
  project: string;
  cwd?: string | null;
  git_branch?: string | null;
}

/**
 * Worktree folders that coding-agent tools and worktree helpers create. These
 * are the anchored layouts internal/parser/project.go groups under their
 * repository, plus the `.worktrees` folder internal/db/worktree_candidates.go
 * recognizes; keep the lists in step. `segment` picks the worktree's folder
 * after the marker.
 */
const TOOL_LAYOUTS: { marker: string[]; segment: number; minParts: number }[] = [
  // $REPO/.claude/worktrees/$NAME[/...] (Claude Code)
  { marker: [".claude", "worktrees"], segment: 0, minParts: 1 },
  // ~/.codex/worktrees/$ID/$REPO[/...] (Codex)
  { marker: [".codex", "worktrees"], segment: 0, minParts: 2 },
  // .superset/worktrees/$PROJECT/$BRANCH[/...]
  { marker: [".superset", "worktrees"], segment: 1, minParts: 2 },
  // conductor/workspaces/$PROJECT/$NAME[/...]
  { marker: ["conductor", "workspaces"], segment: 1, minParts: 2 },
  // $REPO/.worktrees/$NAME[/...]
  { marker: [".worktrees"], segment: 0, minParts: 1 },
];

/** Branches a main checkout usually holds; a folder named after one is not a worktree. */
const DEFAULT_BRANCHES = new Set(["main", "master", "trunk", "develop", "dev"]);

function pathParts(path: string): string[] {
  return path.split(/[\\/]+/).filter(Boolean);
}

/** Folder names and project names compare without case or separator style. */
function sameName(a: string, b: string): boolean {
  const norm = (s: string) => s.toLowerCase().replace(/[-.\s]+/g, "_");
  return norm(a) === norm(b);
}

function toolWorktree(parts: string[]): string {
  // The innermost match wins: a worktree made inside another worktree names
  // the inner one.
  for (let i = parts.length - 1; i >= 0; i--) {
    for (const layout of TOOL_LAYOUTS) {
      if (layout.marker.some((name, offset) => parts[i + offset] !== name)) continue;
      const rest = parts.slice(i + layout.marker.length);
      if (rest.length < layout.minParts) continue;
      return rest[layout.segment] ?? "";
    }
  }
  return "";
}

/**
 * A checkout folder named after its branch, as worktree helpers lay them
 * out: `<root>/<repo>/<branch>` or the `<repo>.<branch>` sibling. The branch
 * must not be a default branch and the folder must not be the repository's
 * own name, so a main checkout never reads as a worktree.
 */
function branchFolderWorktree(parts: string[], project: string, branch: string): string {
  const folder = parts[parts.length - 1] ?? "";
  const tail = branch.split("/").pop() ?? "";
  if (!folder || !tail || DEFAULT_BRANCHES.has(tail.toLowerCase())) return "";
  if (sameName(folder, project)) return "";
  if (folder === tail || folder.endsWith(`.${tail}`)) return folder;
  return "";
}

export function sessionCheckout(source: CheckoutSource): SessionCheckout {
  const folder = source.cwd?.trim() ?? "";
  const recorded = source.git_branch?.trim() ?? "";
  const detached = recorded === "HEAD";
  const branch = detached ? "" : recorded;
  const parts = pathParts(folder);
  const worktree = toolWorktree(parts) || branchFolderWorktree(parts, source.project, branch);
  return { repository: source.project, branch, detached, worktree, folder };
}

/** Whether the worktree name only repeats the branch, as tool worktrees named after their branch do. */
export function worktreeRepeatsBranch(checkout: SessionCheckout): boolean {
  if (!checkout.worktree || !checkout.branch) return false;
  const tail = checkout.branch.split("/").pop() ?? "";
  return checkout.worktree === tail || checkout.worktree.endsWith(`.${tail}`);
}

/**
 * The key two sessions share when they ran in the same checkout: the
 * worktree when one was derived, else the branch, else the folder.
 */
export function checkoutKey(checkout: SessionCheckout): string {
  if (checkout.worktree) return `worktree:${checkout.worktree}`;
  if (checkout.branch) return `branch:${checkout.branch}`;
  return `folder:${checkout.folder}`;
}

/**
 * The recorded folder's name when it says something the repository name and
 * worktree do not, such as a subfolder the session started in; "" otherwise.
 */
export function distinctFolderName(checkout: SessionCheckout): string {
  if (checkout.worktree) return "";
  const folder = pathParts(checkout.folder).pop() ?? "";
  return folder && !sameName(folder, checkout.repository) ? folder : "";
}
