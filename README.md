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

Use `/model` to list profiles, `/model NAME` to start a fresh chat, and `/quit` to exit. Press F1 for help, PgUp/PgDn to scroll, and Esc to cancel.

## Providers and accounts

Open `/model`, select with the arrows, and press Enter to start a new chat. Press `e` to specify a different model ID, or enter `/model openai gpt-4.1-mini`. Availability, quotas, and pricing depend on your account. Check the selected endpoint before sending private code.

| Profile | Credential |
| --- | --- |
| `local` (Ollama), `lmstudio`, `mlx` | Local endpoints on ports 11434, 1234 and 8080 |
| `openai` | `OPENAI_API_KEY` |
| `anthropic` | `ANTHROPIC_API_KEY` |
| `gemini` | `GEMINI_API_KEY` or `/link gemini` |
| `openrouter` (defaults to `openrouter/free`) | `OPENROUTER_API_KEY` or `/link openrouter` |
| `groq`, `cerebras`, `deepseek` | `GROQ_API_KEY`, `CEREBRAS_API_KEY`, `DEEPSEEK_API_KEY` |
| `mistral`, `xai`, `together`, `huggingface` | `MISTRAL_API_KEY`, `XAI_API_KEY`, `TOGETHER_API_KEY`, `HF_TOKEN` |

For custom TOML profiles set `provider` to `openai` (default Chat Completions), `anthropic` (Messages) or `gemini` (streamGenerateContent). A profile with the same name replaces the whole preset.

- `/login PROFILE` opens a masked input. Paste only into this input. Keys go to the OS keyring. Environment variables take precedence. If the keyring is unavailable, use an environment variable.
- `/link openrouter` starts [OpenRouter PKCE](https://openrouter.ai/docs/use-cases/oauth-pkce) in a local browser. Choose `/model openrouter` after authorization.
- `/link gemini` requires a [Google Desktop OAuth client](https://ai.google.dev/gemini-api/docs/oauth) and a project with the API enabled. Set `MEAW_GOOGLE_CLIENT_ID`, `MEAW_GOOGLE_CLIENT_SECRET`, and `MEAW_GOOGLE_PROJECT`. Review Google's broad `cloud-platform` permission before consenting. For narrower access use a restricted Gemini API key.
- Both links require a browser that can reach the local callback and expire after three minutes. Esc cancels. `/logout PROFILE` removes the local keyring entry. Revoke access separately at the provider if needed.

ChatGPT, Claude subscription and Copilot sign-in are not supported. The OpenAI and Anthropic profiles use separately billed API access.

## Edit a file

Enter `/open relative/path` or press Ctrl+B and type the path. The editor accepts existing UTF-8 files up to 64 KiB inside the workspace. It appears beside chat in terminals at least 64 columns wide. In narrower terminals it fills the window.

- Use arrows, Home, End, PgUp and PgDn to navigate. Type or paste to insert text.
- Press Ctrl+F, enter a case-sensitive search, and press Enter. F3 finds the next match.
- Ctrl+S saves. If the file changed on disk, Meaw refuses to overwrite it. Esc closes the editor and asks before discarding unsaved changes.
- `/undo` also works for manual saves. Opening a file does not send its contents to the model.

## Resume and export

Meaw saves conversation updates after each turn, manual save and undo. Use `/resume` or `/sessions` to select a conversation from the current workspace. Press Enter to open it or Esc to cancel. The original profile and endpoint must still be available. Resuming restores chat, model context, the checklist, and reviewed diffs. It does not replay commands or restore session permissions or the undo stack.

Use `/diff` or Ctrl+O to review prior diff decisions. `/export` writes the visible chat transcript as a private Markdown file and prints its location.

**Privacy:** Local JSONL files and snapshots under `~/.meaw/sessions/` are unencrypted. They can contain prompts, code, file contents, and command output. They remain until you delete them. Review exports before sharing.

## Plan and review

`Ctrl+P` or `/plan` toggles Plan mode. Try `/plan add a regression test for the parser`. Plan mode stays on for subsequent requests. Each request starts with read-only tools. The model must submit a checklist before it can propose edits or commands.

- Use the arrow keys to select a task. Press `e` to edit and Enter to save it. Press Enter again to approve the checklist or `d` to decline. Tab switches panes. Checkmarks report the model's progress.
- Read each file diff with PgDn/PgUp. Lines are quoted to show whitespace and control characters. Press `a` to apply or `r` to reject and stop. Earlier changes remain in place.
- `/undo` reverses the last file edit in the current session, including removing a newly created file. It refuses if the content has changed. Private snapshots contain file contents under `~/.meaw/sessions/` and remain on disk after exit. Restarting clears the undo stack.

**Permissions:** Reads, listings, and searches can send workspace data to the selected provider automatically. Git exclusions apply when launched at a Git root. Shell commands run as your user, outside the file tools' workspace restrictions. Undo does not cover shell commands.

Press `y` to run a command once or `n` to deny. For an exact command in this directory, `s` allows repeats this session and `!` allows repeats across restarts. Both require confirmation. Only remember commands you trust even if project scripts change. To revoke all saved grants, close Meaw and remove the permission files under `~/.meaw/permissions/`.
