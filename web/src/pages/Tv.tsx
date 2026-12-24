import qrcode from 'qrcode-generator'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { call, gamePath } from '../api'
import { Avatar, COLOURS, Disc } from '../drawings'
import { useGame } from '../live'
import { useMusic } from '../music'
import { blocked, missing, nameOf, namesOf, nextStep, outcome, plural, ranking, sungLines, tally, voteCount, winner } from '../rules'
import type { HostInfo, Line, View } from '../types'
import { Offline, Podium, Problem, Rank, SureButton, useAction } from '../ui'
import { SPOTIFY_PROBLEMS } from './Host'

const STAGE = { width: 1280, height: 720 }
const BAR_DELAY = 3000
const THEME_COUNT = 6
const LENGTHS = [1, 2, 3, 4, 5, 6]
const MIN_PLAYERS = 3
const USUAL_PLAYERS = 10
const LONG_THEME = 40
const ROUND_TIME = 30_000
const REVEAL_TIME = 10_000
const RETRY_TIME = 3000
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

function Show({ view, spotify, link }: { view: View; spotify: boolean; link: ReturnType<typeof useGame>['link'] }) {
  const { error, setError, run } = useAction()
  const [panel, setPanel] = useState(false)
  const [spotifyProblem] = useState(() => SPOTIFY_PROBLEMS[new URLSearchParams(location.search).get('spotify') ?? ''] ?? '')
  const round = view.phase === 'round' ? view.round?.index : undefined
  const music = useMusic(view.code, spotify, view.round?.index, view.phase === 'round')
  // The evening runs by itself; the host may hold it, music included.
  const silent = music.state === 'off' || music.state === 'error'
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
      if (e.key === 'Escape') setPanel(false)
    }
    addEventListener('keydown', onKey)
    return () => removeEventListener('keydown', onKey)
  }, [next, toggle, view.round])

  const scene = {
    setup: () => <Setup view={view} act={act} error={error || spotifyProblem} />,
    lobby: () => <Lobby view={view} />,
    round: () => <Listening view={view} playing={music.playing} running={running} position={music.position} onTime={() => act('reveal', { round })} />,
    reveal: () => <Guilty view={view} running={!held} onTime={() => act('next', { round: view.round?.index })} />,
    end: () => <End view={view} />,
  }[view.phase]

  return (
    <Stage sun={view.phase === 'reveal'}>
      {scene()}
      {view.phase !== 'setup' && (
        <Bar pinned={panel || !!error || (view.phase === 'round' && !!(music.error || (music.state === 'off' && spotifyProblem))) || confirmed === moment}>
          {view.phase === 'lobby' && <><LobbyControls view={view} act={act} onStart={music.unlock} />{silent && <Music music={music} code={view.code} problem={spotifyProblem} />}</>}
          {view.phase === 'round' && (
            <>
              <Music music={music} code={view.code} problem={spotifyProblem} />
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
              <a className="btn" href={`/bilan/${view.code}`}>Voir le bilan</a>
            </>
          )}
          {(view.phase === 'round' || view.phase === 'reveal') && (
            <SureButton key={`finish ${view.phase} ${view.round?.index}`} sure="Aller au classement maintenant ?" onSure={() => void act('finish')}>Terminer la partie</SureButton>
          )}
          <button aria-expanded={panel} onClick={() => setPanel(!panel)}>Joueurs</button>
          <a className="btn" href="/hote">Mes soirées</a>
          <Problem text={error} />
        </Bar>
      )}
      {panel && <Players view={view} act={act} close={() => setPanel(false)} />}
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

function Setup({ view, act, error }: { view: View; act: Act; error: string }) {
  const [own, setOwn] = useState('')
  const { bank } = view.tv!
  // Quick clicks build on each other instead of on the last view received.
  const [draft, setDraft] = useState<{ themes: string[]; length: number }>()
  const latest = useRef(draft)
  const sending = useRef(Promise.resolve())
  const { themes, length } = draft ?? { themes: view.themes, length: view.tv!.length }
  const keep = (next: typeof draft) => { latest.current = next; setDraft(next) }
  const change = (edit: (now: { themes: string[]; length: number }) => { themes: string[]; length: number }, added?: string) => {
    const next = edit(latest.current ?? { themes: view.themes, length: view.tv!.length })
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
  return (
    <div className="col">
      <div className="line"><h1 className="fill">Prépare la soirée</h1><a className="btn mini" href="/hote">Mes soirées</a></div>
      <p className="big">{plural(themes.length, 'thème')} sur {THEME_COUNT}</p>
      <div className="chips">{bank.map(t => <button key={t} aria-pressed={themes.includes(t)} onClick={() => flip(t)}>{t}</button>)}</div>
      <form className="line own" onSubmit={e => { e.preventDefault(); add() }}>
        <input className="fill" value={own} maxLength={70} aria-label="Ton propre thème" placeholder="Ajoute ton propre thème" onChange={e => setOwn(e.target.value)} />
        <button className="sunny" disabled={!own.trim()}>Ajouter</button>
      </form>
      <Problem text={error} />
      <div className="line push">
        <div className="length" role="group" aria-label="Titres joués par personne">
          <p><b>Titres joués par personne</b></p>
          <div className="chips">
            {LENGTHS.map(n => <button key={n} aria-pressed={n === length} onClick={() => change(now => ({ ...now, length: n }))}>{n}</button>)}
          </div>
          <p className="small">Environ {plural(length * crowd, 'titre')} à {crowd} joueurs</p>
        </div>
        <span className="fill" />
        <button className="go large" disabled={themes.length !== THEME_COUNT} onClick={() => void open()}>Ouvrir le salon</button>
      </div>
    </div>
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

function Lobby({ view }: { view: View }) {
  const ready = view.players.filter(p => p.ready).length
  const { progress } = view.tv!
  return (
    <>
      <div className="col">
        <h1>Délit de playlist</h1>
        <p className="big">Scanne pour rejoindre, ou tape le code</p>
        <div className="line join">
          <QrCode text={view.joinUrl!} />
          <div><b className="bigcode">{view.code}</b><p className="address">{new URL(view.joinUrl!).host}</p></div>
        </div>
        <p className="themes"><b>Les {THEME_COUNT} thèmes de la soirée</b></p>
        <div className="chips">{view.themes.map(t => <span key={t}>{t}</span>)}</div>
      </div>
      <div className="card wallcard">
        <h2>{view.players.length ? `${plural(ready, 'liste prête', 'listes prêtes')} sur ${view.players.length}` : 'On attend les joueurs'}</h2>
        <div className="wall">
          {view.players.map(p => (
            <div key={p.id}><Avatar view={view} id={p.id} size={96} late={!p.ready} /><b>{p.name}</b><span>{p.ready ? 'Prêt' : `${progress[p.id]} sur ${THEME_COUNT}`}</span></div>
          ))}
        </div>
      </div>
    </>
  )
}

function LobbyControls({ view, act, onStart }: { view: View; act: Act; onStart: () => void }) {
  const reason = blocked(view)
  return (
    <>
      <button className="go" disabled={!!reason} onClick={() => { onStart(); void act('start') }}>Lancer la partie</button>
      {reason && <span>{reason}</span>}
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

/** Moves on when the time is up, or starts over while there is nothing to move on with. */
function Countdown({ time, running, ready, onTime }: { time: number; running: boolean; ready: boolean; onTime: () => Promise<boolean> }) {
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
  const seconds = Math.ceil(left / 1000)
  return <b className={seconds <= LAST_SECONDS ? 'clock last' : 'clock'} role="timer" aria-label={plural(seconds, 'seconde')}>{seconds}</b>
}

type Position = () => Promise<number | undefined>

/** Follows the player. Without lyrics or without a player, it leaves its place empty. */
function Lyrics({ code, position }: { code: string; position: Position }) {
  const [lines, setLines] = useState<Line[]>([])
  const [sung, setSung] = useState({ now: '', next: '' })
  useEffect(() => { void call<Line[]>('GET', `${gamePath(code)}/lyrics`).then(res => { if (res.ok) setLines(res.data) }) }, [code])
  useEffect(() => {
    if (!lines.length) return
    let stopped = false
    const timer = setInterval(async () => {
      const at = await position()
      if (stopped || at === undefined) return
      const next = sungLines(lines, at + LYRICS_LEAD)
      setSung(was => (was.now === next.now && was.next === next.next ? was : next))
    }, TICK)
    return () => { stopped = true; clearInterval(timer) }
  }, [lines, position])
  return <div className="lyrics">{sung.now && <p className="now">{sung.now}</p>}{sung.next && <p>{sung.next}</p>}</div>
}

function Listening({ view, playing, running, position, onTime }: { view: View; playing: boolean; running: boolean; position: Position; onTime: () => Promise<boolean> }) {
  const round = view.round!
  const late = missing(view)
  return (
    <>
      <Disc spin={playing} colour={COLOURS[round.index % COLOURS.length]} cover={view.tv!.cover} />
      <div className="col beside">
        <div className="line"><p className="big fill">Titre {round.index + 1} sur {round.total}</p><Countdown key={round.index} time={ROUND_TIME} running={running} ready={round.voted.length > 0} onTime={onTime} /></div>
        <h1 className={round.theme.length > LONG_THEME ? '' : 'large'}>{round.theme}</h1>
        <p className="song"><b>{round.title}</b><br />{round.artist}</p>
        <Lyrics key={round.index} code={view.code} position={position} />
        <p className="big push">{voteCount(view)}</p>
        <div className="line voters">{view.players.filter(p => !p.away).map(p => <Avatar key={p.id} view={view} id={p.id} size={44} late={late.includes(p)} />)}</div>
      </div>
    </>
  )
}

function Guilty({ view, running, onTime }: { view: View; running: boolean; onTime: () => Promise<boolean> }) {
  const reveal = view.reveal!
  const round = view.round!
  const several = reveal.culprits.length > 1
  return (
    <>
      <div className="col culprit">
        <div className="faces">{reveal.culprits.map(id => <Avatar key={id} view={view} id={id} size={several ? 150 : 230} />)}</div>
        <h1>{namesOf(view.players, reveal.culprits)},<br />{several ? 'coupables' : 'coupable'} !</h1>
        <p className="big">{outcome(view.players, reveal)}</p>
        <p><b>{round.title}</b>, {round.artist}</p>
      </div>
      <div className="card col wide ballots">
        <div className="line"><h2 className="fill">{namesOf(view.players, reveal.culprits)}, {several ? 'expliquez-vous' : 'explique-toi'} !</h2><Countdown key={round.index} time={REVEAL_TIME} running={running} ready onTime={onTime} /></div>
        <div className="votes">
          {tally(round.choices, reveal).map(t => (
            <div key={t.id} className={t.guilty ? 'line ok' : 'line'}>
              <Avatar view={view} id={t.id} size={58} />
              <b className="name">{nameOf(view.players, t.id)}</b>
              <div className="fill">{t.voters.length
                ? <div className="pill">{t.voters.map(v => <Avatar key={v} view={view} id={v} size={t.voters.length > 8 ? 26 : 42} />)}</div>
                : 'Aucun vote'}</div>
              <b className="count">{t.voters.length}</b>
            </div>
          ))}
        </div>
      </div>
      <ol className="scores" aria-label="Classement provisoire">
        {ranking(view.players).map(p => (
          <li key={p.id}><Avatar view={view} id={p.id} size={44} /><span>{p.name}</span><b>{p.score}</b></li>
        ))}
      </ol>
    </>
  )
}

function End({ view }: { view: View }) {
  return (
    <>
      <div className="col"><h1>{winner(view.players)}</h1><p className="big">Après {plural(view.rounds, 'titre')}</p><div className="push"><Podium view={view} /></div></div>
      {view.players.length > 3 && <div className="card rest"><Rank view={view} from={3} /></div>}
    </>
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
