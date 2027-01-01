import qrcode from 'qrcode-generator'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { call, gamePath } from '../api'
import { Avatar, COLOURS, Cross, Disc, Ring } from '../drawings'
import { useGame, useTimeLeft } from '../live'
import { useMusic } from '../music'
import { blocked, fastest, gainOf, isSilent, missing, nameOf, namesOf, nextStep, outcome, plural, ranking, ROUND_TIME, speedPoints, sungLines, tally, voteCount, winner } from '../rules'
import type { HostInfo, Line, Mode, Shot, View } from '../types'
import { Offline, PlaylistMaker, Podium, Problem, Rank, SureButton, useAction, Rules } from '../ui'
import { SPOTIFY_PROBLEMS } from './Host'

const STAGE = { width: 1280, height: 720 }
const BAR_DELAY = 3000
const THEME_COUNT = 6
const MODES: { mode: Mode; name: string; hint: string }[] = [
  { mode: 'classic', name: 'Classique', hint: 'Chacun peut changer d’avis jusqu’à la révélation' },
  { mode: 'timer', name: 'Chrono', hint: 'Une seule réponse, plus de points aux plus rapides' },
]
const LENGTHS = [1, 2, 3, 4, 5, 6]
const MIN_PLAYERS = 3
const USUAL_PLAYERS = 10
const SHORT_THEME = 24
const LONG_THEME = 40
const CROWD = 8
const BIG_CROWD = 12
const BALLOT_LINES = 6
const LONG_LINE = 50
const SIDE = THEME_COUNT / 2
const REVEAL_TIME = 10_000
const RETRY_TIME = 3000
const SHOT_TIME = 6000
const TICK = 200
const LAST_SECONDS = 5
// A line shows a little early, to leave time to read it.
const LYRICS_LEAD = 300

/** Ignores the second half of a double click, which would take one more step. */
const once = (action: () => void) => (e: React.MouseEvent) => { if (e.detail < 2) action() }

// A clicked button would keep the focus, and with it the bar on screen.
const release = (e: React.MouseEvent) => { if (e.detail && document.activeElement instanceof HTMLElement) document.activeElement.blur() }

type Act = (action: string, body?: object) => Promise<boolean>

export function Tv({ code }: { code: string }) {
  const { view, link } = useGame(code, 'tv')
  const spotify = useSpotifyConnected()
  if (link === 'denied') { location.assign('/hote'); return null }
  if (link === 'gone') return <Stage><div className="col centred"><h1>Session introuvable</h1><a className="btn go" href="/hote">Mes soirées</a></div></Stage>
  if (!view?.tv) return <Stage><Welcome text="Connexion…" /><Offline link={link} /></Stage>
  return <Show view={view} spotify={spotify} link={link} />
}

function useSpotifyConnected() {
  const [connected, setConnected] = useState(false)
  useEffect(() => { void call<HostInfo>('GET', '/api/host').then(res => { if (res.ok) setConnected(res.data.spotify) }) }, [])
  return connected
}

/** A 1280 × 720 scene enlarged to the size of the screen. */
function Stage({ sun, children }: { sun?: boolean; children: React.ReactNode }) {
  const [scale, setScale] = useState(1)
  useEffect(() => {
    const fit = () => setScale(Math.min(innerWidth / STAGE.width, innerHeight / STAGE.height))
    fit()
    addEventListener('resize', fit)
    return () => removeEventListener('resize', fit)
  }, [])
  return <div className={sun ? 'tv sun' : 'tv'}><main className="stage" style={{ transform: `translate(-50%, -50%) scale(${scale})` }}>{children}</main></div>
}

type Panel = 'players' | 'rules' | undefined

