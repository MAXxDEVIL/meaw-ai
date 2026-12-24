# meaw-ai
A terminal-first AI coding agent that helps you understand codebases, plan and implement changes, fix bugs, write tests, and run development tools. Flexible AI model integrations keep you in control while bringing coding assistance into your everyday workflow.

## Install

These commands download and run the installer from the latest published [GitHub release](https://github.com/MAXxDEVIL/meaw-ai/releases). They require a release containing both installers. No Go installation or administrator access is needed.

**Linux and macOS**

```sh
curl -fsSL https://github.com/MAXxDEVIL/meaw-ai/releases/latest/download/install.sh | sh
```

The installer writes `~/.local/bin/meaw`. If needed, add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile and restart your shell.

**Windows PowerShell**

```powershell
irm https://github.com/MAXxDEVIL/meaw-ai/releases/latest/download/install.ps1 | iex
```

The installer adds `%LOCALAPPDATA%\Programs\meaw` to your user PATH. Run `meaw --version` to verify installation.

Both scripts check the archive's SHA-256 before installing or replacing the binary. The commands execute remote code. To inspect it first, download the script from the release page and review it before running `sh ./install.sh` or `.\install.ps1`. You can also install the archive manually below.

### Build from source

From a checkout with Go 1.27.5 or newer, run:

```sh
go install ./cmd/meaw
meaw --version
```

Ensure `go env GOBIN` is on your PATH. When it is empty, use the `bin` directory under `go env GOPATH`. Run `meaw` from the project you want to edit. Install Git for ignore checks in Git workspaces.

### Release archives

When a [release](https://github.com/MAXxDEVIL/meaw-ai/releases) is available, download `checksums.txt` and the archive matching your platform. Use `amd64` for Intel/AMD x64, `arm64` for Apple silicon or ARM64. Compare the archive's SHA-256 digest with its entry in `checksums.txt` before extraction.

| Platform | Archive | Verify |
| --- | --- | --- |
| Linux | `meaw_VERSION_linux_ARCH.tar.gz` | `sha256sum ARCHIVE` |
| macOS | `meaw_VERSION_darwin_ARCH.tar.gz` | `shasum -a 256 ARCHIVE` |
| Windows | `meaw_VERSION_windows_ARCH.zip` | `Get-FileHash ARCHIVE -Algorithm SHA256` |

On Linux or macOS, extract the archive into an empty directory. From that directory, run `mkdir -p "$HOME/.local/bin"` and `install -m 755 meaw "$HOME/.local/bin/meaw"`. Add `$HOME/.local/bin` to PATH. On Windows, extract the ZIP and add the folder containing `meaw.exe` to your user PATH. Open a new terminal and verify `meaw --version`. The archives are unsigned.

## First run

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

Use `/model` to list profiles, `/model NAME` to start a fresh chat, `/config` to check the selected endpoint and model, and `/quit` to exit. Press F1 for help, PgUp/PgDn to scroll, and Esc to cancel.

## Terminal controls

Press Enter to send. Use Alt+Enter for a newline (Shift+Enter or Ctrl+J also work when the terminal distinguishes them). Pasted lines stay together. The composer grows to five rows and scrolls longer drafts.

| Keys | Action |
| --- | --- |
| F1 | Show shortcuts. PgUp/PgDn scroll the list. |
| F2 or `/commands` | Search command names and descriptions. Enter fills the prompt; review it and press Enter again to run. |
| `/`, then ↑/↓ and Right | Choose and complete a slash command. Tab still switches panes. |
| F3 or `/agent` | Select Build or Plan. Ctrl+P still toggles planning. |
| F4 or `/tools` | Inspect completed tool calls. Enter expands a call; Esc collapses it. Arguments and results each have an 8 KiB preview limit. Approval screens show the full proposal. |
| F5 or `/model` | Select a model. Use a new tab first to keep the current conversation open. |
| F6 or `/next` | Cycle chat tabs. The header marks the active tab. |
| F7 or `/new` | Start another chat. Drafts, model selection, undo and session grants stay with each tab. |
| `/close` | Close the current tab while keeping at least one open. Saved journals remain available through `/sessions`. |

Session switching is available while idle. Opening a saved session activates its existing tab or loads it into a new tab. Esc cancels journal loading. Drafts last until the application exits.

The header shows cumulative reported tokens and the last request’s input token count. A dash means unavailable. Input tokens describe the context sent to the model, not its maximum capacity. The transcript styles Markdown headings, bullets, quotes, bold, inline code and fenced code. Lightweight highlighting recognizes common keywords, numbers, comments and strings. Exports keep the original text.

### Colors

Override any of these defaults in `~/.meaw/config.toml`. Each value must be a quoted `#RRGGBB` color. Set `NO_COLOR=1` for monochrome terminals.

```toml
[theme]
background = "#0D0D12"
surface = "#17171F"
primary = "#926EE4"
secondary = "#B794F6"
text = "#E4E4E7"
muted = "#858595"
success = "#50FA7B"
error = "#FF5555"
warning = "#F1FA8C"
```

## Providers and accounts

Type `/connect` to choose a connection method. Use ↑/↓ and Enter to select, or Esc to cancel. The Status row shows the active profile. Open it for the full list.

| Command | What it does |
| --- | --- |
| `/status` or `/connect list` | Show the active profile (`*`), model, credential source and endpoint. This checks local settings without testing credentials online. |
| `/connect key [PROFILE]` | Choose a profile or open its masked API key prompt. Never put a key in the command. |
| `/connect link [PROFILE]` | Sign in through a browser with Gemini or OpenRouter. OpenRouter issues a key, shown as `keyring`. |
| `/connect remove [PROFILE]` | Confirm removal of a saved credential. Environment variables and provider-side access remain unchanged. |
| `/connect endpoint [NAME] URL [MODEL] [--key]` | Review a new OpenAI-compatible profile. Press `y` to save it to `~/.meaw/config.toml`. Add `--key` to open the masked prompt after saving. |
| `/connect scan` | Check the three unmodified local presets in parallel for one second. Select a model to start a fresh chat without changing the saved default. |

For example, `/connect endpoint demo http://127.0.0.1:8000/v1` creates a local profile. Start a chat with `/model demo`. Remote endpoints require HTTPS and a model ID, for example `/connect endpoint proxy https://example.org/v1 my-model --key`. For this example, `MEAW_ENDPOINT_PROXY_KEY` overrides the saved key. Omit the name to use `custom`. Choose a unique lowercase name starting with a letter, using letters, digits and underscores.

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

Linux and macOS commands use `/bin/sh`. Windows uses Windows PowerShell without loading profiles. On Windows, cancellation stops the shell but child processes may continue. Keep the `.meaw` directory private to your OS account.

## Development and release

Run `go test -race ./...`, `go vet ./...` and `golangci-lint run` on Linux. Validate packaging with `goreleaser check`. From a clean output directory, run `goreleaser release --snapshot` to build all six archives and `dist/checksums.txt` locally without publishing.

GitHub Actions tests pull requests, pushes to `main`, and version tags on Linux, macOS and Windows. Pushing a `vMAJOR.MINOR.PATCH` tag publishes a GitHub release after tests pass. Each installer checks the archive SHA-256 against `checksums.txt` before installing.
