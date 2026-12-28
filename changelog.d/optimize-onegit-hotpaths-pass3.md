### Changed

- Reduce reactive invalidation, list cell recycling, and memory overhead across the commit history list, file trees, commit box, refs sidebar, blame, worktree/commit file listing, submodule status, and line-level staging hot paths.
- Digest ref tree leaf keys with SHA-256 and cache avatar URIs and file-tree row keys to cut per-invalidation allocations.
