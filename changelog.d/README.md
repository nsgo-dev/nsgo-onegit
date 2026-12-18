# Changelog fragments

Add one kebab-case `.md` file here per pull request or task with a user-visible change, such as `keep-caret-after-paste.md`.

## Format

```markdown
### Fixed

- Keep the caret after a paste on Linux. (#12 by @alice)
```

- Use only Keep a Changelog `###` headings: `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed` and `Security`.
- Write one short sentence per single-line bullet (120 characters max, excluding references), starting with a verb.
- Never extend a bullet with a colon, semicolon or `which` clause.
- End bullets with issue or pull request numbers and author credits when applicable, such as `(#41 by @alice)`.
- Prefix breaking changes with `Breaking:` under `### Changed` or `### Removed`.
- Record only user-visible outcomes; omit refactors, tests, CI, tooling, docs and internal work.