function Show({ view, spotify, link }: { view: View; spotify: boolean; link: ReturnType<typeof useGame>['link'] }) {
  const { error, setError, run } = useAction()
  const [panel, setPanel] = useState<Panel>()
  const flip = (name: Panel) => setPanel(panel === name ? undefined : name)
  const [spotifyProblem] = useState(() => SPOTIFY_PROBLEMS[new URLSearchParams(location.search).get('spotify') ?? ''] ?? '')
  const round = view.phase === 'round' ? view.round?.index : undefined
  const music = useMusic(view.code, spotify, view.round?.index, view.phase === 'round' && !!view.tv!.trackId)
  // The evening runs by itself; the host may hold it, music included.
  const silent = isSilent(view, music.state)
  const [held, setHeld] = useState(false)
  useEffect(() => setHeld(false), [view.phase, view.round?.index])
  const toggle = useCallback(() => {
    if (round !== undefined && !silent) { setHeld(music.playing); void music.toggle(); return }
    setHeld(!held)
    if (!silent && music.playing !== held) void music.toggle()
  }, [round, silent, held, music.playing, music.toggle])
  // A song that cannot play does not stop the game.
  const running = !held && (music.playing || silent || !!music.error)
  useScreenOn()
  useServerClock(view, running)
  const act: Act = useCallback((action, body = {}) => run(() => call('POST', `${gamePath(view.code)}/host/${action}`, body)), [run, view.code])
  useEffect(() => setError(''), [view.phase, view.round?.index])

  // Asking to confirm holds until a vote arrives or the round ends.
  const moment = `${view.phase} ${view.round?.index} ${view.round?.voted.length}`
  const [confirmed, setConfirmed] = useState('')
  const next = useCallback(() => {
    const step = nextStep(view, confirmed === moment)
    if (step === 'confirm') setConfirmed(moment)
    else if (step !== 'none') void act(step, { round: view.round?.index })
  }, [view, confirmed, moment, act])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.target instanceof Element && e.target.closest('input, select, textarea')) return
      if (e.key === 'ArrowRight' && !e.repeat) { e.preventDefault(); next() }
      if (e.key === ' ' && view.round) { e.preventDefault(); if (!e.repeat) toggle() }
      if (e.key === 'Escape') setPanel(undefined)
    }
    addEventListener('keydown', onKey)
    return () => removeEventListener('keydown', onKey)
  }, [next, toggle, view.round])

  const common = (
    <>
      <button aria-expanded={panel === 'players'} onClick={() => flip('players')}>Joueurs</button>
      <button aria-expanded={panel === 'rules'} onClick={() => flip('rules')}>Règles</button>
      <a className="btn" href="/hote">Mes soirées</a>
      <Problem text={error} />
    </>
  )
  const scene = {
    setup: () => <Setup view={view} act={act} error={error || spotifyProblem} onRules={() => flip('rules')} />,
    lobby: () => (
      <Lobby view={view}>
        <LobbyControls view={view} act={act} onStart={music.unlock} />
        {silent && <Music music={music} code={view.code} problem={spotifyProblem} />}
        {common}
      </Lobby>
    ),
    round: () => <Listening key={view.round!.index} view={view} playing={music.playing} running={running} held={held} position={music.position} onTime={() => act('reveal', { round })} />,
    reveal: () => <Guilty key={view.round!.index} view={view} running={!held} onTime={() => act('next', { round: view.round?.index })} />,
    end: () => <End view={view} />,
  }[view.phase]

  return (
    <Stage sun={view.phase === 'reveal'}>
      {scene()}
      <Shots view={view} />
      {view.phase !== 'setup' && view.phase !== 'lobby' && (
        <Bar pinned={!!panel || !!error || (view.phase === 'round' && !!(music.error || (music.state === 'off' && spotifyProblem))) || confirmed === moment}>
          {view.phase === 'round' && (
            <>
              {view.tv!.trackId ? <Music music={music} code={view.code} problem={spotifyProblem} /> : <span>Titre écrit à la main : lance-le toi-même</span>}
              {silent && <button onClick={toggle}>{held ? 'Reprendre' : 'Pause'}</button>}
              <button className="go" disabled={!view.round?.voted.length} onClick={once(next)}>
                {confirmed === moment ? `Il manque ${plural(missing(view).length, 'vote')}. Révéler quand même ?` : 'Révéler le coupable'}
              </button>
              <SureButton key={round} sure="Passer sans donner de points ?" onSure={() => void act('skip', { round })}>Passer ce morceau</SureButton>
            </>
          )}
          {view.phase === 'reveal' && (
            <>
              <button className="sunny wide" onClick={toggle}>{held ? 'Reprendre' : 'Pause'}</button>
              <button className="go" onClick={once(next)}>{view.round!.index + 1 === view.round!.total ? 'Classement final' : 'Titre suivant'}</button>
            </>
          )}
          {view.phase === 'end' && (
            <>
              {view.tv!.canRematch && <button className="go" onClick={() => { music.unlock(); void act('start') }}>Revanche avec les titres non joués</button>}
              {view.tv!.playlistsLeft && <PlaylistMaker code={view.code} some={!!view.playlists?.length} login={`/api/spotify/login?game=${view.code}`} />}
              <a className="btn" href={`/bilan/${view.code}`}>Voir le bilan</a>
            </>
          )}
          {(view.phase === 'round' || view.phase === 'reveal') && (
            <SureButton key={`finish ${view.phase} ${view.round?.index}`} sure="Aller au classement maintenant ?" onSure={() => void act('finish')}>Terminer la partie</SureButton>
          )}
          {common}
        </Bar>
      )}
      {panel === 'players' && <Players view={view} act={act} close={() => setPanel(undefined)} />}
      {panel === 'rules' && <Guide mode={view.mode} close={() => setPanel(undefined)} />}
      <SeatRequests view={view} act={act} />
      <Offline link={link} />
    </Stage>
  )
}

