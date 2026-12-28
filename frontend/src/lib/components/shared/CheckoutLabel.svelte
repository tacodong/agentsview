<script lang="ts">
  import { m } from "../../i18n/index.js";
  import { FolderGit2Icon, GitBranchIcon } from "../../icons.js";
  import { worktreeRepeatsBranch, type SessionCheckout } from "../../utils/checkout.js";

  interface Props {
    checkout: SessionCheckout;
    /** One token only: the branch's last segment (its prefix, such as
     * claude/, is shared by many rows), or the worktree when no branch was
     * recorded. The tooltip keeps the full branch. */
    compact?: boolean;
  }

  let { checkout, compact = false }: Props = $props();

  const branchText = $derived(
    (compact ? checkout.branch.split("/").pop() : checkout.branch) ||
      (checkout.detached ? m.checkout_detached() : ""),
  );
  // A worktree icon on the branch marks a session in a linked worktree, so
  // the worktree's own name shows only when it says something the branch
  // does not.
  const BranchIcon = $derived(checkout.worktree ? FolderGit2Icon : GitBranchIcon);
  const showWorktree = $derived(
    checkout.worktree !== "" &&
      (compact ? branchText === "" : !worktreeRepeatsBranch(checkout)),
  );
  const tooltip = $derived(
    [
      checkout.branch
        ? m.checkout_tooltip_branch({ branch: checkout.branch })
        : checkout.detached
          ? m.checkout_tooltip_detached()
          : m.checkout_tooltip_no_branch(),
      checkout.worktree ? m.checkout_tooltip_worktree({ worktree: checkout.worktree }) : "",
      checkout.folder ? m.checkout_tooltip_folder({ folder: checkout.folder }) : "",
    ]
      .filter(Boolean)
      .join("\n"),
  );
</script>

{#if branchText || checkout.worktree}
  <span class="checkout" title={tooltip}>
    {#if branchText}
      <span class="checkout-part checkout-branch" class:detached={checkout.detached}>
        <BranchIcon size="11" strokeWidth="2" aria-hidden="true" />
        <span class="kit-sr-only">{m.checkout_branch()}</span>
        <span class="checkout-text">{branchText}</span>
      </span>
    {/if}
    {#if showWorktree}
      <span class="checkout-part checkout-worktree">
        <FolderGit2Icon size="11" strokeWidth="2" aria-hidden="true" />
        <span class="kit-sr-only">{m.checkout_worktree()}</span>
        <span class="checkout-text">{checkout.worktree}</span>
      </span>
    {/if}
  </span>
{/if}

<style>
  /* Branch and worktree names are identifiers, so they read in the mono
     face, muted like the other metadata beside them. */
  .checkout {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    max-width: 100%;
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: inherit;
  }

  .checkout-part {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    min-width: 0;
  }

  .checkout-part :global(svg) {
    flex-shrink: 0;
  }

  .checkout-text {
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .detached .checkout-text {
    font-style: italic;
  }
</style>
