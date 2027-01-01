export type Phase = 'setup' | 'lobby' | 'round' | 'reveal' | 'end'

export interface Track { id: string; title: string; artist: string; cover: string }
export interface Player { id: string; name: string; photo: string; ready: boolean; away: boolean; score?: number }
export interface Round { index: number; total: number; theme: string; title: string; artist: string; choices: string[]; voted: string[] }
export type Mode = 'classic' | 'timer'
/** The time is in milliseconds, known only in timer mode. */
export interface Vote { voter: string; choice: string; points: number; time: number }
/** The listening time spent when the view was sent, in timer mode. */
export interface Clock { spent: number; running: boolean }
export interface Reveal { culprits: string[]; votes: Vote[]; found: number; gain: number }
/** A picture of the evening, and who took it. */
export interface Shot { name: string; by: string }
/** A Spotify playlist holding the songs played for a theme. */
export interface Playlist { theme: string; id: string }
export interface Me { id: string; picks: { theme: string; track: Track }[]; submitted: boolean; vote: string; stake?: number }
export interface Tv {
  bank: string[]
  own: string[]
  length: number
  progress: Record<string, number>
  connected: string[]
  seatRequests: string[]
  trackId?: string
  cover?: string
  canRematch: boolean
  shots: Shot[]
  playlistsLeft: boolean
}
export interface View {
  code: string
  title: string
  phase: Phase
  themes: string[]
  players: Player[]
  rounds: number
  mode: Mode
  clock?: Clock
  round?: Round
  reveal?: Reveal
  me?: Me
  tv?: Tv
  seatPending?: boolean
  joinUrl?: string
  playlists?: Playlist[]
}
export interface Summary { code: string; title: string; phase: Phase; players: number; createdAt: string; hasRecap: boolean }
export interface Line { at: number; text: string }
export interface HostInfo { login: string; spotify: boolean; sessions: Summary[] }
export interface Recap extends Omit<Summary, 'players'> {
  players: Player[]
  rounds: { theme: string; track: Track; culprits: string[]; voters: number; found: number; typed: boolean }[]
  shots: Shot[]
  playlists: Playlist[]
  playlistsLeft: boolean
}
