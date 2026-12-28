### Changed

- Reduce CPU and memory overhead across diffs, blame, history, repository statistics, Git LFS, and sidebar tracking.

### Fixed

- Avoid recomputing whitespace-aligned diffs and rebuilding diff views during unrelated UI updates in `gitview`.
- Scope commit selection updates so clicking commits does not trigger full view invalidations.