/** The host's controls: they show up when the mouse moves, or when they have something to say. */
function Bar({ pinned, children }: { pinned: boolean; children: React.ReactNode }) {
  const [awake, setAwake] = useState(true)
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    const wake = () => {
      setAwake(true)
      clearTimeout(timer)
      timer = setTimeout(() => setAwake(false), BAR_DELAY)
    }
    wake()
    addEventListener('mousemove', wake)
    addEventListener('focusin', wake)
    return () => {
      clearTimeout(timer)
      removeEventListener('mousemove', wake)
      removeEventListener('focusin', wake)
    }
  }, [])
  const shown = awake || pinned
  useEffect(() => {
    document.body.style.cursor = shown ? '' : 'none'
    return () => { document.body.style.cursor = '' }
  }, [shown])
  return <div className={shown ? 'controls' : 'controls asleep'} role="toolbar" aria-label="Pilotage" onClick={release}>{children}</div>
}

function Music({ music, code, problem }: { music: ReturnType<typeof useMusic>; code: string; problem: string }) {
  if (music.state === 'off') return <><Problem text={problem} /><a className="btn sunny" href={`/api/spotify/login?game=${code}`}>Connecter Spotify</a></>
  if (music.state === 'error') return <><Problem text={music.error} /><a className="btn sunny" href={`/api/spotify/login?game=${code}`}>Reconnecter</a></>
  return (
    <>
      <button className="sunny wide" disabled={music.state !== 'ready'} onClick={() => void music.toggle()}>
        {music.state === 'loading' ? 'Lecteur…' : music.playing ? 'Pause' : 'Lecture'}
      </button>
      <Problem text={music.error} />
    </>
  )
}

const Welcome = ({ text }: { text: string }) => (
  <><Disc /><div className="col beside centred"><h1 className="huge">Délit de playlist</h1><p className="big">{text}</p></div></>
)

interface Draft { themes: string[]; length: number; mode: Mode }

