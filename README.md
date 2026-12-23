# meaw-ai
A terminal-first AI coding agent that helps you understand codebases, plan and implement changes, fix bugs, write tests, and run development tools. Flexible AI model integrations keep you in control while bringing coding assistance into your everyday workflow.

## Run the chat preview

Run `go run ./cmd/meaw` here, or build with `go build -o meaw ./cmd/meaw` and launch the binary from a trusted project directory. The launch directory is the workspace.

By default, Meaw uses the first model listed at `http://127.0.0.1:11434/v1/models`. Choose a model with streaming Chat Completions and tool support. To pin a model or add another endpoint, create `~/.meaw/config.toml`:

```toml
default = "local"

[profiles.local]
base_url = "http://127.0.0.1:11434/v1"
model = "your-installed-model"

[profiles.cloud]
base_url = "https://api.openai.com/v1"
model = "your-model"
key_env = "OPENAI_API_KEY"
```

Keep keys in environment variables. Setting `MEAW_BASE_URL` adds and selects an `env` profile using `MEAW_MODEL` and optional `MEAW_API_KEY`.

Use `/model` to list profiles, `/model NAME` to start a fresh chat, and `/quit` to exit. Press F1 for help, PgUp/PgDn to scroll, and Esc to cancel. Chat history lasts only for the current session.

## Plan and review

`Ctrl+P` or `/plan` toggles Plan mode. Try `/plan add a regression test for the parser`. Plan mode stays on for subsequent requests. Each request starts with read-only tools. The model must submit a checklist before it can propose edits or commands.

- Use the arrow keys to select a task. Press `e` to edit and Enter to save it. Press Enter again to approve the checklist or `d` to decline. Tab switches panes. Checkmarks report the model's progress.
- Read each file diff with PgDn/PgUp. Lines are quoted to show whitespace and control characters. Press `a` to apply or `r` to reject and stop. Earlier changes remain in place.
- `/undo` reverses the last file edit in the current session, including removing a newly created file. It refuses if the content has changed. Private snapshots contain file contents under `~/.meaw/sessions/` and remain on disk after exit. Restarting clears the undo stack.

**Permissions:** Reads, listings, and searches can send workspace data to the selected provider automatically. Git exclusions apply when launched at a Git root. Shell commands run as your user, outside the file tools' workspace restrictions. Undo does not cover shell commands.

Press `y` to run a command once or `n` to deny. For an exact command in this directory, `s` allows repeats this session and `!` allows repeats across restarts. Both require confirmation. Only remember commands you trust even if project scripts change. To revoke all saved grants, close Meaw and remove the permission files under `~/.meaw/permissions/`.
