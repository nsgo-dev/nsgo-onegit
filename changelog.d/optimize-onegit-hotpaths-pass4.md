### Changed

- Replace hand-rolled timestamp, integer, URL, and issue-link parsers with standard library primitives and migrate JSON decoding across pull requests, Git LFS, and custom commands to `github.com/go-json-experiment/json`.
- Stream string-oriented Git outputs directly into `strings.Builder`, cache avatar email hashes and file-pane line totals, and make commit-row avatar stacks, file-tree rows, blame rows, and file-history rows update in place without rebuilding cells on scroll.
