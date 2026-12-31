# Chain Reaction

A two-player strategy game on an 8x8 board. Load cells with orbs until they
burst, and take your opponent's cells in the blast. Play against the computer,
against someone beside you, across a local network, or over the internet.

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

On an Android tablet, open `ChainReaction.apk` and allow the browser or file
manager to install it. It needs Android 6 or later. The tablet has every way to
play that the PC has, and the two can play each other over a LAN or the internet.

To run from source on any desktop, install Go 1.26 or later:

    go run ./cmd/chainreaction

Linux also needs a C compiler and [Ebitengine's libraries](https://ebitengine.org/en/documents/install.html).

## Play against the computer

Choose **Play against the computer** and a level. Easy looks only at its own next
move and sometimes guesses, Medium considers your answer to it, and Hard plans
several turns ahead. It runs inside the game and needs no internet connection.

## Turn timer

Every kind of game has a **Seconds per turn** setting: off, or 5 to 60 seconds.
Over a LAN or the internet, whoever hosts or invites chooses it for both players.
When time runs out, the game places the player's orb in a random cell they could
have chosen. The clock waits for animations, but not while you look back through
the history. On one device it also waits for open questions such as "Restart this
round?". The computer isn't timed.

## Play over the internet

The two devices connect straight to each other. There is no game server and no
account.

1. One player chooses **Play over the internet**, then **Invite a friend**, and
   sends the invite code to the other in any chat program.
2. The other chooses **Play over the internet**, pastes the code and joins. If
   the game doesn't start within a few seconds, they send back the reply code on
   their screen, and the first player pastes it.

Most home connections work without changing any router settings. It fails when
both routers give every destination a different port, or one does and the other
is strict about who may answer. That is common on mobile and company networks.
Turning on UPnP in either router usually fixes it, and then the invite code is
often enough by itself.

An invite code contains your internet address and lets its holder into the match,
so send it only to the person you want to play. The match is encrypted. To find
its own internet address, the game asks public STUN servers run by Google and
Cloudflare; they see that address and nothing about the match.

## Play over a LAN

1. One player chooses **Host a LAN game**. The screen shows an address. If
   Windows asks, allow the game on private networks.
2. The other chooses **Join a LAN game** and types that address.

The game uses TCP port 47820. If the connection drops, both sides hold the match
for a minute and carry on where they left off. A restart or rematch starts once
both players agree.

To skip the menus, start with `-host` or `-join 192.168.1.20`; `-name` and
`-port` are optional. LAN traffic is not encrypted, so play on a network you trust.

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

On a tablet, tap to place an orb: it lands where you lift your finger. Tap the
board during a chain to skip the animation. Drag the history to scroll it, and
tap a turn to see it.

## Code

| Package | Purpose |
| --- | --- |
| `internal/game` | The rules: pure, deterministic, no dependencies |
| `internal/match` | What the interface needs from a match, the one-computer match, and the match against the computer |
| `internal/ai` | The computer opponent: an alpha-beta search with a fixed budget of positions, so a seed always gives the same move |
| `internal/netplay` | The match between two machines, over TCP or a connection from `p2p`. The host validates every move and makes the one for a player whose time ran out; the client plays only what the host accepted and compares a position hash each time |
| `internal/p2p` | Direct internet connections: invite and reply codes, STUN, UPnP and UDP hole punching, with QUIC on top |
| `internal/boardview` | The animated board |
| `internal/ui` | Screens, turn history and dialogs |
| `android` | The Android app: `bridge` connects the game to Java, `app` holds the activity around it |
| `internal/sound` | Sound effects, synthesised at start-up |

    go test ./...

`build/release.sh` (Linux, macOS) and `build/build.ps1` (Windows) write
`dist/ChainReaction.exe`. `build/android.sh` writes `dist/ChainReaction.apk`, and
needs the Android SDK and NDK. An Android update installs only if it is signed
with the same key as the version before it.

GitHub Actions builds and tests every push. When a push to `main` passes,
`build/publish.sh` puts the Windows and Android builds on the `download` branch,
where the download links lead. Signing the Android app takes two repository
secrets, `KEYSTORE_BASE64` and `KEYSTORE_PASSWORD`; until they are set, only
Windows is published.

The typefaces, Chakra Petch and Barlow, are under the
SIL Open Font License; the licences are in `internal/theme/fonts`.
