---
title: Délit de playlist - Plan
type: feat
date: 2026-12-24
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-plan-bootstrap
execution: code
origin: docs/game.md
---

# Délit de playlist - Plan

## Goal Capsule

- **Objective:** 3 to 12 friends in one room can play a whole evening of "who picked this song?", from filling their secret lists to the final podium, without losing the game to a restart, a lost phone or a guest who leaves.
- **Means:** a Go server with an embedded React app, Firestore and Cloud Storage, and Spotify playback on the host's Mac (KTD1, KTD2, KTD6).
- **Authority:** the decisions in this plan, then `docs/game.md` for rules, wording and visual style. Where they conflict, this plan wins.
- **Stop conditions:** no push, no deployment, no `terraform apply`. Stop and ask if a game rule would have to change.
- **Execution profile:** all units on one feature branch, with local commits per unit; the user validates everything locally at the end.
- **Finishing the work:** the user validates, pushes, applies the infrastructure and authorises the deployment.

---

## Product Contract

### Summary

A signed-in host creates a session, chooses 6 themes and opens it. Players join with a code or a QR code, add a photo, and secretly pick one Spotify track per theme, days ahead if they like. On the evening the host's Mac shows the game on the TV, plays each track, and the players vote on their phones for the culprit.

### Problem Frame

The prototype keeps everything in one Node process on the Mac: a restart loses 72 picks, anyone can act as host, and playback was never tried with Spotify. It also has two rule defects, listed in R13 and R16.

### Key Decisions

