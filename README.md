# histolog

Undo for Cmd+K in [Ghostty](https://ghostty.org).

Every time you clear a pane, its scrollback is saved to a file first. The
`histolog` app lets you browse and search those saved files later. It's a
stand-in for iTerm2's "Instant Replay".

The clear still works the way it should: the scrollback really is gone from
the terminal. A copy just lands on disk first.

## Setup

### Requirements

- **Ghostty 1.3 or newer.** Chained keybinds arrived in 1.3. Check with
  `ghostty +version`.
- **zsh.** The keystroke handling is a zsh line-editor widget.
- **Go**, to build the app.

### 1. Install the binary

```sh
go install github.com/davejhilton/histolog@latest
```

Or, from a clone of this repo:

```sh
go install .
```

This puts `histolog` in `$(go env GOPATH)/bin`. Make sure that's on your
`PATH`.

### 2. Load the zsh integration

Add this to `~/.zshrc`, or to a file in `~/.oh-my-zsh/custom/`:

```zsh
eval "$(histolog init zsh)"
```

Open a new shell, or run `exec zsh`. The integration only turns on inside
Ghostty.

### 3. Add the Ghostty keybinds

Write the keybinds to a file named `histolog.config` in the same folder as your
Ghostty config, then include it from that config.

Your config is usually in `~/.config/ghostty/`. On macOS it can also be in
`~/Library/Application Support/com.mitchellh.ghostty/`. Run
`ghostty +edit-config` to open whichever one Ghostty uses.

```sh
histolog init ghostty > ~/.config/ghostty/histolog.config
```

Then add this line to your config file (`config.ghostty`, or `config` on
older setups):

```
config-file = ?histolog.config
```

The path is relative to the config file that contains the line. The `?`
means "skip it if the file is missing". Reload the config (Cmd+Shift+, on
macOS) or restart Ghostty.

Delete any copies of these keybinds already in your main config. Included
files load last, so theirs would win anyway, but duplicates are confusing.

If you don't want the Cmd+W binding, delete it from the generated file.

### 4. Try it

Run a command, press Cmd+K, then run `histolog`. The output you just cleared
should be at the top of the list.

### Uninstall

Remove the `eval` line and the `config-file` line, then delete the binary:

```sh
rm "$(go env GOPATH)/bin/histolog"
```

## Using histolog

```sh
histolog              # browse every dump, newest first
histolog some text    # open with a search for "some text" already applied
histolog -- init      # search for a word that is also a command
```

The screen shows a list of dumps on the left and the selected dump on the
right. Each dump opens scrolled to the bottom, where its newest output is.
The bottom line always shows the keys.

| Key | What it does |
|---|---|
| ↑ / ↓ (or ← / →) | Previous / next dump. Clicking a dump works too. |
| Wheel, PgUp / PgDn, Space, Ctrl+U / Ctrl+D | Scroll the dump |
| Home / End | Jump to the top / bottom of the dump |
| `/` | Search all dumps as you type |
| `n` / `N` | Next / previous match, crossing into other dumps |
| Esc | Clear the search, or quit if there isn't one |
| Enter | Open the dump in `less` at the current match |
| `D` (Shift+D) | Delete the dump. Enter or `y` confirms; `n`, `q` or Esc cancels. |
| `R` | Reload the list |
| `q` | Quit |

**Search** narrows the list to dumps that contain your text, with a match
count beside each. It's case-insensitive unless your search has a capital
letter. While the search box is open, ↑ / ↓ step through matches.

**To copy text**, press Enter to open the dump in `less` and select there.
`histolog` captures the mouse, so dragging inside it won't select text.

## Commands

| Command | What it does |
|---|---|
| `histolog [-dir DIR] [TEXT...]` | Browse dumps, optionally searching for TEXT |
| `histolog save [-tag TAG] FILE` | Save a dump. The zsh widgets call this. |
| `histolog init zsh` | Print the zsh integration |
| `histolog init ghostty` | Print the Ghostty keybinds |

`histolog save` skips the file if it's only noise, writes it to the dump
folder, and deletes all but the newest dumps. It prints nothing on success.

## Configuration

Settings live in `~/.config/histolog/config`, one `key = value` per line.
Lines starting with `#` are comments. The file is optional.

```
# Folder for saved dumps.
dir = ~/.local/state/histolog/scrollback

# How many dumps to keep. Older ones are deleted on save.
keep = 50

# A line that doesn't count. Repeat the key to add more patterns.
ignore = ^➜ [^$]*\$([[:space:]].*)?$
```

| Key | Default | Meaning |
|---|---|---|
| `dir` | `~/.local/state/histolog/scrollback` | Where dumps are saved and read |
| `keep` | `50` | How many dumps to keep |
| `ignore` | blank lines, `^Last login: ` | Regexes for lines that don't count |

**Precedence**, highest first: the `-dir` flag, the `HISTOLOG_DIR`
environment variable, the config file, then the defaults. Only `dir` has a
flag and an environment variable.

### Skipping empty dumps

A dump is skipped when every line matches at least one `ignore` pattern.
The defaults cover blank lines and the macOS `Last login:` banner. Each
`ignore` line adds to the list. An empty `ignore =` clears the list,
defaults included, so you can start over.

Add a pattern for your own prompt so a pane with only prompts in it isn't
saved. For a prompt like `➜ mac:foo daveh$`, or `➜ mac:histolog git:main daveh$`
inside a git repo:

```
ignore = ^➜ [^$]*\$([[:space:]].*)?$
```

This matches a line that starts with `➜ ` and runs up to the first `$`,
whatever is in between, so it covers the prompt in and out of git repos. The
`([[:space:]].*)?` part also matches a command typed after the prompt.

So a dump of prompts and commands with no output is skipped, and one with
any output is saved. Commands that print nothing, like `cd`, don't count as
output. An output line that starts with `➜ ` and contains a `$` would be
treated as noise too, which only matters if the dump has nothing else.

Patterns use [Go's regex syntax](https://pkg.go.dev/regexp/syntax).

## How it works

### The save, step by step

When you press Cmd+K, Ghostty runs the chain from `histolog init ghostty`:

1. Ghostty types `\e[9001~` into the shell. This is a made-up key code that
   nothing else uses.
2. Ghostty writes the screen and scrollback to a temp file
   (`write_screen_file`) and types the file's path into the shell
   (`:paste`).
3. Ghostty types `\e[9002~`, another made-up code that marks the end.
4. Ghostty clears the screen and scrollback (`clear_screen`).

On the zsh side, `\e[9001~` is bound to the `_histolog_clear` widget. It
reads the incoming keys with `zle read-command` until it sees `\e[9002~`.
Reading them this way means the path never appears on your prompt, and
anything you had half-typed is left alone.

The widget then runs `histolog save -tag clear <path>`, which saves the dump
as `<dir>/<YYYYMMDD-HHMMSS>-clear-<random>.txt`. The file is written under a
temp name and renamed, so the browser never sees half a dump.

Cmd+W works the same way, except it starts with `\e[9003~`. That widget
saves with the tag `close`, then runs `exit`. The shell exiting is what
closes the pane.

The generated zsh code calls `histolog` by its full path, so it doesn't
depend on your `PATH`. If you move the binary, open a new shell.

### Key codes

| Code | Bound to | Meaning |
|---|---|---|
| `\e[9001~` | `_histolog_clear` | Start a save, then clear |
| `\e[9003~` | `_histolog_close` | Start a save, then exit the shell |
| `\e[9002~` | `_histolog_noop` | End of the path |

`\e[9002~` gets a do-nothing binding so zsh reads it as one key. That's what
lets the reading loop recognize it.

### Why it's built this way

Each piece works around something Ghostty or zsh doesn't offer directly:

- **No fixed-path dump.** Ghostty's dump actions only write to a temp file.
  They can copy its path, paste it, or open it. Pasting is the only option
  that doesn't touch the clipboard or pop open an editor, so the shell does
  the saving.
- **The paste isn't bracketed.** Ghostty types the path as plain keystrokes,
  which is why the widget reads keys itself rather than catching a paste.
- **Only zsh can catch the keys.** The keystrokes arrive at zsh's line
  editor, so the widgets have to live in zsh. Everything after "here's the
  temp path" lives in Go.
- **Ghostty does the clearing.** In Ghostty 1.4, zsh's own clear-screen can
  put the cleared output back into scrollback. Ghostty's `clear_screen`
  really erases it, so the chain ends with that. The zsh integration also
  wraps zsh's clear-screen to erase scrollback after it redraws, which fixes
  the same problem for Ctrl+L.
- **No close event.** Ghostty has no hook that runs when a pane closes, so
  saving on close can only hang off a keybind.
- **Plain text only.** Ghostty's dump actions have no option to keep colors.

### Code layout

| File | What it holds |
|---|---|
| `main.go` | Command dispatch |
| `browse.go` | The interactive browser |
| `save.go` | `histolog save`: noise check, writing, pruning |
| `config.go` | Config file, environment and defaults |
| `init.go` | The generated zsh and Ghostty snippets |
| `histolog_test.go` | Tests for saving, pruning and config |

Run the tests with `go test ./...`.

## Limitations

- **The keybinds only work at a zsh prompt.** In vim, `less`, a running
  server or an SSH session, the key codes and path get typed into that
  program instead. This matters most for Cmd+W: use a plain `close_surface`
  binding for panes running something else.
- **Other ways of closing don't save.** Clicking a tab's ✕ or closing a whole
  window skips the save.
- **Background jobs block Cmd+W.** zsh warns and stays open on the first
  `exit`, the same as typing it. Press Cmd+W again.
- **Disk use.** Each dump can be as large as your scrollback buffer.

## Troubleshooting

**Nothing gets saved.** First check what Cmd+K sends. Run this, press
Cmd+K, then press Ctrl+C:

```sh
printf '\e[?2004h'; cat -v; printf '\e[?2004l'
```

You should see `^[[9001~`, then a temp file path, then `^[[9002~`. If you
don't, the Ghostty keybinds aren't loaded.

If the keys look right, check that the dump isn't being skipped as noise,
and that `histolog save` works on its own:

```sh
echo hello > /tmp/test.txt && histolog save /tmp/test.txt && histolog
```

**"histolog: couldn't save scrollback" under the prompt.** `histolog save`
failed. Run the command above to see the error.

**The path shows up on the prompt.** The zsh integration isn't loaded in that
shell. Check with `bindkey '\e[9001~'`. It should print `_histolog_clear`.

**The scrollback isn't really cleared.** Make sure the Cmd+K chain ends with
`chain=clear_screen`.

## License

MIT. See [LICENSE](LICENSE).
