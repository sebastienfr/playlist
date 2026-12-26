import { describe, expect, it } from 'vitest'
import { blocked, isSilent, missing, nextStep, outcome, place, ranking, tally, verdict, voteCount, winner, sungLines, gainOf, fastest, speedPoints } from './rules'
import type { Player, Reveal, View } from './types'

const names = ['Ana', 'Bob', 'Chloé', 'David', 'Emma', 'Farid']
const players = (...scores: number[]): Player[] =>
  scores.map((score, i) => ({ id: `p${i}`, name: names[i]!, photo: '', ready: true, away: false, score }))
const reveal = (found: number, voters: number, gain: number, culprits = ['p0']): Reveal => ({
  culprits,
  found,
  gain,
  votes: Array.from({ length: voters }, (_, i) => ({ voter: `p${i + 1}`, choice: i < found ? 'p0' : 'p5', points: i < found ? 2 : 0, time: 0 })),
})
const view = (more: Partial<View>): View => ({
  code: 'ABCDEF', title: '', phase: 'round', themes: [], players: players(0, 0, 0, 0, 0), rounds: 5, mode: 'classic',
  round: { index: 0, total: 5, theme: '', title: '', artist: '', choices: ['p0', 'p1'], voted: [] }, ...more,
})
const voted = (...ids: string[]) => ({ ...view({}).round!, voted: ids })

describe('isSilent', () => {
  const tv = (trackId?: string) => view({ tv: { trackId } as View['tv'] })
  it('waits for the music of a Spotify song only', () => {
    expect(isSilent(tv('id'), 'ready')).toBe(false)
    expect(isSilent(tv('id'), 'loading')).toBe(false)
    expect(isSilent(tv(), 'ready')).toBe(true)
    expect(isSilent(tv('id'), 'off')).toBe(true)
    expect(isSilent(tv('id'), 'error')).toBe(true)
  })
  it('keeps the lobby on the player alone', () => {
    expect(isSilent({ ...tv(), round: undefined }, 'ready')).toBe(false)
  })
})

describe('ranking', () => {
  it('sorts by score and shares the rank of tied players', () => {
    const all = players(3, 7, 7, 1)
    expect(ranking(all).map(p => p.name)).toEqual(['Bob', 'Chloé', 'Ana', 'David'])
    expect(all.map(p => place(all, p))).toEqual([3, 1, 1, 4])
  })
  it('names the winner or the tie', () => {
    expect(winner(players(1, 4, 2))).toBe('Bob gagne !')
    expect(winner(players(4, 4, 4))).toBe('Égalité : Ana, Bob et Chloé')
    expect(winner(players(4, 4, 4, 4))).toBe('Égalité à 4 !')
  })
})

describe('outcome', () => {
  it.each([
    [reveal(0, 5, 0), "Personne n'a trouvé : 0 point pour le coupable"],
    [reveal(5, 5, 0), 'Tout le monde a trouvé : 0 point pour le coupable'],
    [reveal(1, 5, 4), '1 sur 5 a trouvé : 4 points pour Ana'],
    [reveal(4, 5, 1), '4 sur 5 ont trouvé : 1 point pour Ana'],
    [reveal(1, 3, 2, ['p0', 'p1']), '1 sur 3 a trouvé : 2 points chacun pour Ana et Bob'],
  ])('%#', (r, text) => expect(outcome(players(0, 0, 0, 0, 0, 0), r)).toBe(text))
})

describe('votes', () => {
  it('names the missing voters once three or fewer remain', () => {
    expect(voteCount(view({ round: voted('p0') }))).toBe('1 vote sur 5.')
    expect(voteCount(view({ round: voted('p0', 'p1') }))).toBe('2 votes sur 5. On attend Chloé, David et Emma.')
  })
  it('does not wait for a player set aside', () => {
    const v = view({ round: voted('p0', 'p1', 'p2', 'p3') })
    v.players[4]!.away = true
    expect(missing(v)).toEqual([])
    expect(voteCount(v)).toBe('4 votes sur 4.')
  })
  it('groups the votes, most chosen first', () => {
    expect(tally(['p5', 'p0'], reveal(3, 4, 1)).map(t => [t.id, t.guilty, t.voters.length])).toEqual([['p0', true, 3], ['p5', false, 1]])
  })
})