- **Go, React and GCP instead of the dependency-free Node server** (session-settled: user-directed — chosen over keeping the prototype's stack: it is how the owner builds everything else). Governs R1, R24.
- **Hosts sign in with a login and password; several hosts, each with their own sessions** (session-settled: user-approved — chosen over a single shared account: little extra cost). Governs R1, R2.
- **Sessions persist until the host deletes them, photos expire after a year** (session-settled: user-approved — chosen over keeping photos forever or purging everything: the memories stay, the faces do not). Governs R3, R4.
- **Join with a 6-character code or the QR code** (session-settled: user-directed — chosen over a 4-letter code). Governs R5.
- **The host drives from the Mac, on the TV screen itself, and plays on their own phone** (session-settled: user-approved — chosen over a separate control window or remote control from the phone: one page to open). Governs R18, R19.
- **Lists can be filled as soon as the session is open** (session-settled: user-approved — chosen over filling them on site: no waiting at the start of the evening). Governs R9, R10.
- **All co-culprits score** (session-settled: user-approved — chosen over only the drawn player: it matches what the screen announces). Governs R16.
- **Official Spotify API despite the developer policy forbidding games** (session-settled: user-directed — chosen over the key-less embed, which may play previews only: private use, risk accepted). Governs R20, R21.

### Requirements

**Hosts and sessions**

- R1. A host signs in with a login and a password; accounts are created from the command line.
- R2. A host sees and controls only their own sessions, and several sessions can run at once.
- R3. A finished session stays readable (ranking, tracks played, who picked them) until its host deletes it.
- R4. Photos disappear a year after upload, and at once when the session is deleted; a drawn face replaces a missing photo.

**Joining**

- R5. A player joins an open session with a 6-character code without look-alike characters, or with the QR code that carries it.
- R6. A player gives a unique first name and a photo, or continues without one, and can retake the photo from the list screen.
- R7. Joining closes when the game starts, with at most 12 players.
- R8. A player who lost their phone or browser can ask to take back their seat, in any phase, and gets it once the host accepts.

**Lists**

- R9. A player picks one track per theme by searching a title, pasting a Spotify link, or writing the title and artist by hand when Spotify is no help; each pick is saved at once. A song written by hand plays no music.
- R10. A player sends the list when all 6 themes are filled and can reopen it until the game starts; a reopened list is not ready. Changing the themes pauses joining and lists, keeps the picks of the themes that stay, and reopens a list left incomplete.
- R11. Nobody is told that a track was already chosen by someone else.
- R12. The host sees each player's progress and readiness, never the picks; the game starts only with at least 3 players, all ready. Before the start, the host can remove a player, which frees the seat and the name.

**Rounds**

- R13. Each player is culprit one to six times, as the host chooses (two by default); a merged duplicate may add one turn. Themes are balanced, consecutive rounds avoid the same theme or a shared culprit, and a track already played for a theme never returns for that theme in a rematch, including for its co-culprits. In a rematch, a player with fewer picks left gets fewer turns; with none left at all, there is no rematch.
- R14. Each round offers every player still in the game, always in the same order; everyone votes and can change their vote until the reveal, and culprits' votes are ignored. In timer mode, chosen by the host in setup, the first answer is final and a right one earns 5 points, less 1 every 6 seconds down to 1; the reveal comes once everyone has answered.
- R15. The host can reveal once there is at least one vote, or skip the round without points. A 30-second countdown runs with the music and reveals by itself; it starts over if nobody voted. Each song starts by itself, and the reveal gives way to the next song after 10 seconds; the host can hold either.
- R16. Each voter who finds a culprit gets 2 points. Each culprit gets 1 point per voter who missed, or 0 when nobody found them. The phones and the TV explain the points at any time.
- R17. A player set aside mid-game is no longer awaited, no longer offered and no longer drawn, without changing points already given. The round in progress keeps its culprits and its names, since changing them would point at the culprit; only later rounds change.

**Screens**

- R18. The TV shows lobby, listening, reveal and podium; it names the missing voters when 3 or fewer remain. TV and phones show the running ranking at each reveal.
- R19. The host's controls sit in a bar on the TV that appears when the mouse moves, with Space for play or pause and Right Arrow for the next step.
- R20. The TV plays the track, from about a third of the way, where the first chorus often is, through the host's Spotify Premium account; the music goes on during the reveal and stops at the next song.
- R25. While a song plays, the TV shows its lyrics line by line when LRCLIB has them with timings; otherwise the screen stays as it is.
- R21. Players need no Spotify account.
- R22. No screen or response reveals the culprit before the reveal, and the current track's Spotify identifier goes only to the TV.
- R23. An update never interrupts typing or music, and a reloaded or woken page comes back to the current screen.
- R24. A server restart loses no session, pick, vote or score.

### Acceptance Examples

- AE1. **Covers R16.** Given 11 voters, when 5 find the culprit, then each finder gets 2 and the culprit 3; when 6 find them, the culprit gets 1; when 0 or 11 do, the culprit gets 0.
- AE2. **Covers R13, R16.** Given Ana and Bob picked the same track for the same theme, when it is played, then there is one round, a vote for either is right, both get the culprit points, and the track is not dealt in a rematch.
- AE3. **Covers R8.** Given Léa joined yesterday, when she types the code and "Léa" on a new phone and the host accepts, then she finds her picks there and the old phone loses the seat.
- AE4. **Covers R17.** Given Tom leaves while the vote waits for him, when the host sets him aside, then the count no longer includes him and later rounds where he is the only culprit are dropped.
- AE5. **Covers R24.** Given a round with votes, when the server restarts, then every page reconnects to the same round with the same votes.

### Scope Boundaries

- Outside the product: player accounts, remote play, another music service, controls on the host's phone.
- Considered and not built: encrypting Spotify refresh tokens on top of Firestore's own encryption, since clients never read Firestore; a browser-side Firestore listener, since R22 needs server-made views; presence shared across instances, since one instance serves the game (KTD4).

#### Deferred to Follow-Up Work

- A `sebastienfr.fr` subdomain, which only changes the public origin and the Spotify redirect address.

---

## Planning Contract

### Key Technical Decisions

- KTD1. **One service: React, TypeScript and Vite built into the Go binary** (session-settled: user-approved — chosen over Next.js: no second service nor relay for live updates). Routes and middleware follow `zebre`'s `cmd/server` and `internal/httpx`.
- KTD2. **One Firestore document per session, changed in transactions.** A full game is about 30 KB, far below the 1 MiB limit, and a single document makes every action atomic. Accounts, sign-in sessions, login limits and Spotify tokens have their own collections. The database is named `playlist`.
- KTD3. **The session code is the document ID**, 6 characters out of 31. Creation fails on a collision and retries, so no index or second lookup is needed.
- KTD4. **Live updates: a Firestore snapshot listener per watched session feeds Server-Sent Events.** Each page receives a complete view built for it. Listeners keep pages correct while two instances overlap during a deployment; Cloud Run runs at most one otherwise.
- KTD5. **The rules are a pure package** with injected randomness. Views are built there too, so the leak test covers exactly what is sent.
- KTD6. **Spotify through the server.** Search and track lookup use the application token; playback uses the Web Playback SDK in the TV page with the host's token. Clients send a link or an identifier, whose title comes from Spotify, or a song written by hand, which never reaches Spotify.
- KTD7. **Photos behind an interface**: Cloud Storage in production with a one-year lifecycle rule, a local folder in development, so local validation needs no cloud access.
- KTD8. **Cookies for both roles**: host session as in `zebre` but `SameSite=Lax`, because the return from Spotify is a cross-site navigation; one cookie per session code for players. `Secure` is set when the public origin is HTTPS, so phones can test over the local network. Development therefore has two addresses: loopback for the host, the TV and the return from Spotify, and the Mac's network address for the QR code. In production they are the same.
- KTD9. **Terraform for the infrastructure, `make deploy` for releases** (session-settled: user-approved — chosen over a `gcloud` script: the plan shows changes before the owner applies them). Terraform ignores the image, and holds the Spotify secret without its value.

### High-Level Technical Design

```mermaid
flowchart TB
  Phone[Phones] -->|actions, SSE| Server[Go server on Cloud Run]
  TV[Host's Mac and TV] -->|controls, SSE| Server
  Server -->|transactions, listeners| FS[(Firestore)]
  Server -->|photos| GCS[(Cloud Storage)]
  Server -->|search, tracks, play| API[Spotify Web API]
  API -->|audio| SDK[Playback SDK in the TV page]
  TV --- SDK
```

```mermaid
stateDiagram-v2
  [*] --> setup
  setup --> lobby: open
  lobby --> setup: edit themes
  lobby --> round: start
  round --> reveal: reveal
  round --> round: skip
  round --> end: skip last
  reveal --> round: next
  reveal --> end: next after last
  end --> round: rematch
```

```mermaid
sequenceDiagram
  participant P as Phone
  participant S as Server
  participant F as Firestore
  participant T as TV
  P->>S: vote
  S->>F: transaction on the session
  F-->>S: snapshot
  S-->>P: phone view
  S-->>T: TV view
```

### Assumptions

- A session name is optional and defaults to the date; the host page lists sessions newest first.
- Only revealed rounds appear in a finished session's recap, so unplayed picks stay secret for a rematch.
- Scores restart at zero in a rematch, as in the prototype.
- Code and documentation are in English, the interface in French with the origin document's wording.

### Risks & Dependencies

- Spotify may refuse track lookup or sound: both are checked against the real API, and full-length sound still needs the owner's ears on site.
- Spotify's search quota is unpublished: searches run on a button press only, for players of an open session, with a short in-memory cache.
- Emulator tests must not share login-limit keys (`zebre` learning): each test uses its own emulator project.

---

## Implementation Units

### U1. Foundations

- **Goal:** a configured server skeleton with quality gates.
- **Requirements:** R24, KTD1, KTD8
- **Dependencies:** none
- **Files:** `go.mod`, `Makefile`, `compose.yaml`, `.golangci.yml`, `.gitignore`, `internal/config/config.go`, `internal/httpx/*.go`, `internal/firestoreclient/client.go`, with tests beside them; `README.md`, `CLAUDE.md`
- **Approach:** ports derive from `PORT_BASE` (server +8080, emulator +8081, Vite +5173). Development refuses to start without the emulator; production refuses it.
- **Patterns to follow:** `zebre`'s `internal/config`, `internal/httpx`, `Makefile`
- **Test scenarios:**
  - Development without an emulator host is refused; production with one is refused.
  - Production without a public origin or Spotify secret is refused.
  - The access log records the route pattern, never the path.
- **Verification:** build, lint and tests pass.

### U2. Game rules and views

- **Goal:** every rule of the game, without network or storage.
- **Requirements:** R6 to R17, R22; AE1, AE2, AE4
- **Dependencies:** U1
- **Files:** `internal/game/game.go`, `internal/game/deal.go`, `internal/game/round.go`, `internal/game/view.go`, `internal/game/*_test.go`
- **Approach:** a session value with methods for each action; each returns a typed player-facing error when refused. Dealing a pick marks it played for every co-culprit and counts a turn for each.
- **Execution note:** implement test-first from the scoring table.
- **Test scenarios:**
  - Covers AE1. Each row of the scoring table, plus one voter only and no voter besides the culprit.
  - Covers AE2. Duplicate track on one theme: one round, both score, not replayed in a rematch.
  - 12 players, normal length, distinct picks: 24 rounds, 2 per player, themes balanced within one.
  - Rematches until no pick is left: no track and theme pair is ever repeated.
  - 3 players: only 3 names offered; 12 players: 6 distinct names including every culprit.
  - A seat request survives in the session until it is accepted, refused or replaced.
  - A theme change keeps the other picks and reopens the list.
  - Covers AE4. Setting aside the current culprit, a voter, a future sole culprit, a co-culprit and an innocent player.
  - A vote for a name not offered, for a past round, or after the reveal is refused.
  - Starting with 2 players or with a reopened list is refused, with the reason.
  - Before the reveal, the serialized phone and TV views of every player contain neither the culprits nor, for phones, the track identifier; the test fails if a culprit field is added.
- **Verification:** simulated games from 3 to 12 players reach the ranking.

### U3. Accounts and command line

- **Goal:** hosts sign in and out.
- **Requirements:** R1, KTD8
- **Dependencies:** U1
- **Files:** `internal/auth/*.go`, `internal/auth/*_test.go`, `cmd/playlist-admin/main.go`
- **Approach:** port `zebre`'s `internal/auth` without its pages and admin flag; every account is a host.
- **Test scenarios:**
  - Good password opens a session; bad or unknown login gets the same answer.
  - The sixth attempt after 5 failures is locked, even with the right password.
  - Sign-out and expiry both end access; changing the password revokes sessions.
- **Verification:** an account created from the command line can sign in.

### U4. Session storage, live updates and photos

- **Goal:** sessions survive restarts and reach every page.
- **Requirements:** R2, R3, R4, R23, R24, KTD2 to KTD4, KTD7
- **Dependencies:** U2
- **Files:** `internal/store/store.go`, `internal/live/hub.go`, `internal/photo/photo.go`, with tests beside them
- **Approach:** updates to one session are serialized in the process, then run in a transaction. The hub opens one listener per watched session and closes it with the last page.
- **Test scenarios:**
  - 12 simultaneous votes are all recorded.
  - A code collision produces another code.
  - Two subscribers of a session both receive a change; after both leave, the listener stops.
  - Deleting a session removes its photos.
- **Verification:** a new process reads a session written by the previous one.

### U5. Spotify

- **Goal:** search, link lookup, host connection and playback.
- **Requirements:** R9, R20, R21, KTD6
- **Dependencies:** U1
- **Files:** `internal/spotify/client.go`, `internal/spotify/link.go`, `internal/spotify/tokens.go`, `internal/spotify/*_test.go`; removes `cmd/spotify-trial/`
- **Approach:** reuse the trial's calls. Short links are followed only between Spotify hosts.
- **Test scenarios:**
  - Accepts `open.spotify.com/track`, `intl-xx`, `spotify:track:` and short links; refuses albums and other hosts.
  - A short link redirecting outside Spotify is refused.
  - An expired token is refreshed once and the new refresh token kept.
- **Verification:** search and lookup answer from the real API.

### U6. HTTP API

- **Goal:** every action, with the right caller only.
- **Requirements:** R1 to R22; AE3, AE5
- **Dependencies:** U2, U3, U4, U5
- **Files:** `internal/api/*.go`, `internal/api/*_test.go`, `cmd/server/main.go`
- **Test scenarios:**
  - Anonymous, player and other-host callers are refused on every host action.
  - Covers AE3. Seat request, acceptance, picks found, old cookie refused.
  - Covers AE5. A new server on the same data serves the same round and votes.
  - A 12-player game runs over HTTP to the podium, then a rematch.
  - A non-JPEG or oversized photo is refused; a served photo has its own type and no sniffing.
  - A cross-site post is refused.
- **Verification:** the 12-player game passes against the emulator.

### U7. React app

- **Goal:** phone, TV and host screens in the origin's style.
- **Requirements:** R1 to R12, R14, R15, R17 to R20, R23
- **Dependencies:** U6
- **Files:** `web/embed.go`, `web/package.json`, `web/src/**`, `web/src/**/*.test.ts`
- **Approach:** the interface follows the origin's screens, wording, colours and drawings. The origin lacks the host's sign-in, the session list with deletion, the recap, the Spotify connection and the seat request: they follow the same style. Fonts and the QR code are bundled. The lost-connection banner waits a few seconds, so a routine reconnection stays invisible.
- **Test scenarios:**
  - Ranking, ties, French plurals and the result sentence for each scoring case.
  - The reveal asks for confirmation while votes are missing.
  - Right Arrow does the next step, and keys are ignored while typing.
- **Verification:** a full game in real browsers at phone and TV sizes, without console errors.

### U8. Infrastructure and packaging

- **Goal:** everything ready for the owner's first deployment.
- **Requirements:** R4, KTD9
- **Dependencies:** U6, U7
- **Files:** `Dockerfile`, `.dockerignore`, `infra/terraform/*.tf`, `infra/firestore.rules`, `Makefile`, `README.md`
- **Test expectation:** none -- configuration only; proven by the checks below.
- **Verification:** the image builds and serves the app; `terraform validate` passes. Nothing is applied.

---

## Verification Contract

| Gate | Command | Proves |
|---|---|---|
| Lint | `make lint` | Go and TypeScript are clean |
| Go tests | `make docker/dev/up test` | rules, storage, API and leak test |
| Web tests | `make test/web` | screen logic |
| Local game | `make run/dev` | the whole game in browsers |
| Image | `make docker/build` | the packaged service starts |
| Infrastructure | `make infra/validate` | Terraform is coherent, nothing applied |

## Definition of Done

- Every unit's scenarios are covered by passing tests, and every gate above passes.
- A simulated 12-player game reaches the podium over HTTP, and a smaller one does in real browsers.
- The trial code and any abandoned attempt are gone.
- The README explains local validation, phone testing on the home network and the first deployment.
- What was not verified, starting with full-length sound on the TV, is stated plainly to the owner.
