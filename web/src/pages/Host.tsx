import { useCallback, useEffect, useState } from 'react'
import { call, gamePath } from '../api'
import { Disc } from '../drawings'
import { plural } from '../rules'
import type { HostInfo, Phase, Summary } from '../types'
import { Problem, SureButton, useAction } from '../ui'

const UNAUTHORIZED = 401
const PHASES: Record<Phase, string> = {
  setup: 'En préparation', lobby: 'Salon ouvert', round: 'Partie en cours', reveal: 'Partie en cours', end: 'Terminée',
}
const LOGIN_ERRORS: Record<string, string> = { invalid: 'Identifiant ou mot de passe incorrect.', bad_request: 'Demande invalide.', internal: 'Le serveur a eu un souci. Réessaie.' }
export const SPOTIFY_PROBLEMS: Record<string, string> = {
  refus: 'Spotify : connexion refusée.',
  expire: 'Connexion à Spotify expirée, recommence.',
  compte: "Ce compte Spotify n'est pas autorisé : ajoute-le à la liste d'utilisateurs de l'app Spotify.",
  erreur: 'Spotify ne répond pas. Réessaie.',
}

const dateOf = (iso: string) => new Date(iso).toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
export const titleOf = (s: { title: string; createdAt: string }) => s.title || `Soirée du ${dateOf(s.createdAt)}`

export function Host() {
  const [info, setInfo] = useState<HostInfo>()
  const [signedOut, setSignedOut] = useState(false)
  const [problem, setProblem] = useState(() => SPOTIFY_PROBLEMS[new URLSearchParams(location.search).get('spotify') ?? ''] ?? '')
  const load = useCallback(async () => {
    const res = await call<HostInfo>('GET', '/api/host')
    if (res.ok) { setInfo(res.data); setSignedOut(false) }
    else if (res.status === UNAUTHORIZED) { setInfo(undefined); setSignedOut(true) }
    else setProblem(res.error)
  }, [])
  useEffect(() => { void load() }, [load])

  if (signedOut) return <SignIn onSignedIn={load} />
  if (!info) return <main className="phone"><h1>Mes soirées</h1><Problem text={problem} /></main>
  return <Sessions info={info} reload={load} problem={problem} />
}

function SignIn({ onSignedIn }: { onSignedIn: () => Promise<void> }) {
  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const { error, busy, run } = useAction()
  const submit = async () => {
    const ok = await run(async () => {
      const res = await call('POST', '/api/login', { login, password })
      if (res.ok) return res
      const wait = Math.ceil((res.retryAfter ?? 0) / 60)
      return { ok: false, error: wait ? `Trop d'essais. Réessaie dans ${plural(wait, 'minute')}.` : (LOGIN_ERRORS[res.error] ?? res.error) }
    })
    if (ok) await onSignedIn()
  }
  return (
    <main className="phone">
      <Disc />
      <h1 className="title">Organise la soirée</h1>
      <form className="card" onSubmit={e => { e.preventDefault(); void submit() }}>
        <label>Identifiant<input name="username" autoComplete="username" autoCapitalize="none" value={login} onChange={e => setLogin(e.target.value)} /></label>
        <label>Mot de passe<input name="password" type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} /></label>
        <Problem text={error} />
        <button className="go" disabled={busy || !login || !password}>Entrer</button>
      </form>
      <a className="quiet push" href="/">Rejoindre une partie avec un code</a>
    </main>
  )
}

function Sessions({ info, reload, problem }: { info: HostInfo; reload: () => Promise<void>; problem: string }) {
  const [title, setTitle] = useState('')
  const { error, busy, run } = useAction()
  const create = () => run(async () => {
    const res = await call<Summary>('POST', '/api/games', { title })
    if (res.ok) location.assign(`/ecran/${res.data.code}`)
    return res
  })
  const act = async (method: string, path: string) => { if (await run(() => call(method, path))) await reload() }
  return (
    <main className="desk">
      <header className="line">
        <h1 className="fill">Mes soirées</h1>
        <span>{info.login}</span>
        <a className="btn mini" href="/">Accueil</a>
        <button className="mini" onClick={() => void act('POST', '/api/logout')}>Se déconnecter</button>
      </header>
      <Problem text={error || problem} />
      <section className="card">
        <form className="line wrap" onSubmit={e => { e.preventDefault(); void create() }}>
          <label className="fill">Nouvelle soirée
            <input value={title} maxLength={60} placeholder="Un nom, ou rien" onChange={e => setTitle(e.target.value)} />
          </label>
          <button className="go" disabled={busy}>Créer</button>
        </form>
      </section>
      <section className="card">
        <div className="line wrap">
          <div className="fill"><b>{info.spotify ? 'Spotify est connecté' : 'Spotify n’est pas connecté'}</b><br /><span className="small">Compte Premium, pour jouer les morceaux sur cet écran</span></div>
          {info.spotify
            ? <button className="mini" onClick={() => void act('DELETE', '/api/spotify')}>Déconnecter</button>
            : <a className="btn sunny" href="/api/spotify/login">Connecter Spotify</a>}
        </div>
      </section>
      {info.sessions.map(s => (
        <section key={s.code} className="card">
          <div className="line wrap">
            <div className="fill">
              <h2>{titleOf(s)}</h2>
              <p>{PHASES[s.phase]}, {plural(s.players, 'joueur')}, code <b>{s.code}</b></p>
            </div>
            <a className="btn go" href={`/ecran/${s.code}`}>Afficher sur la télé</a>
          </div>
          <div className="line wrap">
            {s.hasRecap && <a className="btn mini" href={`/bilan/${s.code}`}>Voir le bilan</a>}
            <SureButton className="mini" sure="Effacer listes, scores et photos ?" onSure={() => void act('DELETE', gamePath(s.code))}>Supprimer</SureButton>
          </div>
        </section>
      ))}
    </main>
  )
}
