# Meaw AI roadmap

Baseline: `609d5f7` plus local cat animation. Status reflects source inspection. Update after each milestone with validation and remaining risks.

## M1 — Terminal UI/UX · Implemented locally

Dependencies: current Go module, internal/tui, internal/config, agent events and provider usage. Preserve package boundaries, user configuration, workspace journals and single-binary delivery.

Baseline: streaming chat, animated cat, Plan pane, model and connection pickers, session resume/export, token totals, keyboard help, narrow and wide layouts, approval and diff review.

### Acceptance criteria

1. Welcome and theme. Add original ASCII branding to empty chat with workspace, model and actions. Retain the cat. Validate optional TOML colors. Defaults: background #0D0D12, surface #17171F, primary #926EE4, secondary #B794F6, text #E4E4E7, muted #858595, success #50FA7B, error #FF5555, warning #F1FA8C. Verify legacy configs, limited colors and monochrome labels.
2. Multiline composer. Preserve Enter to send, add a newline shortcut and retain pasted line breaks. Bound composer height. Test Unicode, cancellation and focus isolation from key entry, approvals, plan edits and editor input.
3. Commands and selectors. Share metadata across help, searchable palette and slash completion. Preserve Tab pane switching, Ctrl+P planning, Ctrl+B open, Ctrl+O diffs and review keys. Reuse model selection. Expose existing Build and Plan behavior through the agent selector. Test filtering, selection, dismissal and arguments.
4. Transcript and tools. Render sanitized Markdown and highlighted fenced code. Preserve raw history and exports. Add bounded collapsible tool calls and results from structured events. Keep full approvals and scroll gates. Test partial fences, controls, long lines, cancellation and approval after resize.
5. Session tabs and usage. Reuse workspace journals. Preserve drafts, history and models across switches. Prevent switching during pending actions. Never transfer grants or replay tools. Distinguish cumulative tokens from current context; mark unknown values unavailable. Test older sessions, stale writes and isolation.
6. M1 validation. Exercise 32×9, 63/64-column boundaries, wide layouts, live resize and delayed local responses. Keep slow I/O outside the update loop, cancel background jobs and ignore stale results. Document controls and justify new dependencies. Run `go test ./...`, `go test -race ./...`, `go vet ./...`, `golangci-lint run` and `go build ./cmd/meaw`. Record unavailable checks.

### M1 results

- Added welcome art, theme configuration, a multiline composer, command search and completion, Build/Plan selection, keyboard access to models, tool inspection and isolated chat tabs. Session listing and loading run asynchronously and support cancellation.
- The header reports cumulative usage and last input tokens where available. Context budgeting belongs to M4. Rendering covers common Markdown constructs and lexical highlighting for fenced code. Tool previews are bounded independently of the approval gate.
- Reused existing dependencies. The journal adds an optional usage field. Existing profiles and journal entries remain readable.
- Linux: 39 tests passed normally and under race detection. Vet, lint, build and scoped whitespace checks passed. A pseudo-terminal with a local streaming stub exercised multiline input, command filtering, output, usage, monochrome display and resize. Windows amd64 and macOS arm64 cross-builds passed; native execution remains unverified.
- Next: M2. No later milestone has been started in this change.

## Later milestones

| Milestone | Status and dependencies | Acceptance criteria |
| --- | --- | --- |
| M2 Codebase intelligence | Partial: rooted tools, Git exclusions, sensitive path checks and bounded search. Requires M1. | Resolve file, directory and line mentions through fuzzy discovery and an incremental repository map. Select relevant context. Test invalidation, escapes, Git and Meaw ignores, secrets, binaries and generated files. Require trust for AGENTS.md. |
| M3 Agent engine | Partial: Build, approved Plan, tool schemas, tasks, cancellation, fixed limits. Requires M1–M2. | Enforce registry permissions at execution for Build, Plan, Ask, Explore, Debug, Review, Test, Refactor and Docs. Test denied tools, configurable limits, timeouts, repetition, bounded recovery and reviewed multi-file changes. Preserve plan approval. |
| M4 Token optimization | Partial: profiles, totals and output limits. Requires M2–M3. | Fit model budgets through deduplication, incremental excerpts, summaries and compaction. Preserve tool/result pairs. Test small contexts on Ollama, llama.cpp, LM Studio and compatible endpoints. Report costs only from known pricing. |
| M5 Editor | Partial: one UTF-8 buffer up to 64 KiB, find, conflict-safe save, discard protection and snapshots. Requires M1–M3. | Verify explorer, tabs, syntax, line numbers, replace, indentation, bracket matching, go-to-line, undo/redo, approved inline AI edits and side-by-side diffs. Test large files and unsaved buffers. |
| M6 MCP and skills | Missing. Requires M2–M3. | Test trusted global and project configurations for stdio and remote servers, GitHub MCP, custom tools, lazy SKILL.md loading and clean shutdown. Untrusted projects cannot start servers or run tools. |
| M7 Git integration | Partial: ignore checks, reviewed diffs and local undo. Requires M3 and M5. | Test status, branches, diffs, selected staging, commit suggestions, PR review, worktrees and persistent reversible checkpoints. Preserve unrelated staged and unstaged changes. |
| M8 LSP | Missing. Requires M5. | Discover and start trusted servers on demand. Verify diagnostics, definitions, references, hover, completion and shutdown. |
| M9 Multi-agent | Missing. Requires M3, M4 and M7. | Bound delegation, context and task budgets. Test parallel read-only work, isolated worktree edits, cancellation, conflicts and result aggregation. |
| M10 Extensibility | Missing beyond fixed commands and CLI flags. Requires M1, M3 and M6. | Validate plugins, custom commands, agents, themes and bindings. Test headless JSON output, exit codes and safe denial without interactive approval. |
| M11 Desktop | Missing. Requires M5 and M10. | Reuse Go services behind an authenticated local API. Test unauthorized access, chat, explorer, terminal, editing and approval independently of the TUI. |
| M12 Production readiness | Partial: tests, CI, GoReleaser, checksums and installers. Applies throughout; final gate after M11. | Measure startup and memory. Run regression, integration and race checks. Verify Linux/macOS/Windows packaging, installation, upgrades and documentation. |

Preserve workspace boundaries and unrelated changes. Never store credentials in transcripts. No commits, pushes or releases without explicit permission.
