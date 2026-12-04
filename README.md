# safe-pass

A Go tool for managing passwords, API keys and tokens. Secrets are AES-256 encrypted and stored in a local Redis/Valkey database behind a master password. It ships with an animated terminal interface built on [Bubble Tea](https://github.com/charmbracelet/bubbletea), and every action is also available as a plain CLI command for scripting.

NOTE: This is still a beta version. If you run into problems please open an issue, and contributions are welcome, see [Contribution](#contribution).

# Table of Content

- [Installation](#installation)
- [Usage](#usage)
- [Themes](#themes)
- [Keybindings](#keybindings)
- [Commands](#commands)
- [Examples](#examples)
- [Contribution](#contribution)
- [License](#license)
- [TO-DO](#to-do)

## Installation

You need `go` (1.24+) and a Redis-compatible database listening on `localhost:6379`.

### Arch Linux

Arch replaced `redis` with [`valkey`](https://valkey.io) (a drop-in compatible fork) in the official repos:

```bash
$ sudo pacman -S --needed go valkey wl-clipboard xclip
$ sudo systemctl enable --now valkey
$ git clone https://github.com/abanoub-samy-farhan/safe-pass
$ cd safe-pass
$ sudo bash setup.sh       # builds as your user, installs to /usr/local/bin
$ sudo safe-pass init      # creates the encryption key and your master password
```

### Debian / Ubuntu

```bash
$ sudo bash setup_redis.sh # installs and starts redis (detects pacman too)
$ sudo bash setup.sh
$ sudo safe-pass init
```

### Manually

```bash
$ go build -o safe-pass .
$ sudo install -Dm755 safe-pass /usr/local/bin/safe-pass
$ sudo safe-pass init
```

`init` creates `~/.config/safe-pass/.env` (a random 256-bit `KEY` and the `BACKUP` directory) if it does not exist, then asks for your master password. Keep the `.env` file safe: without its `KEY` your secrets and backups cannot be decrypted.

Optional environment variables (in the shell or in the `.env` file):

| Variable | Default | Description |
| --- | --- | --- |
| `REDIS_ADDR` | `localhost:6379` | address of Redis/Valkey |
| `REDIS_PASSWORD` | _(empty)_ | password of Redis/Valkey |

**Clipboard:** on Wayland `wl-clipboard` is used, on X11 `xclip` or `xsel`.

**Shell completion:**

```bash
$ safe-pass completion bash | sudo tee /usr/share/bash-completion/completions/safe-pass > /dev/null  # Arch
$ safe-pass completion bash | sudo tee /etc/bash_completion.d/safe-pass > /dev/null                # Debian/Ubuntu
$ safe-pass completion zsh  | sudo tee /usr/share/zsh/site-functions/_safe-pass > /dev/null
$ safe-pass completion fish > ~/.config/fish/completions/safe-pass.fish
```

## Usage

Run `safe-pass` with no arguments to open the interactive interface:

- **Splash and lock screen**: an animated logo, then a padlock card. A wrong password shakes the card; the right one unlocks it.
- **Vault**: category tabs with a sliding underline, items that slide in one after another, fuzzy search with `/`, and a detail pane on wide terminals. Revealing a secret shows a "decoding" animation.
- **Editor**: add or edit entries, with category autocomplete, an animated focus highlight, inline validation, a built-in generator (`ctrl+g`) and a live strength meter.
- **Generator**: cryptographically secure passwords, a length slider, class toggles, entropy and strength.
- **Backups**: create encrypted snapshots and restore them, choosing to skip or overwrite existing entries.

Screens slide in with spring physics, and notifications pop in from the right. Copied secrets are cleared from the clipboard after 30 seconds (as long as safe-pass is still open), and the vault locks itself after 5 minutes without input.

Once you unlock, a session stays valid for 5 minutes, so CLI commands run without asking for the password again.

## Themes

The interface uses one accent color on neutral greys (red only for errors). Cyan is the default. Presets: `cyan`, `blue`, `green`, `purple`, `pink`, `orange`, `mono`, or any `#RRGGBB`.

```bash
$ safe-pass theme              # list themes, the active one is marked
$ safe-pass theme green        # change & remember it
$ safe-pass theme '#FF8800'    # custom color
$ safe-pass --theme purple     # just for this run
```

You can also press `t` in the vault to cycle through the presets live, or set `SAFEPASS_THEME=green` in your environment or in `~/.config/safe-pass/.env`. Priority: `--theme` → `SAFEPASS_THEME` → saved theme → cyan.

## Keybindings

| Screen | Keys |
| --- | --- |
| Vault | `↑/↓` move · `←/→` or `tab` category · `enter` copy · `space` reveal · `a` add · `e` edit · `d` delete · `/` search · `g` generator · `b` backups · `t` theme · `L` lock · `q` quit |
| Editor | `tab/↓` next field · `shift+tab/↑` previous · `ctrl+g` generate · `ctrl+r` show/hide · `ctrl+s` save · `esc` cancel |
| Generator | `space` regenerate · `←/→` length ±1 · `[ ]` length ±8 · `n` numbers · `s` symbols · `x` no look-alikes · `enter` copy · `a` save to vault |
| Backups | `↑/↓` move · `n` new backup · `enter` restore · `esc` back |
| Dialogs | `←/→` choose · `enter` confirm · `y`/`n` · `esc` cancel |

## Commands

| Command | Description |
| --- | --- |
| `safe-pass` | open the interactive interface |
| `safe-pass add [secret] -c <category> -d <domain> -t <tag>` | add a secret; without a secret it opens the form, and it also reads a secret from a pipe |
| `safe-pass show [-c ...] [-d ...] [-t ...] [--print]` | pick an entry and copy it; with flags it copies directly (or prints it with `--print`) |
| `safe-pass list` | list entries (never prints secrets) |
| `safe-pass edit [new-secret] -c ... -d ... -t ...` | change a secret; opens the interface without arguments |
| `safe-pass delete -c ... -d ... -t ... [-y]` | delete a secret; opens the interface without flags |
| `safe-pass passgen [-l n] [-s] [-n] [-x]` | generate a password; interactive without flags, prints only the password when piped |
| `safe-pass backup` | create an encrypted, gzip-compressed snapshot |
| `safe-pass restore` | choose a snapshot to restore (interactive) |
| `safe-pass theme [name\|#RRGGBB]` | list or change the accent color |
| `sudo safe-pass init` | create the key and set or replace the master password |

> [!WARNING]
> Category, domain and tag names cannot contain `-` or `:`. Missing values default to category `passwords` and tag `default`.

## Examples

```bash
# open the TUI
$ safe-pass

# generate & store in one go
$ safe-pass passgen -l 24 -s -n | safe-pass add -d github -t work
✓ Saved github:work (passwords)

# copy straight to the clipboard, or print for scripts
$ safe-pass show -d github -t work
✓ Copied github:work (passwords) to your clipboard
$ export GH_TOKEN=$(safe-pass show -c tokens -d github -t cli --print)

$ safe-pass list
◆ passwords
  github:work
◆ tokens
  github:cli

$ safe-pass backup
✓ Backed up 2 secrets to ~/.config/safe-pass/backups/safe-pass-2026-12-04:18:11:01.bin.gz
```

## Contribution

Contributions are welcome! If you'd like to contribute to this project just contact me and we can collaborate on the project. [ContactMe](mailto:abanoubsamy2341@gmail.com)

## TO-DO

- [x] Encrypt passwords using `crypto/aes` lib
- [x] Master Password: Making a local authentication for the user to ensure security of the password saved from frauds
- [x] Setup: Making a user-friendly setup, ensuring user have the required dependancies (`redis` for data storage), and setting the Master Password for accessing the data securly.
- [x] Add data: Adding password or key to the database, including the domain and tag to remeber the usecase of data stored.
- [x] Retrive data: returning the password of the requested domain.
- [x] Export Data: the user could export all data found in the database in an easy formatted form (such as `JSON` or `TXT`)
- [ ] Cross-platform compatibility: Making the tool opperating for both `windows` and `linux`. Starting with linux tho.
- [x] Interactive Bubble Tea TUI with animations
- [x] Restoring Data from snapshots exported before

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details
