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

**Permissions:** Reads, directory listings, and searches can send workspace data to the selected provider automatically. Git exclusions apply when launched at a Git root. Review the entire proposed file or command before pressing `y`; `n` stops the task. Approved shell commands run as your user, outside the file tools' workspace restrictions. Cancellation does not undo completed changes. Planning and undo are still pending.
