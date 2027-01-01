import { useEffect, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { call, gamePath } from './api'
import { Avatar } from './drawings'
import { place, ranking, FOUND_POINTS, POINT_STEP, TOP_POINTS } from './rules'
import type { Link } from './live'
import type { Mode, Playlist, View } from './types'

const CONFIRM_DELAY = 5000

export const Problem = ({ text }: { text: string }) => <p className="err" role="alert">{text}</p>

/** Runs an action and keeps the reason when it is refused. */
export function useAction() {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const run = async (action: () => Promise<{ ok: boolean; error?: string }>) => {
    setBusy(true)
    const result = await action()
    setBusy(false)
    setError(result.ok ? '' : (result.error ?? ''))
    return result.ok
  }
  return { error, setError, busy, run }
}

/** Asks once more before doing something that cannot be undone. */
export function SureButton({ sure, onSure, children, ...rest }: { sure: string; onSure: () => void; children: ReactNode } & ButtonHTMLAttributes<HTMLButtonElement>) {
  const [asked, setAsked] = useState(false)
  useEffect(() => {
    if (!asked) return
    const timer = setTimeout(() => setAsked(false), CONFIRM_DELAY)
    return () => clearTimeout(timer)
  }, [asked])
  return (
    <button {...rest} onClick={e => {
      // The second half of a double click confirms nothing.
      if (e.detail > 1) return
      if (asked) onSure()
      setAsked(!asked)
    }}>
      {asked ? sure : children}
    </button>
  )
}

/** A song written by hand has no cover. */
export const Cover = ({ url, size }: { url: string; size: number }) =>
  url ? <img src={url} alt="" width={size} height={size} /> : <span className="nocover" style={{ width: size, height: size }} aria-hidden="true">♪</span>

export const Offline = ({ link }: { link: Link }) =>
  link === 'lost' ? <div className="off" role="status">Connexion perdue, nouvelle tentative…</div> : null

export function Rank({ view, from = 0, to, size = 36, self }: { view: Pick<View, 'code' | 'players'>; from?: number; to?: number; size?: number; self?: string }) {
  return (
    <ol className="rank">
      {ranking(view.players).slice(from, to).map(p => (
        <li key={p.id} className={p.id === self ? 'line me' : 'line'}>
          <span className="place">{place(view.players, p)}</span>
          <Avatar view={view} id={p.id} size={size} />
          <span className="fill">{p.name}</span>
          <b>{p.score}</b>
        </li>
      ))}
    </ol>
  )
}

const STEPS = { 1: 180, 2: 130, 3: 100 }
const FACES = { 1: 92, 2: 74, 3: 74 }
const TV_STEP = 1.75
const TV_FACE = 1.45

/** Tied players stand on steps of the same height. */
export function Podium({ view, big }: { view: View; big?: boolean }) {
  const [first, second, third] = ranking(view.players)
  const step = (player: typeof first) => {
    if (!player) return null
    const rank = place(view.players, player) as keyof typeof STEPS
    return (
      <div key={player.id}>
        <Avatar view={view} id={player.id} size={FACES[rank] * (big ? TV_FACE : 1)} />
        <b>{player.name}</b>
        <div className={rank === 1 ? 'step first' : 'step'} style={{ height: STEPS[rank] * (big ? TV_STEP : 1) }}>
          <span className="n">{player.score}</span><br />{(player.score ?? 0) > 1 ? 'points' : 'point'}
        </div>
      </div>
    )
  }
  return <div className={big ? 'podium big' : 'podium'}>{step(second)}{step(first)}{step(third)}</div>
}

/** How to play and to score, the same words for the players and the host. */
export function Rules({ mode }: { mode: Mode }) {
  const timed = mode === 'timer'
  return (
    <div className="rules">
      <p>Une chanson passe. Quelqu'un ici l'a choisie en secret : c'est le coupable. À toi de le trouver.</p>
      <ul>
        {timed
          ? <li><b className="n">{TOP_POINTS}</b><span>points si tu trouves vite : 1 de moins toutes les {POINT_STEP / 1000} secondes.</span></li>
          : <li><b className="n">{FOUND_POINTS}</b><span>points si tu accuses le bon coupable.</span></li>}
        <li><b className="n">1</b><span>point par votant trompé, si c'est ton titre.</span></li>
        <li><b className="n">0</b><span>si c'est ton titre et que personne ne te trouve.</span></li>
      </ul>
      {timed && <p><b>Une seule réponse par chanson,</b> impossible de la changer.</p>}
      <p><b>Exemple :</b> 9 personnes votent et 3 te trouvent. Tu en as trompé 6 : tu gagnes 6 points.</p>
      <p>Choisis donc des titres qui te ressemblent un peu, sans te trahir.</p>
      <p>C'est ton titre ? Vote quand même pour te cacher : ton vote ne compte pas.</p>
      <p>Si deux joueurs ont pris la même chanson, les deux sont coupables. Accuser l'un ou l'autre est juste.</p>
    </div>
  )
}

/** Makes a Spotify playlist per theme with the songs played, or adds those of the rematch. */
export function PlaylistMaker({ code, some, login, onDone }: { code: string; some: boolean; login: string; onDone?: () => void }) {
  const { error, busy, run } = useAction()
  const make = async () => { if (await run(() => call('POST', `${gamePath(code)}/playlists`))) onDone?.() }
  return (
    <>
      <button className="sunny" disabled={busy} onClick={() => void make()}>{busy ? 'Création…' : some ? 'Compléter les playlists' : 'Créer les playlists'}</button>
      <Problem text={error} />
      {error && <a className="btn" href={login}>Reconnecter Spotify</a>}
    </>
  )
}

export const PlaylistLinks = ({ playlists }: { playlists: Playlist[] }) => (
  <ul className="playlists">
    {playlists.map(p => <li key={p.id}><a href={`https://open.spotify.com/playlist/${p.id}`} target="_blank" rel="noreferrer">{p.theme}</a></li>)}
  </ul>
)