describe('verdict', () => {
  const me = (id: string) => view({ phase: 'reveal', me: { id, picks: [], submitted: true, vote: '' }, reveal: reveal(1, 2, 3) })
  it('tells each player what they won', () => {
    expect(verdict(me('p0'))).toMatchObject({ label: "C'était ton titre", points: 3 })
    expect(verdict(me('p1'))).toMatchObject({ label: 'Bien vu', points: 2 })
    expect(verdict(me('p2'))).toMatchObject({ label: 'Fausse piste', points: 0 })
    expect(verdict(me('p4'))).toMatchObject({ label: "Tu n'as pas voté", points: 0 })
  })
})

describe('host steps', () => {
  it('asks before revealing while votes are missing', () => {
    expect(nextStep(view({}), false)).toBe('none')
    expect(nextStep(view({ round: voted('p0') }), false)).toBe('confirm')
    expect(nextStep(view({ round: voted('p0') }), true)).toBe('reveal')
    expect(nextStep(view({ round: voted('p0', 'p1', 'p2', 'p3', 'p4') }), false)).toBe('reveal')
    expect(nextStep(view({ phase: 'reveal' }), false)).toBe('next')
    expect(nextStep(view({ phase: 'lobby' }), true)).toBe('none')
  })
  it('explains why the game cannot start', () => {
    expect(blocked(view({ players: players(0, 0) }))).toBe('Il faut au moins 3 joueurs.')
    const v = view({})
    v.players[1]!.ready = false
    expect(blocked(v)).toBe('On attend Bob.')
    v.players[1]!.ready = true
    expect(blocked(v)).toBe('')
  })
})

it('follows the lyrics', () => {
  const lines = [{ at: 1000, text: 'un' }, { at: 2000, text: '' }, { at: 3000, text: 'deux' }]
  expect(sungLines(lines, 0)).toEqual({ now: '', next: 'un' })
  expect(sungLines(lines, 1500)).toEqual({ now: 'un', next: '' })
  expect(sungLines(lines, 2000)).toEqual({ now: '', next: 'deux' })
  expect(sungLines(lines, 9000)).toEqual({ now: 'deux', next: '' })
  expect(sungLines([], 9000)).toEqual({ now: '', next: '' })
})

it('tells what each player gained', () => {
  const reveal: Reveal = { culprits: ['a'], found: 1, gain: 1, votes: [{ voter: 'b', choice: 'a', points: 2, time: 0 }, { voter: 'c', choice: 'b', points: 0, time: 0 }] }
  expect(['a', 'b', 'c', 'd'].map(id => gainOf(reveal, id))).toEqual([1, 2, 0, 0])
})

describe('timer mode', () => {
  it('lowers the stake at each step', () => {
    expect([0, 5999, 6000, 12_000, 18_000, 24_000, 30_000, 40_000].map(speedPoints)).toEqual([5, 5, 4, 3, 2, 1, 1, 1])
  })
  it('names the fastest to find', () => {
    const votes = [{ voter: 'p1', choice: 'p0', points: 3, time: 12_400 }, { voter: 'p2', choice: 'p0', points: 5, time: 3240 }, { voter: 'p3', choice: 'p4', points: 0, time: 900 }]
    const v = view({ phase: 'reveal', mode: 'timer', reveal: { culprits: ['p0'], found: 2, gain: 1, votes }, me: { id: 'p1', picks: [], submitted: true, vote: '' } })
    expect(fastest(v)).toBe('Plus rapide : Chloé, en 3,2 s.')
    expect(verdict(v)).toMatchObject({ label: 'Bien vu, en 12,4 s', points: 3 })
    expect(fastest({ ...v, mode: 'classic' })).toBe('')
    expect(fastest({ ...v, reveal: { ...v.reveal!, votes: [votes[2]!] } })).toBe('')
  })
})
