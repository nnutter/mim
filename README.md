# mim

`mim` is a terminal UI for consulting multiple AI agents simultaneously during research.
Responses are rendered as Markdown with [Glamour v2](https://github.com/charmbracelet/glamour), themed with `designet`, and composed with `bobler`'s `vimarea` modal editor.

## Modes

- **Compare (`compare`, 2 panes)**: Sends your prompt to two researcher agents in parallel and displays their Markdown responses side by side.
- **Synthesize (`synthesize`, 3 panes)**: Sends your prompt to two researcher agents in parallel and automatically feeds both responses into a third synthesizer agent once they finish.

In both modes, you can send follow-up prompts to any multi-selected subset of agents.

## Quick Start

List configured CLI agents and check which binaries are available on `PATH`:

```sh
go run ./cmd/mim agents
```

Launch `mim` in 2-pane compare mode or 3-pane synthesize mode:

```sh
go run ./cmd/mim
go run ./cmd/mim --mode synthesize "Compare SQLite and DuckDB for local analytics"
```

Write a starter TOML config file to `~/.config/mim/config.toml`:

```sh
go run ./cmd/mim config init
```

## Keybindings

| Key | Context | Action |
| --- | --- | --- |
| `ctrl+enter` / `alt+enter` | Prompt | Send prompt to selected targets |
| `enter` | Prompt (Normal) | Send prompt to selected targets |
| `tab` / `shift+tab` | Normal / Pane | Cycle focus between prompt and panes |
| `1`, `2`, `3` / `alt+1..3` | Normal / Insert | Toggle follow-up target selection |
| `a` | Normal / Pane | Select all visible panes as targets |
| `m` | Normal / Pane | Switch between `compare` and `synthesize` mode |
| `ctrl+s` / `s` | Any / Normal | Trigger synthesis in pane 3 |
| `c` | Pane | Cycle agent for focused pane |
| `M` | Pane | Edit model name for focused pane |
| `t` | Pane | Cycle thinking/effort level for focused pane |
| `z` | Pane | Toggle zoomed full-width view for focused pane |
| `j` / `k` / `PgUp` / `PgDn` | Pane | Scroll Markdown viewport |
| `i` | Pane | Return focus to prompt in Insert mode |
| `?` | Normal / Pane | Toggle full help |
| `ctrl+c` | Any | Cancel running agents, or quit if idle |
| `q` | Normal / Pane | Quit |

## Configuration

`mim` reads `$XDG_CONFIG_HOME/mim/config.toml` (falling back to `~/.config/mim/config.toml`) and merges overrides on top of built-in presets for `antigravity`, `claude`, `codex`, and `pi`.

```toml
mode = "synthesize"
theme = "catppuccin-mocha"
researchers = ["codex", "pi"]
synthesizer = "codex"

[agents.codex]
command = "codex"
args = ["exec", "--skip-git-repo-check"]
model = "o3"
thinking = "high"
prompt_mode = "stdin"
```

Built-in presets map `model` and `thinking` to each CLI's flags automatically (`--model` / `-c model_reasoning_effort=...` for `codex`, `--model` / `--thinking` for `pi`, `--model` / `--effort` for `antigravity` and `claude`).
Custom CLIs can set `model_args` and `thinking_args` using `{{model}}` and `{{thinking}}` placeholders.
Each pane header displays `[model · thinking]`.
Pass `--thinking <level>` on launch, or focus a pane and press `c` to cycle its agent, `M` to edit its model, or `t` to cycle its thinking level.

## Theming

Set `DESIGNET_THEME` (for example `catppuccin-mocha`, `catppuccin-latte`, `tokyonight`, `nord`, or `ansi`) or pass `--theme`.
Set `NO_COLOR=1` to disable color output.

## Development

```sh
mise run install   # Install hk git hooks
mise run fix       # Format and apply auto-fixes
mise run validate  # Run all linters and tests
mise run ci-test   # Run tests with -race and -shuffle=on
```