function Setup({ view, act, error, onRules }: { view: View; act: Act; error: string; onRules: () => void }) {
  const [own, setOwn] = useState('')
  const { bank } = view.tv!
  // Quick clicks build on each other instead of on the last view received.
  const [draft, setDraft] = useState<Draft>()
  const latest = useRef(draft)
  const sending = useRef(Promise.resolve())
  const saved: Draft = { themes: view.themes, length: view.tv!.length, mode: view.mode }
  const { themes, length, mode } = draft ?? saved
  const keep = (next: typeof draft) => { latest.current = next; setDraft(next) }
  const change = (edit: (now: Draft) => Draft, added?: string) => {
    const next = edit(latest.current ?? saved)
    keep(next)
    sending.current = sending.current.then(async () => {
      if (added && !await act('theme', { theme: added })) { setOwn(added); keep(undefined); return }
      if (!await act('configure', next)) keep(undefined)
    })
  }
  const crowd = view.players.length >= MIN_PLAYERS ? view.players.length : USUAL_PLAYERS
  const flip = (t: string) => change(now => ({ ...now, themes: now.themes.includes(t) ? now.themes.filter(x => x !== t) : [...now.themes, t] }))
  const add = () => {
    const theme = own.trim()
    setOwn('')
    // The page adds it to its own draft, so that a click made meanwhile keeps it.
    change(now => (now.themes.length < THEME_COUNT && !now.themes.includes(theme) ? { ...now, themes: [...now.themes, theme] } : now), theme)
  }
  const open = async () => { await sending.current; await act('open') }
  const { own: mine } = view.tv!
  const free = (list: string[]) => list.filter(t => !themes.includes(t))
  const slots = Array.from({ length: THEME_COUNT }, (_, i) => themes[i])
  const side = (from: number) => slots.slice(from, from + SIDE).map((t, i) => (
    <li key={t ?? i} className={t ? '' : 'free'}>
      <span className="fill">{t ?? 'Place libre'}</span>
      {t && <button className="icon" aria-label={`Retirer « ${t} »`} onClick={() => flip(t)}><Cross /></button>}
    </li>
  ))
  return (
    <>
      <section className="sleeve" aria-label="Les thèmes de la soirée">
        <h1>La playlist de ce soir</h1>
        <p><b>{themes.length === THEME_COUNT ? `${THEME_COUNT} thèmes, c'est complet` : `${plural(themes.length, 'thème')} sur ${THEME_COUNT}`}</b></p>
        <h2>Face A</h2>
        <ul>{side(0)}</ul>
        <h2>Face B</h2>
        <ul>{side(SIDE)}</ul>
      </section>
      <div className="col">
        <form onSubmit={e => { e.preventDefault(); add() }}>
          <div className="line"><label htmlFor="own" className="fill title">Invente un thème</label><button type="button" className="mini" onClick={onRules}>Règles</button><a className="btn mini" href="/hote">Mes soirées</a></div>
          <div className="line own">
            <input id="own" className="fill" value={own} maxLength={70} placeholder="Celle qui te rappelle un ex" onChange={e => setOwn(e.target.value)} />
            <button className="sunny" disabled={!own.trim()}>Ajouter</button>
          </div>
        </form>
        <Problem text={error} />
        <div className="reserve">
          {free(mine).length > 0 && (
            <>
              <h2>Mes thèmes</h2>
              <div className="chips">
                {free(mine).map(t => (
                  <span key={t} className="mine">
                    <button disabled={themes.length >= THEME_COUNT} onClick={() => flip(t)}>{t}</button>
                    <button className="icon" aria-label={`Oublier « ${t} »`} onClick={() => void act('forget', { theme: t })}><Cross /></button>
                  </span>
                ))}
              </div>
            </>
          )}
          <h2>Les classiques</h2>
          <div className="chips">{free(bank.filter(t => !mine.includes(t))).map(t => <button key={t} disabled={themes.length >= THEME_COUNT} onClick={() => flip(t)}>{t}</button>)}</div>
        </div>
        <div className="length push" role="group" aria-label="Mode de jeu">
          <b>Mode de jeu</b>
          <div className="line">
            <div className="chips modes">{MODES.map(m => <button key={m.mode} aria-pressed={m.mode === mode} onClick={() => change(now => ({ ...now, mode: m.mode }))}>{m.name}</button>)}</div>
            <span>{MODES.find(m => m.mode === mode)?.hint}</span>
          </div>
        </div>
        <div className="line launch">
          <div className="length fill" role="group" aria-label="Titres joués par personne">
            <b>Titres joués par personne</b>
            <div className="chips">
              {LENGTHS.map(n => <button key={n} aria-pressed={n === length} onClick={() => change(now => ({ ...now, length: n }))}>{n}</button>)}
            </div>
            <span>Environ {plural(length * crowd, 'titre')} à {crowd} joueurs</span>
          </div>
          <button className="go large" disabled={themes.length !== THEME_COUNT} onClick={() => void open()}>Ouvrir le salon</button>
        </div>
      </div>
    </>
  )
}

