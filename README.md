# Chain Reaction

A two-player strategy game on an 8x8 board. Load cells with orbs until they
burst, and take your opponent's cells in the blast. Play against the computer,
against someone beside you, or across a local network.

![A chain reaction running across the board](docs/chain.png)

## Rules

- Players take turns to place one orb, in an empty cell or one they already hold.
- A cell bursts when it holds as many orbs as it has neighbours: 2 in a corner,
  3 on an edge, 4 anywhere else.
- A bursting cell sends one orb to each neighbour, and those cells change to the
  attacker's colour. That can set them off in turn. The chain runs until the
  board settles.
- Once both players have moved, you win when your opponent has no orbs left.

## Run it

On Windows, run `ChainReaction.exe`. It is a single file and needs no installer.
It isn't signed, so Windows may warn about an unknown publisher the first time.

To run from source on any desktop, install Go 1.26 or later:

    go run ./cmd/chainreaction

Linux also needs a C compiler and [Ebitengine's libraries](https://ebitengine.org/en/documents/install.html).

## Play against the computer

Choose **Play against the computer** and a level. Easy looks only at its own next
move and sometimes guesses, Medium considers your answer to it, and Hard plans
several turns ahead. It runs inside the game and needs no internet connection.

## Play over a LAN

1. One player chooses **Host a LAN game**. The screen shows an address. If
   Windows asks, allow the game on private networks.
2. The other chooses **Join a LAN game** and types that address.

The game uses TCP port 47820. If the connection drops, both sides hold the match
for a minute and carry on where they left off. A restart or rematch starts once
both players agree.

To skip the menus, start with `-host` or `-join 192.168.1.20`; `-name` and
`-port` are optional. Traffic is not encrypted, so play on a network you trust.

## Controls

| Key | Action |
| --- | --- |
| Click, or arrow keys and Enter | Place an orb |
| Click during a chain | Skip the animation |
| Click a turn in the history | See the board after that turn |
| Tab | Move between buttons |
| R | Restart or rematch |
| M | Sound on or off |
| F11 | Full screen |
| Esc | Back |

## Code

| Package | Purpose |
| --- | --- |
| `internal/game` | The rules: pure, deterministic, no dependencies |
| `internal/match` | What the interface needs from a match, the one-computer match, and the match against the computer |
| `internal/ai` | The computer opponent: an alpha-beta search with a fixed budget of positions, so a seed always gives the same move |
| `internal/netplay` | The TCP match. The host validates every move; the client plays only what the host accepted and compares a position hash each time |
| `internal/boardview` | The animated board |
| `internal/ui` | Screens, turn history and dialogs |
| `internal/sound` | Sound effects, synthesised at start-up |

    go test ./...

`build/release.sh` (Linux, macOS) and `build/build.ps1` (Windows) write
`dist/ChainReaction.exe`. The typefaces, Chakra Petch and Barlow, are under the
SIL Open Font License; the licences are in `internal/theme/fonts`.
