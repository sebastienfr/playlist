# Délit de playlist

Party game: Go server, React app embedded in the binary, Firestore, Cloud Storage, Spotify. See README.md for commands.

- Code and documentation in English, interface in French (tutoiement, voice and look in `docs/game.md`).
- `internal/game` holds the rules and the views, pure and with injected randomness. A rule change starts with its test there.
- **Nothing may tell the culprit before the reveal**, neither a view nor an HTTP answer. A new field in a view must pass
  `TestViewsDoNotDependOnCulprit`. The current track's Spotify identifier goes only to the TV.
- A session is one Firestore document, changed only through `store.Update`. Pages receive whole views over SSE.
- The TV must keep working without the Spotify player.
- Port 13580 and `/callback` are registered in the Spotify app: do not change them.
- The home network is served only by `make run/lan`; everything else listens on 127.0.0.1.
- Tests and trial runs never call the internet: Spotify and the lyrics service are replaced by fakes. Spotify's quota is
  shared with production.
- Before committing: `make lint test test/web`.
