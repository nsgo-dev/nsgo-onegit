### Changed

- Speed up commit history loading, search, blame, diff alignment, conflict parsing, and repository statistics in `gitview`.

### Fixed

- Stop rebuilding the refs pane on unrelated view updates when a repository has multiple remotes.
- Avoid recomputing the full commit graph layout when selecting commits or updating unrelated view state.
