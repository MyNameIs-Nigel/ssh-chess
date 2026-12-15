# SSH terminal capture

From the repository root, start an isolated development instance in one shell. A fresh temporary directory gives each run its own database and host key.

```sh
dev_dir=$(mktemp -d)
CHESS_LISTEN_HOST=127.0.0.1 \
CHESS_LISTEN_PORT=2225 \
CHESS_DB_PATH="$dev_dir/game.db" \
CHESS_HOST_KEY_PATH="$dev_dir/host_key" \
go run ./cmd/ssh-chess
```

In a second shell, change to `scripts/tui-tools`. Use Node.js 20+, DejaVu Sans Mono, and FFmpeg (for GIF output). Install the locked dependencies and browser, then record and replay a scene:

```sh
npm ci --ignore-scripts
npx playwright-core install chromium
ssh-keygen -q -t ed25519 -N '' -f /tmp/arcade-capture-key  # once, for development
node tui.mjs record 2225 /tmp/arcade-capture-key scene.json /tmp/scene.cast
node tui.mjs render /tmp/scene.cast /tmp/screen.png
node tui.mjs render /tmp/scene.cast /tmp/motion.gif 8
```

Set `FFMPEG` to the absolute executable path for a custom FFmpeg installation. Set `CHROMIUM` to the absolute executable path to use an existing Chromium installation and skip the browser download. The recorder opens a loopback SSH PTY with the supplied key and plays input against xterm.js. The PNG contains the final screen. The GIF samples the recording at the selected frames per second. Replay the same cast with the same font and browser for repeatable visual comparisons, independent of live clocks and game state.

Copy `scene.json` to change terminal columns, rows, username (`user`), and input steps. A step can wait (`wait_ms`), conditionally run if screen text matches a regular expression (`when`), send literal input (`send`), and wait for a screen match (`expect`) or disappearance (`gone`). Each assertion has a 10-second timeout, configurable with `timeout_ms`. Use a target that first appears after the key for input latency measurements. A missed target exits with the last terminal screen. The recording stores terminal output; use disposable accounts and fixtures.

The JSON report contains received PTY bytes, duration, matched text, and elapsed time until the terminal buffer contained that text. A wait-only step counts output during an idle period. Terminal RTT in Help measures the query and reply through the terminal; it includes SSH and application scheduling. A terminal that ignores cursor reports shows `unavailable`.

## Development scenarios

For fixed board positions and dialog layouts, the existing `go run ./cmd/chess-gallery -list` lists fixtures from the repository root. The capture scene exercises the actual SSH dashboard and Help screen.

## Stills, GIFs and social-preview cards

`media.json` lists every image this repository publishes. It renders from committed goldens and recordings, so no server is needed. From the repository root:

```sh
node scripts/tui-tools/tui.mjs media scripts/tui-tools/media.json
```

Paths in `media.json` are relative to the repository root. It has three lists, rendered in this order:

- `stills`: one frame to a PNG. `ansi` names a golden file of `View()` output, or `run` names a command whose standard output is one frame. `size` is the `COLSxROWS` the frame was rendered for. `background` sets the terminal's default background for frames that rely on it: Bubble Tea sets that colour with an OSC 11 sequence, which a golden does not contain. `scale: 2` renders at twice the pixel density for sharp README images.
- `casts`: a committed recording to a GIF, or to a PNG of its last screen. `fps` sets the sample rate, and `from` and `to` trim it in seconds.
- `cards`: a 1280×640 social-preview card from `card.html`, with `title`, `tagline`, `screen` (a PNG, usually one of the stills), and optionally `points`, `accent`, `command` and `window` (the title bar text).

The same steps work on single files:

```sh
node tui.mjs golden FRAME.ans 100x38 /tmp/frame.png
node tui.mjs render /tmp/scene.cast /tmp/motion.gif 10 0.5 6
node tui.mjs card card.json /tmp/card.png
```

To refresh a recording, record its scene against an isolated development instance (see above) directly into `docs/media/`, then run `media`. The same goldens and recordings always produce identical images. The terminal font, DejaVu Sans Mono, is bundled with the tools. Emoji come from the system's colour emoji font: on Linux, install Noto Color Emoji.

GitHub has no API for social previews. Upload `docs/media/social-preview.png` in the repository's **Settings → General → Social preview**.

`tui.mjs`, `card.html`, `.gitignore` and the package files are identical in every ssharcade repository. Change them in one repository and copy them to the others.