function QrCode({ text }: { text: string }) {
  const svg = useMemo(() => {
    const qr = qrcode(0, 'M')
    qr.addData(text)
    qr.make()
    const n = qr.getModuleCount()
    let path = ''
    for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) if (qr.isDark(y, x)) path += `M${x} ${y}h1v1h-1z`
    return { n, path }
  }, [text])
  return <svg className="qr" viewBox={`-2 -2 ${svg.n + 4} ${svg.n + 4}`} role="img" aria-label="QR code pour rejoindre" shapeRendering="crispEdges"><path d={svg.path} fill="#2b0d1e" /></svg>
}

function Lobby({ view, children }: { view: View; children: React.ReactNode }) {
  const { players } = view
  const ready = players.filter(p => p.ready).length
  const { progress } = view.tv!
  const crowded = players.length > CROWD
  return (
    <>
      <div className="invite">
        <h1>Scanne et rejoins l'enquête</h1>
        <QrCode text={view.joinUrl!} />
        <p>ou tape ce code sur <b>{new URL(view.joinUrl!).host}</b></p>
        <b className="bigcode">{view.code}</b>
      </div>
      <section className="suspects">
        <div>
          <h2>{players.length ? `${plural(ready, 'liste prête', 'listes prêtes')} sur ${players.length}` : 'On attend les joueurs'}</h2>
          <p className="big">{blocked(view)}</p>
        </div>
        <div className={players.length > BIG_CROWD ? 'wall crowded packed' : crowded ? 'wall crowded' : 'wall'}>
          {players.map(p => (
            <div key={p.id} className={p.ready ? 'ready' : ''}><Avatar view={view} id={p.id} size={players.length > BIG_CROWD ? 56 : crowded ? 72 : 108} /><b>{p.name}</b><span>{p.ready ? 'Prêt' : `${progress[p.id]} sur ${THEME_COUNT}`}</span></div>
          ))}
        </div>
        <div className="line push start">{children}</div>
      </section>
    </>
  )
}

function LobbyControls({ view, act, onStart }: { view: View; act: Act; onStart: () => void }) {
  return (
    <>
      <button className="go" disabled={!!blocked(view)} onClick={() => { onStart(); void act('start') }}>Lancer la partie</button>
      <button onClick={() => void act('setup')}>Modifier les thèmes</button>
    </>
  )
}

/** Keeps the TV awake: nobody touches the Mac during the game. */
function useScreenOn() {
  useEffect(() => {
    let lock: WakeLockSentinel | undefined
    let gone = false
    const ask = async () => {
      if (document.visibilityState !== 'visible') return
      const got = await navigator.wakeLock?.request('screen').catch(() => undefined)
      if (gone) void got?.release()
      else lock = got
    }
    void ask()
    document.addEventListener('visibilitychange', ask)
    return () => { gone = true; document.removeEventListener('visibilitychange', ask); void lock?.release() }
  }, [])
}

/** Tells the server when the song starts and stops: it alone measures the answers. */
function useServerClock({ code, clock, round }: View, running: boolean) {
  const index = round?.index
  const timed = !!clock
  // One at a time, or a quick pause could arrive before the start it follows.
  const sending = useRef(Promise.resolve())
  useEffect(() => {
    if (!timed) return
    let stopped = false
    sending.current = sending.current.then(async () => {
      while (!stopped && !(await call('POST', `${gamePath(code)}/host/clock`, { round: index, running })).ok) {
        await new Promise(resolve => setTimeout(resolve, RETRY_TIME))
      }
    })
    return () => { stopped = true }
  }, [code, index, timed, running])
}

