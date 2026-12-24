import { useEffect, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { Avatar } from './drawings'
import { place, ranking } from './rules'
import type { Link } from './live'
import type { View } from './types'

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

export const Offline = ({ link }: { link: Link }) =>
  link === 'lost' ? <div className="off" role="status">Connexion perdue, nouvelle tentative…</div> : null

export function Rank({ view, from = 0 }: { view: Pick<View, 'code' | 'players'>; from?: number }) {
  return (
    <ol className="rank">
      {ranking(view.players).slice(from).map(p => (
        <li key={p.id} className="line">
          <span className="place">{place(view.players, p)}</span>
          <Avatar view={view} id={p.id} size={36} />
          <span className="fill">{p.name}</span>
          <b>{p.score}</b>
        </li>
      ))}
    </ol>
  )
}

export function Podium({ view }: { view: View }) {
  const [first, second, third] = ranking(view.players)
  const step = (player: typeof first, height: number, top = false) => player && (
    <div key={player.id}>
      <Avatar view={view} id={player.id} size={top ? 88 : 70} />
      <b>{player.name}</b>
      <div className={top ? 'step first' : 'step'} style={{ height }}><span className="n">{player.score}</span><br />points</div>
    </div>
  )
  return <div className="podium">{step(second, 130)}{step(first, 180, true)}{step(third, 100)}</div>
}
