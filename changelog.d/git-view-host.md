### Added

- Run the embedded Git view's commands and worktree file access on an injectable host, so apps can show repositories on other machines. (#4, #7 by @oneo-me)

### Changed

- Breaking: Replace the Git view's `Options.Git` with `Options.Host` and the subpackages' exec runners with host runners. (#4, #7 by @oneo-me)
