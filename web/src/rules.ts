import type { MusicState } from './music'
import type { Player, Reveal, View, Line } from './types'

const NAMED_MISSING = 3
export const FOUND_POINTS = 2
export const TOP_POINTS = 5
const LOW_POINTS = 1
export const POINT_STEP = 6000
export const ROUND_TIME = 30_000

/** What a right answer wins in timer mode, after this listening time. */
export const speedPoints = (spent: number) => Math.max(LOW_POINTS, TOP_POINTS - Math.floor(spent / POINT_STEP))

const seconds = (time: number) => `${(time / 1000).toLocaleString('fr-FR', { minimumFractionDigits: 1, maximumFractionDigits: 1 })} s`

/** The first to find in timer mode, or nothing. */
export function fastest(view: View): string {
  const found = view.reveal?.votes.filter(v => v.points > 0) ?? []
  if (view.mode !== 'timer' || !found.length) return ''
  const first = found.reduce((a, b) => (b.time < a.time ? b : a))
  return `Plus rapide : ${nameOf(view.players, first.voter)}, en ${seconds(first.time)}.`
}

/** Without a player, or for a song written by hand, the round runs without music. */
export const isSilent = (view: View, music: MusicState) =>
  music === 'off' || music === 'error' || (!!view.round && !view.tv?.trackId)

export const plural = (n: number, one: string, many = one + 's') => `${n} ${n > 1 ? many : one}`

export function list(names: string[]): string {
  if (names.length < 2) return names[0] ?? ''
  return `${names.slice(0, -1).join(', ')} et ${names[names.length - 1]}`
}

export const nameOf = (players: Player[], id: string) => players.find(p => p.id === id)?.name ?? '?'
export const namesOf = (players: Player[], ids: string[]) => list(ids.map(id => nameOf(players, id)))

export const ranking = (players: Player[]) => players.toSorted((a, b) => (b.score ?? 0) - (a.score ?? 0))

/** The rank shown beside a player: tied players share it. */
export const place = (players: Player[], player: Player) =>
  1 + players.filter(p => (p.score ?? 0) > (player.score ?? 0)).length

const NAMED_WINNERS = 3

export function winner(players: Player[]): string {
  const best = Math.max(...players.map(p => p.score ?? 0))
  const first = players.filter(p => (p.score ?? 0) === best).map(p => p.name)
  if (first.length > NAMED_WINNERS) return `Égalité à ${first.length} !`
  return first.length > 1 ? `Égalité : ${list(first)}` : `${first[0] ?? '?'} gagne !`
}

export function outcome(players: Player[], reveal: Reveal): string {
  const { found, gain, culprits } = reveal
  const voters = reveal.votes.length
  const guilty = culprits.length > 1 ? 'les coupables' : 'le coupable'
  if (found === 0) return `Personne n'a trouvé : 0 point pour ${guilty}`
  if (found === voters) return `Tout le monde a trouvé : 0 point pour ${guilty}`
  const each = culprits.length > 1 ? ' chacun' : ''
  return `${found} sur ${voters} ${found > 1 ? 'ont' : 'a'} trouvé : ${plural(gain, 'point')}${each} pour ${namesOf(players, culprits)}`
}

export const missing = (view: View) =>
  view.players.filter(p => !p.away && !view.round?.voted.includes(p.id))

/** Counts who is awaited, so that the total never includes someone set aside. */
export function voteCount(view: View): string {
  const late = missing(view)
  const voted = view.round?.voted.length ?? 0
  const count = `${plural(voted, 'vote')} sur ${voted + late.length}.`
  if (late.length === 0 || late.length > NAMED_MISSING) return count
  return `${count} On attend ${list(late.map(p => p.name))}.`
}

export function blocked(view: View, minimum = 3): string {
  const active = view.players.filter(p => !p.away)
  if (active.length < minimum) return `Il faut au moins ${minimum} joueurs.`
  const late = active.filter(p => !p.ready)
  if (late.length > NAMED_MISSING) return `On attend ${late.length} listes.`
  return late.length ? `On attend ${list(late.map(p => p.name))}.` : ''
}

export function tally(choices: string[], reveal: Reveal) {
  return choices
    .map(id => ({
      id,
      guilty: reveal.culprits.includes(id),
      voters: reveal.votes.filter(v => v.choice === id).map(v => v.voter),
    }))
    .sort((a, b) => b.voters.length - a.voters.length)
}

/** The points this round gave to a player. */
export function gainOf(reveal: Reveal, id: string): number {
  if (reveal.culprits.includes(id)) return reveal.gain
  return reveal.votes.find(v => v.voter === id)?.points ?? 0
}

export interface Verdict { label: string; points: number; good: boolean }

export function verdict(view: View): Verdict {
  const { me, reveal } = view
  if (!me || !reveal) return { label: '', points: 0, good: false }
  if (reveal.culprits.includes(me.id)) return { label: "C'était ton titre", points: reveal.gain, good: true }
  const vote = reveal.votes.find(v => v.voter === me.id)
  if (!vote) return { label: "Tu n'as pas voté", points: 0, good: false }
  return vote.points
    ? { label: view.mode === 'timer' ? `Bien vu, en ${seconds(vote.time)}` : 'Bien vu', points: vote.points, good: true }
    : { label: 'Fausse piste', points: 0, good: false }
}

/** The line sung at this position, and the one after it. */
export function sungLines(lines: Line[], position: number) {
  const i = lines.findLastIndex(l => l.at <= position)
  return { now: lines[i]?.text ?? '', next: lines[i + 1]?.text ?? '' }
}

export type Step = 'reveal' | 'confirm' | 'next' | 'none'

/** What the host's next step does; revealing asks first while votes are missing. */
export function nextStep(view: View, confirmed: boolean): Step {
  if (view.phase === 'reveal') return 'next'
  if (view.phase !== 'round' || !view.round?.voted.length) return 'none'
  return missing(view).length && !confirmed ? 'confirm' : 'reveal'
}
