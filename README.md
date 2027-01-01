# Délit de playlist

A party game for 3 to 20 friends in one room. Everyone secretly picks one song per theme; on the evening the TV plays
each song and the players vote on their phones for the culprit. The interface is in French.

- The rules, the voice and the look are in [docs/game.md](docs/game.md); the technical decisions are in
  [the plan](docs/plans/2026-12-24-1304-feat-party-game-plan.md), which wins where they differ.
- One Go server with the React app inside, Firestore for the sessions, Cloud Storage for the photos, Spotify for the music.

| Page | Who | What |
|---|---|---|
| `/` and `/j/CODE` | players, on their phone | join, list, vote |
| `/hote` | host | sign in, sessions, Spotify connection |
| `/ecran/CODE` | host's Mac, shown on the TV | the game and its controls |
| `/bilan/CODE` | host | ranking and songs of a finished session |

## Play locally

Needs Go, Node, Docker, [fnox](https://fnox.jdx.dev) and [age](https://github.com/FiloSottile/age). `make help` lists every
command. Set up Spotify first, as described below.

```sh
make admin/create LOGIN=seb   # asks for a password
make run/dev                  # http://127.0.0.1:13580/hote, this Mac only
make run/lan                  # same, and phones on the home network can join
```

Always open the TV page on `127.0.0.1`, even with `run/lan`: Spotify only accepts that address, and its player refuses a
plain HTTP address on the network. The QR code gives phones the network address by itself. Use Chrome.

The local data lives in the Firestore emulator: `make docker/dev/down` erases it, accounts included.

Once started, the game runs by itself: each song plays for 30 seconds, its reveal stays for 10, until the ranking. Moving the
mouse on the TV page shows the controls. **Space** holds everything, music included, and **Right Arrow** moves on at once. **Terminer la partie** goes straight to the ranking. **Joueurs** removes a player before the start, or sets one aside during the game.

### Spotify app and its secret

1. Create an app in the [Spotify dashboard](https://developer.spotify.com/dashboard), with the Web API and the Web Playback
   SDK, and the redirect URI `http://127.0.0.1:13580/callback`.
2. Export its public values: `export PORT_BASE=5500 SPOTIFY_CLIENT_ID=<your client ID>`.
3. Store its secret with fnox, which encrypts it with an age key and gives it to the server at launch. If you have no age
   provider in fnox yet, create a key and declare it:

   ```sh
   mkdir -p ~/.config/fnox
   age-keygen -o ~/.config/fnox/age.txt   # keeps an existing key
   cat > fnox.toml <<EOF
   env = "exec"

   [providers]
   age = { type = "age", recipients = ["$(age-keygen -y ~/.config/fnox/age.txt)"] }
   EOF
   ```

   Then `fnox set SPOTIFY_CLIENT_SECRET --provider age` asks for the secret, and `fnox check` verifies the setup.

Git ignores `fnox.toml`: back it up yourself, with the age key that opens it.

### Ports

Each port is `PORT_BASE` plus its usual port: server +8080, Firestore emulator +8081, Vite +5173. The Spotify app expects
the callback on port 13580, so `PORT_BASE` is 5500 here, set in `mise.local.toml`.

## Spotify

- The host needs a Premium account. Each other host must be added to the app's user list in the
  [Spotify dashboard](https://developer.spotify.com/dashboard), which takes 5 people besides its owner.
- Players need no account: the server searches with the app's own key.
- Lyrics come from [LRCLIB](https://lrclib.net), free and without a key; the server sends it the song only. `make test/lyrics` asks it.
- Playlists are made in the host's own account, and public: their links would open for nobody else. A host who connected
  Spotify before they existed has to connect again once.
- Spotify's developer policy forbids games. This one is for private use; the access could be withdrawn.

## First deployment

Terraform describes everything; nothing is applied automatically. As the owner of the `sebastienfr-playlist` project:

```sh
gcloud storage buckets create gs://sebastienfr-playlist-tfstate --project sebastienfr-playlist \
  --location europe-west1 --uniform-bucket-level-access --public-access-prevention
gcloud auth application-default login
gcloud services enable cloudresourcemanager.googleapis.com serviceusage.googleapis.com --project sebastienfr-playlist
cd infra/terraform && terraform init

# Cloud Run refuses to start without the secret's value, so the secret comes first.
terraform apply -target=google_secret_manager_secret.spotify
(cd ../.. && fnox exec -- sh -c 'printf %s "$SPOTIFY_CLIENT_SECRET" |
  gcloud secrets versions add spotify-client-secret --project sebastienfr-playlist --data-file=-')

terraform apply    # read the plan first
cd ../.. && make deploy CONFIRM=yes
go run ./cmd/playlist-admin create-host --login seb --prod
```

Then add the `spotify_redirect_uri` that Terraform prints to the Spotify app. Later versions go out as described below.

The game answers on `domain` (`infra/terraform/variables.tf`). Add the `dns_records` that Terraform prints at the
registrar; Google then takes about 15 minutes, at worst a day, to issue the certificate.

## Releases

GitHub Actions checks every push to `dev` and `main`, and every pull request to `dev`. It also looks for known flaws in the
dependencies at each push and every week, and Dependabot proposes updates to `dev` on Mondays. A version tag on `main`
releases to production. Push `dev`, wait for its checks, then:

```sh
git switch main && git merge --ff-only dev
git tag -a v1.1.0 -m v1.1.0
git push origin main
git push origin v1.1.0
```

**A release restarts the server: push the tag only when no game is being played.** The release refuses a commit
that is not on `main` or whose checks did not pass. The new version first answers without visitors, then takes them all; if
the site stops answering, the previous version takes them back. GitHub holds no Google key: Google accepts only this
repository's release workflow, on a version tag (`infra/terraform/github.tf`). `make deploy CONFIRM=yes` still releases by
hand if GitHub is down.

## License

[Apache 2.0](LICENSE). HEIC photos are read by [libheif-js](https://github.com/catdad-experiments/libheif-js), under LGPL 3.0.
