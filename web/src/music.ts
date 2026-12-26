import { useCallback, useEffect, useRef, useState } from 'react'
import { call, gamePath } from './api'

const SDK_URL = 'https://sdk.scdn.co/spotify-player.js'
const PLAYER_NAME = 'Délit de playlist'
const TOKEN_RETRY_DELAY = 2000
const NOT_CONNECTED = 409
const UNAUTHORIZED = 401
const SIGNED_OUT = 'Ta session a expiré : reconnecte-toi depuis Mes soirées.'
const LOAD_FAILED = 'Lecteur Spotify injoignable. Recharge la page.'

interface PlayerState { paused: boolean }
interface SpotifyPlayer {
  connect(): Promise<boolean>
  disconnect(): void
  pause(): Promise<void>
  getCurrentState(): Promise<{ position: number } | null>
  resume(): Promise<void>
  activateElement(): Promise<void>
  addListener(event: string, listener: (payload: never) => void): void
}
declare global {
  interface Window {
    onSpotifyWebPlaybackSDKReady?: () => void
    Spotify?: { Player: new (options: { name: string; volume: number; getOAuthToken: (give: (token: string) => void) => void }) => SpotifyPlayer }
  }
}

let sdk: Promise<void> | undefined
const loadSdk = () => sdk ??= new Promise((resolve, reject) => {
  window.onSpotifyWebPlaybackSDKReady = resolve
  const script = document.createElement('script')
  script.src = SDK_URL
  script.onerror = () => { sdk = undefined; script.remove(); reject(new Error(LOAD_FAILED)) }
  document.head.append(script)
})

const ERRORS: Record<string, string> = {
  initialization_error: 'Ce navigateur ne peut pas lire Spotify. Ouvre la page dans Chrome.',
  authentication_error: 'Spotify demande de te reconnecter.',
  account_error: 'Il faut un compte Spotify Premium.',
  playback_error: 'Spotify ne peut pas lire ce morceau.',
}

export type MusicState = 'off' | 'loading' | 'ready' | 'error'

/**
 * Plays the current round on this page by itself, reveal included. The game never waits for it: without
 * a player, the evening goes on with the music played some other way.
 */
export function useMusic(code: string, connected: boolean, round: number | undefined, listening: boolean) {
  const [state, setState] = useState<MusicState>('off')
  const [error, setError] = useState('')
  const [playing, setPlaying] = useState(false)
  const player = useRef<SpotifyPlayer>(undefined)
  const device = useRef('')
  const started = useRef<number>(undefined)
  // What the host asked for: sound that starts late, after its round, is stopped.
  const wanted = useRef(false)
  const asking = useRef(false)
  const stopping = useRef<Promise<void>>(undefined)

  useEffect(() => {
    if (!connected) { setState('off'); return }
    let stopped = false
    const broken = (message: string) => { if (!stopped) { setError(message); setState('error') } }
    setState('loading')
    loadSdk().then(() => {
      if (stopped) return
      const p = new window.Spotify!.Player({
        name: PLAYER_NAME,
        volume: 1,
        getOAuthToken: async function ask(give) {
          const res = await call<{ token: string }>('GET', '/api/spotify/token')
          if (stopped) return
          if (res.ok) give(res.data.token)
          else if (res.status === NOT_CONNECTED) broken(res.error)
          else if (res.status === UNAUTHORIZED) broken(SIGNED_OUT)
          else setTimeout(() => void ask(give), TOKEN_RETRY_DELAY)
        },
      })
      p.addListener('ready', ({ device_id }: { device_id: string }) => { device.current = device_id; setError(''); setState('ready') })
      p.addListener('not_ready', () => { started.current = undefined; setPlaying(false); setState('loading') })
      p.addListener('player_state_changed', (s: PlayerState | null) => {
        const sounding = !!s && !s.paused
        // No state means that another device took over: the track must be loaded again.
        if (!s) started.current = undefined
        setPlaying(sounding)
        if (sounding && !wanted.current) void p.pause()
      })
      p.addListener('autoplay_failed', () => { setPlaying(false); setError('Clique sur Lecture pour lancer le son.') })
      for (const [event, message] of Object.entries(ERRORS)) {
        p.addListener(event, () => (event === 'playback_error' ? setError(message) : broken(message)))
      }
      player.current = p
      void p.connect()
    }, (e: Error) => broken(e.message))
    return () => {
      stopped = true
      player.current?.disconnect()
      player.current = undefined
      setPlaying(false)
    }
  }, [connected])

  // Leaving a round for the next one stops its music.
  useEffect(() => () => {
    if (round === undefined) return
    wanted.current = false
    started.current = undefined
    setPlaying(false)
    stopping.current = player.current?.pause()
  }, [round])

  const start = useCallback(async () => {
    wanted.current = true
    asking.current = true
    // The last song's pause must not stop this one.
    await stopping.current?.catch(() => {})
    const res = await call('POST', `${gamePath(code)}/host/play`, { device: device.current })
    asking.current = false
    if (!wanted.current) return
    if (res.ok) started.current = round
    else setError(res.error)
  }, [code, round])

  useEffect(() => {
    if (!listening || state !== 'ready' || started.current === round || asking.current) return
    setError('')
    void start()
  }, [listening, state, round, start])

  /** Browsers only allow sound after a click: the one that starts the game counts for the evening. */
  const unlock = useCallback(() => void player.current?.activateElement(), [])

  const toggle = useCallback(async () => {
    const p = player.current
    if (round === undefined || !p || state !== 'ready' || asking.current) return
    setError('')
    void p.activateElement()
    if (playing) { wanted.current = false; await p.pause(); return }
    if (started.current === round) { wanted.current = true; await p.resume(); return }
    await start()
  }, [round, state, playing, start])

  /** Milliseconds into the current round's song, once it has started. */
  const position = useCallback(async () => {
    if (round === undefined || started.current !== round) return undefined
    return (await player.current?.getCurrentState())?.position
  }, [round])

  return { state, error, playing, toggle, unlock, position }
}
