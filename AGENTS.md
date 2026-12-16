# Onegit

Onegit is a worktree-centered native Git client for working across many Git repositories. Read [ARCHITECTURE.md](ARCHITECTURE.md) in full before coding, then the relevant subjects. Go commands run at the repository root.

## Principles

- Separate confirmed goals, proposals, open questions and implemented behavior. Never claim a feature works without code and verification.
- Never add background polling or live file watching without asking first.
- Prefer NSGo's `ui` components and shells; add reusable UI capabilities in NSGo rather than wrapping them in Onegit.
- Read the version-matched NSGo source (`go list -m -f '{{.Dir}}' github.com/nsgo-dev/nsgo`) before using its primitives. Components never perform I/O or start processes while building.
- Never delete user work, reset branches or switch a worktree's branch without an explicit user action.
- Tests use temporary storage and repositories, never `~/.onegit/`.

## Working with the user

- Never create sub-Agents or Git worktrees; work directly in the current checkout.
- Consume NSGo via `go.mod`; never copy its code or add a `replace` directive without agreement. Discuss any NSGo change first, then follow that repository's instructions.
- Run the NSGo CLI via `go tool nsgo`; never install it globally.
- Commit only when authorized; never push, tag or publish without authorization. Publishing a named version covers its release commit, tag and pushes; preparing a release or editing docs does not.
- Use Conventional Commits naming the outcome in the product's words, such as `feat: delete refs from their menu`, with no body unless breaking.
- Never launch the app, `go tool nsgo dev` or anything opening windows, dialogs or the Dock; the user reviews UI natively. Report what you could not verify.

## Verification

- While iterating, run `gofmt -l .` and `GOWORK=off go test` only for affected packages, narrowed with `-run` where helpful.
- Before handing off, run the commands in [README Development](README.md#development) once (skip `go tool nsgo build` unless packaging changed) and `git diff --check`; skip reruns when nothing changed.
- Test UI headlessly with `nsgotest` in a desktop environment, injecting native pickers and platform calls so tests never open them.
- Add tests for new behavior and bug fixes, extending existing tests where they fit; skip tests for styling, copy, layout tweaks or behavior-preserving refactors.

## Documentation

- Update a document only when a fact its reader needs changes, and repair documents you touch instead of only appending.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries and reasons, not names, fields, defaults or step-by-step behavior.
- Keep documents within budget (`AGENTS.md` 4 KiB, READMEs 16 KiB, `ARCHITECTURE.md` 12 KiB, subjects 16 KiB); check size after editing and trim when over.
- Record user-visible outcomes as one-clause bullets with author credits (such as `(#12 by @alice)`) in kebab-case fragments under `changelog.d/` using Keep a Changelog `###` headings, never directly in `CHANGELOG.md`.
- At release time, integrate `changelog.d/` into `CHANGELOG.md` and remove the published section once its GitHub Release is live.
- Never add roadmap files; track planned work and gaps in GitHub Issues.
- Keep `README.md` at the root and translations under `docs/readme/` (including `docs/readme/README.zh-CN.md`) equivalent; other docs, except `docs/public/zh/`, and code comments are English (UI strings and test fixtures follow product content).
- Update the user guides in `docs/public/` ([conventions](docs/public/README.md)) in both languages when behavior they describe changes.
- Keep documentation on the code branch and reconcile it during merges.