/** Moves on when the time is up, or starts over while there is nothing to move on with. */
function useCountdown({ time, running, ready, onTime }: { time: number; running: boolean; ready: boolean; onTime: () => Promise<boolean> }) {
  const [left, setLeft] = useState(time)
  useEffect(() => {
    if (!running) return
    let last = performance.now()
    const timer = setInterval(() => {
      const now = performance.now()
      const spent = now - last
      last = now
      setLeft(l => Math.max(0, l - spent))
    }, TICK)
    return () => clearInterval(timer)
  }, [running])
  const over = left === 0
  useEffect(() => {
    if (!over) return
    if (ready) void onTime().then(done => { if (!done) setLeft(RETRY_TIME) })
    else setLeft(time)
  }, [over])
  return left
}

function Clock({ left }: { left: number }) {
  const seconds = Math.ceil(left / 1000)
  return <b className={seconds <= LAST_SECONDS ? 'clock last' : 'clock'} role="timer" aria-label={plural(seconds, 'seconde')}>{seconds}</b>
}

type Position = () => Promise<number | undefined>

/** Follows the player. It gives nothing without lyrics or without a player. */
function useLyrics(code: string, position: Position) {
  const [lines, setLines] = useState<Line[]>([])
  const [sung, setSung] = useState<ReturnType<typeof sungLines>>()
  useEffect(() => { void call<Line[]>('GET', `${gamePath(code)}/lyrics`).then(res => { if (res.ok) setLines(res.data) }) }, [code])
  useEffect(() => {
    if (!lines.length) return
    let stopped = false
    const timer = setInterval(async () => {
      const at = await position()
      if (stopped || at === undefined) return
      const next = sungLines(lines, at + LYRICS_LEAD)
      setSung(was => (was?.now === next.now && was.next === next.next ? was : next))
    }, TICK)
    return () => { stopped = true; clearInterval(timer) }
  }, [lines, position])
  return sung
}

function Listening({ view, playing, running, held, position, onTime }: { view: View; playing: boolean; running: boolean; held: boolean; position: Position; onTime: () => Promise<boolean> }) {
  const round = view.round!
  const late = missing(view)
  const { clock } = view
  const free = useCountdown({ time: ROUND_TIME, running: running && !clock, ready: round.voted.length > 0, onTime })
  const timed = useTimeLeft(clock)
  const left = clock ? timed : free
  const over = !!clock && left === 0
  useEffect(() => {
    if (!over) return
    void onTime()
    const timer = setInterval(() => void onTime(), RETRY_TIME)
    return () => clearInterval(timer)
  }, [over])
  const sung = useLyrics(view.code, position)
  const players = view.players.filter(p => !p.away)
  return (
    <>
      <div className="platter"><Ring part={left / ROUND_TIME} /><Disc bare spin={playing} colour={COLOURS[round.index % COLOURS.length]} cover={view.tv!.cover} /></div>
      <Clock left={left} />
      {held ? <b className="held" role="status">En pause</b> : clock && <b className="held stakes">{plural(speedPoints(ROUND_TIME - left), 'point')}</b>}
      <div className={sung ? 'evidence sung' : 'evidence'}>
        <p className="big">Titre {round.index + 1} sur {round.total}</p>
        <h1 className={`framed ${round.theme.length > LONG_THEME ? 'long' : round.theme.length <= SHORT_THEME ? 'short' : ''}`}>{round.theme}</h1>
        <p className="song"><b>{round.title}</b><span>{round.artist}</span></p>
        <div className="push">
          <p className="big">{voteCount(view)}</p>
          <div className={players.length > BIG_CROWD ? 'line voters tight' : 'line voters'} style={{ '--voters': players.length } as React.CSSProperties}>{players.map(p => <Avatar key={p.id} view={view} id={p.id} size={players.length > BIG_CROWD ? 34 : players.length > CROWD + 2 ? 43 : 52} late={late.includes(p)} />)}</div>
        </div>
      </div>
      {sung && <div className="lyrics"><p className={sung.now.length > LONG_LINE ? 'now long' : 'now'}>{sung.now}</p><p>{sung.next}</p></div>}
    </>
  )
}

function Guilty({ view, running, onTime }: { view: View; running: boolean; onTime: () => Promise<boolean> }) {
  const reveal = view.reveal!
  const round = view.round!
  const several = reveal.culprits.length > 1
  const packed = round.choices.length > BALLOT_LINES
  const crowd = round.choices.length > BIG_CROWD
  const left = useCountdown({ time: REVEAL_TIME, running, ready: true, onTime })
  return (
    <>
      <div className={several ? 'mugshots several' : 'mugshots'}>
        {reveal.culprits.map(id => <div key={id} className="mugshot"><div><Avatar view={view} id={id} size={340} /></div><b>{nameOf(view.players, id)}</b></div>)}
        <p className="stamp">{several ? 'Coupables' : 'Coupable'} !</p>
      </div>
      <div className="ballots">
        <div className="line">
          <h1 className={several ? 'fill several' : 'fill'}>{namesOf(view.players, reveal.culprits)}, {several ? 'expliquez-vous' : 'explique-toi'} !</h1>
          <span className="soon">{!running ? 'En pause,' : round.index + 1 === round.total ? 'Classement dans' : 'Titre suivant dans'} <Clock left={left} /> s</span>
        </div>
        <p className="played"><small>{round.theme}</small><b>{round.title}</b>, {round.artist}</p>
        <p>{[outcome(view.players, reveal), fastest(view)].filter(Boolean).join('. ')}</p>
        <div className={crowd ? 'tally packed crowd' : packed ? 'tally packed' : 'tally'}>{tally(round.choices, reveal).map(t => (
          <div key={t.id} className={t.guilty ? 'ballot ok' : 'ballot'}>
            <Avatar view={view} id={t.id} size={crowd ? 32 : packed ? 40 : 46} />
            <b className="name">{nameOf(view.players, t.id)}</b>
            <div className="fill line voted" style={{ '--voters': t.voters.length } as React.CSSProperties}>{t.voters.length
              ? t.voters.map(v => <Avatar key={v} view={view} id={v} size={packed || t.voters.length > CROWD ? 27 : 40} />)
              : !packed && "Personne n'y a cru"}</div>
            {(packed || t.voters.length > 0) && <b className="count">{t.voters.length}</b>}
          </div>
        ))}</div>
      </div>
      <ol className={view.players.length > BIG_CROWD ? 'scores packed' : 'scores'} aria-label="Classement provisoire">
        {ranking(view.players).map(p => {
          const gain = gainOf(reveal, p.id)
          return <li key={p.id}><Avatar view={view} id={p.id} size={view.players.length > BIG_CROWD ? 38 : 46} /><span>{p.name}</span><p><b>{p.score}</b>{gain > 0 && <i>+{gain}</i>}</p></li>
        })}
      </ol>
    </>
  )
}

function End({ view }: { view: View }) {
  return (
    <>
      <div className="platter won"><Disc bare spin={false} colour="#5a2a45" /></div>
      <h1 className="champion">{winner(view.players)}</h1>
      <Podium view={view} big />
      <section className={view.players.length > BIG_CROWD ? 'rest packed' : 'rest'}><h2>Après {plural(view.rounds, 'titre')}</h2>{!!view.playlists?.length && <p className="ready">Les playlists sont sur vos téléphones</p>}{view.players.length > 3 && <Rank view={view} from={3} size={view.players.length > BIG_CROWD ? 28 : 44} />}</section>
    </>
  )
}

/** Shows the pictures taken since the page opened, one after the other. */
function Shots({ view }: { view: View }) {
  const { shots } = view.tv!
  const seen = useRef<Set<string>>(undefined)
  const [queue, setQueue] = useState<Shot[]>([])
  useEffect(() => {
    const known = seen.current
    seen.current = new Set([...(known ?? []), ...shots.map(s => s.name)])
    const fresh = known ? shots.filter(s => !known.has(s.name)) : []
    if (fresh.length) setQueue(q => [...q, ...fresh])
  }, [shots])
  const done = useCallback(() => setQueue(q => q.slice(1)), [])
  const shot = queue[0]
  return shot ? <Polaroid key={shot.name} src={`${gamePath(view.code)}/photos/${shot.name}`} by={nameOf(view.players, shot.by)} place={view.phase} onDone={done} /> : null
}

function Polaroid({ src, by, place, onDone }: { src: string; by: string; place: string; onDone: () => void }) {
  const [loaded, setLoaded] = useState(false)
  useEffect(() => {
    if (!loaded) return
    const timer = setTimeout(onDone, SHOT_TIME)
    return () => clearTimeout(timer)
  }, [loaded, onDone])
  return (
    <figure className={`polaroid at-${place}`} hidden={!loaded} style={{ animationDuration: `${SHOT_TIME}ms` }}>
      <img src={src} alt="" onLoad={() => setLoaded(true)} onError={onDone} />
      <figcaption>{by}</figcaption>
    </figure>
  )
}

function Players({ view, act, close }: { view: View; act: Act; close: () => void }) {
  const { connected, progress } = view.tv!
  const status = (p: View['players'][number]) => {
    if (p.away) return 'Mis de côté'
    const state = view.phase !== 'lobby' ? 'En jeu' : p.ready ? 'Prêt' : `${plural(progress[p.id] ?? 0, 'morceau', 'morceaux')} sur ${THEME_COUNT}`
    return connected.includes(p.id) ? state : `${state}, page fermée`
  }
  return (
    <section className="card panel" aria-label="Joueurs">
      <div className="line"><h2 className="fill">Joueurs</h2><button className="mini" onClick={close}>Fermer</button></div>
      {view.players.length === 0 && <p>Personne pour l'instant.</p>}
      <div className="people">
        {view.players.map(p => (
          <div key={p.id} className="line">
            <Avatar view={view} id={p.id} size={44} late={!connected.includes(p.id)} />
            <div className="fill"><b>{p.name}</b><br /><span className="small">{status(p)}</span></div>
            {view.phase === 'lobby'
              ? <SureButton className="mini" sure="Effacer sa liste ?" onSure={() => void act('remove', { player: p.id })}>Retirer</SureButton>
              : p.away
                ? <button className="mini" onClick={() => void act('back', { player: p.id })}>Faire revenir</button>
                : view.phase !== 'end' && <SureButton className="mini" sure="Jouer sans cette personne ?" onSure={() => void act('aside', { player: p.id })}>Mettre de côté</SureButton>}
          </div>
        ))}
      </div>
    </section>
  )
}

function Guide({ mode, close }: { mode: Mode; close: () => void }) {
  return (
    <section className="card panel guide" aria-label="Règles">
      <div className="line"><h2 className="fill">Les règles</h2><button className="mini" onClick={close}>Fermer</button></div>
      <div className="people">
        <Rules mode={mode} />
        <div className="host">
          <h2>Maître du jeu</h2>
          <ul>
            <li>La partie avance seule : {ROUND_TIME / 1000} s d'écoute, puis {REVEAL_TIME / 1000} s de révélation.</li>
            {mode === 'timer' && <li>La révélation arrive plus tôt si tout le monde a répondu.</li>}
            <li><b>Espace</b> met en pause ou reprend. <b>Flèche droite</b> passe à la suite.</li>
            <li><b>Passer ce morceau</b> ne donne aucun point.</li>
            <li>Quelqu'un s'en va ? Ouvre <b>Joueurs</b>, puis <b>Mettre de côté</b>.</li>
            <li>Tu joues aussi, avec ton téléphone.</li>
          </ul>
        </div>
      </div>
    </section>
  )
}

function SeatRequests({ view, act }: { view: View; act: Act }) {
  const id = view.tv!.seatRequests[0]
  if (!id) return null
  const answer = (accept: boolean) => void act('seat', { player: id, accept })
  return (
    <section className="card ask" role="alertdialog" aria-label="Demande de reprise de place">
      <div className="line"><Avatar view={view} id={id} size={64} /><p className="big fill">{nameOf(view.players, id)} veut reprendre sa place sur un autre téléphone</p></div>
      <div className="line"><button className="go fill" onClick={() => answer(true)}>Accepter</button><button className="plain fill" onClick={() => answer(false)}>Refuser</button></div>
    </section>
  )
}
