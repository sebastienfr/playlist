import { useEffect, useRef, useState } from 'react'
import { call, gamePath } from '../api'
import { Avatar, Disc, Lens, Loupe, Tick } from '../drawings'
import { useGame, useTimeLeft } from '../live'
import { base64, shoot, shootWhole, squarePhoto, wholePhoto } from '../photo'
import { nameOf, namesOf, outcome, place, plural, ROUND_TIME, speedPoints, verdict, voteCount, winner } from '../rules'
import type { Me, Phase, Track, View } from '../types'
import { Cover, Offline, PlaylistLinks, Podium, Problem, Rank, useAction, Rules } from '../ui'

const MAX_NAME = 16
const MAX_SONG = 100
const TOP = 3
const PAIRS = 6
const LINK = /spotify\.(com|link|app\.link)|^spotify:/

const PAGES: Partial<Record<Phase, string>> = { round: 'teal', reveal: 'sun' }

interface ScreenProps { view: View; reconnect: () => void }
interface SeatProps extends ScreenProps { me: Me }

export function Phone({ code }: { code: string }) {
  const { view, link, reconnect } = useGame(code, 'phone')
  if (link === 'gone') return <Message title="Session introuvable" text="Vérifie le code affiché sur la télé."><a className="btn go" href="/">Taper un code</a></Message>
  if (!view) return <><Message title="Délit de playlist" text="Connexion…" /><Offline link={link} /></>
  return (
    <div className={`page ${view.me ? (PAGES[view.phase] ?? '') : ''}`}>
      <Screen view={view} reconnect={reconnect} />
      {view.me && SHOOTING.includes(view.phase) && <Souvenir code={code} />}
      <Offline link={link} />
    </div>
  )
}

function Screen({ view, reconnect }: ScreenProps) {
  const { me, phase } = view
  // Each new screen starts at its top, as a new page would.
  useEffect(() => { scrollTo(0, 0) }, [phase, view.round?.index, me?.submitted])
  if (!me) {
    if (view.seatPending) return <Message title="Demande envoyée" text="Elle s'affiche sur la télé : l'hôte doit l'accepter." />
    if (phase === 'lobby') return <Join view={view} reconnect={reconnect} />
    if (phase === 'setup') return <Message title="Délit de playlist" text="Le salon n'est pas encore ouvert. Garde cette page, elle s'actualisera toute seule."><Recover view={view} reconnect={reconnect} /></Message>
    return <Message title="Délit de playlist" text="La partie a déjà commencé."><Recover view={view} reconnect={reconnect} /></Message>
  }
  const props = { view, me, reconnect }
  switch (phase) {
    case 'setup': return <Message title="Un instant" text="Les thèmes sont en train de changer. Tes morceaux sont gardés." />
    case 'lobby': return me.submitted ? <Sent {...props} /> : <List {...props} />
    case 'round': return <Ballot key={view.round?.index} {...props} />
    case 'reveal': return <Verdict {...props} />
    case 'end': return <Final {...props} />
  }
}

function Final({ view, me }: SeatProps) {
  const { players } = view
  const self = players.find(p => p.id === me.id)!
  const rank = place(players, self)
  const alone = players.filter(p => place(players, p) === 1).length === 1
  return (
    <main className="phone final">
      <Disc bare spin={false} colour="#5a2a45" />
      <p><b>Après {plural(view.rounds, 'titre')}</b></p>
      <h1>{rank === 1 && alone ? 'Tu as gagné !' : winner(players)}</h1>
      <Podium view={view} />
      <section className="ranks">
        <div className="self">
          <Avatar view={view} id={me.id} size={64} />
          <p className="fill"><b>{rank === 1 ? 'Tu finis en tête' : `Tu finis ${rank}e`}</b><br />sur {plural(players.length, 'joueur')}</p>
          <p className="total"><b>{self.score}</b><br />{(self.score ?? 0) > 1 ? 'points' : 'point'}</p>
        </div>
        {!!view.playlists?.length && <><h2>Les playlists de la soirée</h2><PlaylistLinks playlists={view.playlists} /></>}
        {players.length > TOP && <Rank view={view} from={TOP} size={42} self={me.id} />}
      </section>
    </main>
  )
}

function Help({ view, open }: { view: View; open?: boolean }) {
  return <details className="help" open={open}><summary>Règles et points</summary><Rules mode={view.mode} /></details>
}

function Message({ title, text, children }: { title: string; text: string; children?: React.ReactNode }) {
  return (
    <main className="phone">
      <Disc />
      <h1 className="title">{title}</h1>
      <p className="lead">{text}</p>
      {children}
    </main>
  )
}

/** Android may close the browser while its camera app is open, and the picture is lost: the page films by itself there. */
const FILMS = /Android/.test(navigator.userAgent) && !!navigator.mediaDevices
const NO_CAMERA = 'Caméra indisponible. Autorise-la dans le navigateur, ou choisis une photo.'

/** Films into the video element as long as the component shows it. */
function useCamera(constraints: MediaTrackConstraints, onFail: () => void) {
  const video = useRef<HTMLVideoElement>(null)
  const { facingMode } = constraints
  useEffect(() => {
    let closed = false, stream: MediaStream | undefined
    const stop = () => stream?.getTracks().forEach(t => t.stop())
    navigator.mediaDevices.getUserMedia({ video: constraints }).then(s => {
      stream = s
      if (closed) stop()
      else video.current!.srcObject = s
    }).catch(() => { if (!closed) onFail() })
    return () => { closed = true; stop() }
  }, [facingMode])
  return video
}

const PORTRAIT = { facingMode: 'user', width: { ideal: 640 }, height: { ideal: 480 } }

function Camera({ onPhoto, onClose, onError }: { onPhoto: (photo: Blob) => void; onClose: () => void; onError: (text: string) => void }) {
  const [ready, setReady] = useState(false)
  const video = useCamera(PORTRAIT, () => { onError(NO_CAMERA); onClose() })
  const take = async () => {
    try { onPhoto(await shoot(video.current!)) } catch { onError(NO_CAMERA) }
    onClose()
  }
  return (
    <div className="photo">
      <div className="snap"><b>Un instant…</b><video ref={video} autoPlay playsInline muted onPlaying={() => setReady(true)} /></div>
      <div className="ways">
        <button type="button" className="go" disabled={!ready} onClick={() => void take()}>Prendre</button>
        <button type="button" className="btn" onClick={onClose}>Annuler</button>
      </div>
    </div>
  )
}

const SHOT_BLOCKED = 'Caméra indisponible. Autorise-la dans le navigateur.'
const NOTICE_TIME = 4000
const SHOOTING: Phase[] = ['round', 'reveal', 'end']

/** Takes pictures of the evening. It stays in place from one screen to the next, camera open. */
function Souvenir({ code }: { code: string }) {
  const [filming, setFilming] = useState(false)
  const [sent, setSent] = useState(false)
  const { error, setError, busy, run } = useAction()
  useEffect(() => {
    if (!sent && !error) return
    const timer = setTimeout(() => { setSent(false); setError('') }, NOTICE_TIME)
    return () => clearTimeout(timer)
  }, [sent, error])
  const send = async (picture: Promise<Blob>) => {
    setSent(false)
    const ok = await run(async () => {
      try { return await call('POST', `${gamePath(code)}/shots`, await picture) } catch (e) { return { ok: false, error: (e as Error).message } }
    })
    setSent(ok)
  }
  const label = <><Lens />{busy ? 'Envoi…' : 'Photo'}</>
  return (
    <>
      {FILMS
        ? <button className="souvenir" disabled={busy} onClick={() => setFilming(true)}>{label}</button>
        : (
          <label className="btn souvenir">{label}
            <input type="file" accept="image/*" capture="environment" disabled={busy} onClick={e => { e.currentTarget.value = '' }}
              onChange={e => { const file = e.target.files?.[0]; if (file) void send(wholePhoto(file)) }} />
          </label>
        )}
      {filming && <Viewfinder onPhoto={p => { setFilming(false); void send(p) }} onClose={() => setFilming(false)} onFail={() => { setFilming(false); setError(SHOT_BLOCKED) }} />}
      {(sent || error) && <p className="notice" role="status">{error || 'Photo envoyée, regarde la télé !'}</p>}
    </>
  )
}

function Viewfinder({ onPhoto, onClose, onFail }: { onPhoto: (photo: Promise<Blob>) => void; onClose: () => void; onFail: () => void }) {
  const [front, setFront] = useState(false)
  const [ready, setReady] = useState(false)
  const video = useCamera({ facingMode: front ? 'user' : 'environment', width: { ideal: 1600 }, height: { ideal: 1200 } }, onFail)
  return (
    <div className="viewfinder" role="dialog" aria-label="Prendre une photo">
      <video ref={video} className={front ? 'mirror' : ''} autoPlay playsInline muted onPlaying={() => setReady(true)} />
      <div className="line">
        <button onClick={onClose}>Annuler</button>
        <button className="sunny fill" disabled={!ready} onClick={() => onPhoto(shootWhole(video.current!))}>Prendre</button>
        <button onClick={() => { setReady(false); setFront(!front) }}>Retourner</button>
      </div>
    </div>
  )
}

/** The camera and the phone's photos need one input each: `capture` skips the choice. */
function PhotoChoice({ preview, onPhoto, onError, small }: { preview?: React.ReactNode; onPhoto: (photo: Blob) => void; onError: (text: string) => void; small?: boolean }) {
  const [reading, setReading] = useState(false)
  const [filming, setFilming] = useState(false)
  const take = async (file?: File) => {
    if (!file) return
    setReading(true)
    onError('')
    try { onPhoto(await squarePhoto(file)) } catch (e) { onError((e as Error).message) } finally { setReading(false) }
  }
  if (filming) return <Camera onPhoto={onPhoto} onError={onError} onClose={() => setFilming(false)} />
  return (
    <div className={small ? 'photo small' : 'photo'}>
      <div className="snap" aria-live="polite">{reading ? <b>Un instant…</b> : preview ?? <b>Ta photo</b>}</div>
      <div className="ways">
        {(['Prendre une photo', 'Choisir une photo'] as const).map((label, i) => i === 0 && FILMS
          ? <button key={label} type="button" className="btn" disabled={reading} onClick={() => { onError(''); setFilming(true) }}>{label}</button>
          : (
            <label key={label} className="btn">{label}
              <input type="file" accept="image/*" disabled={reading} capture={i === 0 ? 'user' : undefined}
                onClick={e => { e.currentTarget.value = '' }} onChange={e => void take(e.target.files?.[0])} />
            </label>
          ))}
      </div>
    </div>
  )
}

function Join({ view, reconnect }: ScreenProps) {
  const [name, setName] = useState('')
  const [photo, setPhoto] = useState<{ blob: Blob; url: string }>()
  const { error, setError, busy, run } = useAction()
  const join = async (withPhoto: boolean) => {
    if (withPhoto && !photo) { setError("Prends ou choisis d'abord une photo."); return }
    const body = { name, photo: withPhoto && photo ? await base64(photo.blob) : undefined }
    if (await run(() => call('POST', `${gamePath(view.code)}/join`, body))) reconnect()
  }
  return (
    <main className="phone">
      <Disc />
      <h1 className="title">Qui es-tu, suspect ?</h1>
      <div className="sheet">
        <form onSubmit={e => { e.preventDefault(); void join(true) }}>
          <PhotoChoice preview={photo && <img src={photo.url} alt="Ta photo" />} onError={setError}
            onPhoto={blob => { setError(''); setPhoto({ blob, url: URL.createObjectURL(blob) }) }} />
          <label>Ton prénom
            <input className="tall" value={name} maxLength={MAX_NAME} autoComplete="off" onChange={e => setName(e.target.value)} />
          </label>
          <Problem text={error} />
          <button className="go tall" disabled={busy}>Rejoindre</button>
          <button type="button" className="quiet" disabled={busy} onClick={() => void join(false)}>Continuer sans photo</button>
        </form>
        <Recover view={view} reconnect={reconnect} />
        <p className="small centre">Les photos disparaissent au bout d'un an.</p>
      </div>
    </main>
  )
}

function Recover({ view, reconnect }: ScreenProps) {
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const { error, busy, run } = useAction()
  if (!view.players.length) return null
  if (!open) return <button className="quiet" onClick={() => setOpen(true)}>J'ai déjà rejoint, avec un autre téléphone</button>
  const ask = async () => { if (await run(() => call('POST', `${gamePath(view.code)}/seat`, { name }))) reconnect() }
  return (
    <form className="card" onSubmit={e => { e.preventDefault(); void ask() }}>
      <h2>Reprendre ma place</h2>
      <label>Le prénom que tu avais donné
        <input value={name} maxLength={MAX_NAME} autoComplete="off" onChange={e => setName(e.target.value)} />
      </label>
      <Problem text={error} />
      <button className="go" disabled={busy || !name.trim()}>Demander à l'hôte</button>
    </form>
  )
}

function Me({ view, me, title }: SeatProps & { title: string }) {
  const [open, setOpen] = useState(false)
  const { error, setError, run } = useAction()
  const send = async (blob: Blob) => { if (await run(() => call('PUT', `${gamePath(view.code)}/photo`, blob))) setOpen(false) }
  return (
    <>
      <div className="line">
        <h1 className="fill">{title}</h1>
        <button className="face" aria-label="Changer ma photo" aria-expanded={open} onClick={() => setOpen(!open)}><Avatar view={view} id={me.id} size={56} /></button>
      </div>
      {open && <div className="card tight"><b>{nameOf(view.players, me.id)}</b><PhotoChoice small preview={<Avatar view={view} id={me.id} size={64} />} onError={setError} onPhoto={blob => void send(blob)} /></div>}
      <Problem text={error} />
    </>
  )
}

function List(props: SeatProps) {
  const { view, me } = props
  const pickOf = (theme: string) => me.picks.find(p => p.theme === theme)?.track
  const [open, setOpen] = useState(() => view.themes.find(t => !pickOf(t)) ?? '')
  const { error, busy, run } = useAction()
  const done = view.themes.filter(pickOf).length
  const chosen = (theme: string) => 
    setOpen(now => (now === theme ? (view.themes.find(t => t !== theme && !pickOf(t)) ?? '') : now))
  return (
    <main className="phone">
      <Me {...props} title="Ta liste secrète" />
      <p><b>{done === view.themes.length ? 'Tout est prêt.' : `Encore ${plural(view.themes.length - done, 'titre')}.`}</b> Personne ne voit tes choix.</p>
      <div className="prog" aria-hidden="true">{view.themes.map((t, i) => <i key={t} className={i < done ? 'on' : ''} />)}</div>
      {done === view.themes.length && (
        <button className="go tall" disabled={busy} onClick={() => void run(() => call('POST', `${gamePath(view.code)}/submit`))}>Envoyer ma liste</button>
      )}
      <Problem text={error} />
      {open && <Chooser key={open} view={view} theme={open} current={pickOf(open)} onChosen={() => chosen(open)} />}
      {view.themes.filter(t => t !== open && !pickOf(t)).map(t => <button key={t} className="item todo" onClick={() => setOpen(t)}>{t}</button>)}
      {view.themes.filter(t => t !== open && pickOf(t)).map(t => {
        const track = pickOf(t)!
        return (
          <button key={t} className="item" onClick={() => setOpen(t)}>
            <Cover url={track.cover} size={54} />
            <span className="fill"><small>{t}</small>{track.title}, {track.artist}</span>
            <Tick />
          </button>
        )
      })}
      <Help view={view} />
    </main>
  )
}

function Chooser({ view, theme, current, onChosen }: { view: View; theme: string; current?: Track; onChosen: () => void }) {
  const [text, setText] = useState('')
  const [found, setFound] = useState<Track[]>()
  const { error, setError, busy, run } = useAction()
  const card = useRef<HTMLElement>(null)
  useEffect(() => { card.current?.scrollIntoView({ block: 'nearest' }) }, [])
  // The song a player writes by hand, when Spotify does not find it or does not answer.
  const [own, setOwn] = useState<{ title: string; artist: string }>()
  const send = async (song: { track: string } | { title: string; artist: string }) => {
    if (await run(() => call('PUT', `${gamePath(view.code)}/pick`, { theme, ...song }))) onChosen()
  }
  const pick = (track: string) => send({ track })
  const search = async () => {
    if (LINK.test(text.trim())) return pick(text)
    await run(async () => {
      const res = await call<Track[]>('GET', `${gamePath(view.code)}/search?q=${encodeURIComponent(text)}`)
      if (res.ok) setFound(res.data)
      return res
    })
  }
  return (
    <section className="card sunny" ref={card}>
      <h2>{theme}</h2>
      {current && <p>Ton choix : <b>{current.title}, {current.artist}</b></p>}
      {own ? (
        <form className="search" onSubmit={e => { e.preventDefault(); void send(own) }}>
          <label>Titre
            <input value={own.title} autoComplete="off" maxLength={MAX_SONG} onChange={e => setOwn({ ...own, title: e.target.value })} />
          </label>
          <label>Artiste
            <input value={own.artist} autoComplete="off" maxLength={MAX_SONG} onChange={e => setOwn({ ...own, artist: e.target.value })} />
          </label>
          <p className="small">La télé affichera ce titre, mais ne jouera pas la musique.</p>
          <Problem text={error} />
          <button className="go" disabled={busy || !own.title.trim() || !own.artist.trim()}>Valider ce titre</button>
          <button type="button" className="quiet" onClick={() => { setError(''); setOwn(undefined) }}>Chercher sur Spotify</button>
        </form>
      ) : (
        <>
          <form className="search" onSubmit={e => { e.preventDefault(); void search() }}>
            <label htmlFor="search">Titre, artiste ou lien Spotify</label>
            <div className="line">
              <input id="search" className="fill" value={text} type="search" enterKeyHint="search" autoComplete="off" maxLength={200} onChange={e => setText(e.target.value)} />
              <button className="go icon" aria-label={LINK.test(text.trim()) ? 'Valider ce lien' : 'Chercher'} disabled={busy || !text.trim()}><Loupe /></button>
            </div>
          </form>
          <Problem text={error} />
          {found && !found.length && <p>Aucun résultat. Essaie avec le nom de l'artiste.</p>}
          {found?.map(t => (
            <button key={t.id} className="track" disabled={busy} onClick={() => void pick(t.id)}>
              <Cover url={t.cover} size={52} />
              <span><b>{t.title}</b><br />{t.artist}</span>
            </button>
          ))}
          <button className={error ? '' : 'quiet'} onClick={() => { setError(''); setOwn({ title: LINK.test(text) ? '' : text.trim(), artist: '' }) }}>Écrire le titre moi-même</button>
        </>
      )}
    </section>
  )
}

function Sent(props: SeatProps) {
  const { view } = props
  const { error, busy, run } = useAction()
  const ready = view.players.filter(p => p.ready).length
  return (
    <main className="phone">
      <Disc />
      <div className="title"><Me {...props} title="Liste envoyée" /></div>
      <p>{plural(ready, 'prêt')} sur {view.players.length}. Garde tes choix secrets.</p>
      <Problem text={error} />
      <button disabled={busy} onClick={() => void run(() => call('POST', `${gamePath(view.code)}/reopen`))}>Modifier ma liste</button>
      <Help view={view} open />
    </main>
  )
}

function Ballot({ view, me }: SeatProps) {
  const { error, busy, run } = useAction()
  const round = view.round!
  const away = view.players.find(p => p.id === me.id)?.away
  const { clock } = view
  const left = useTimeLeft(clock)
  const accused = me.vote && nameOf(view.players, me.vote)
  const closed = !!clock && (busy || !!me.vote || !clock.running)
  const vote = (choice: string) => run(() => call('POST', `${gamePath(view.code)}/vote`, { round: round.index, choice }))
  return (
    <main className="phone ballotbox">
      <header>
        <b>Titre {round.index + 1} sur {round.total}</b>
        <h1 className="framed">{round.theme}</h1>
        <p className="song"><b>{round.title}</b><span>{round.artist}</span></p>
      </header>
      <div className="line"><h2 className="fill">Qui est <span className="together">coupable ?</span></h2>{clock && <span className="stake" role="timer"><b>{plural(speedPoints(ROUND_TIME - left), 'point')}</b>{Math.ceil(left / 1000)} s</span>}</div>
      {away
        ? <p>Tu as été mis de côté. Demande à l'hôte de te faire revenir dans la partie.</p>
        : (
          <>
            <div className={round.choices.length > PAIRS ? 'names many' : 'names'}>
              {round.choices.map(id => (
                <button key={id} aria-pressed={me.vote === id} disabled={closed} onClick={() => void vote(id)}>
                  <Avatar view={view} id={id} size={round.choices.length > PAIRS ? 60 : 80} /><span>{nameOf(view.players, id)}</span>
                </button>
              ))}
            </div>
            <Problem text={error} />
            <p className="push" role="status">
              <b>{clock
                ? accused ? `Tu accuses ${accused}. Si c'est juste : ${plural(me.stake ?? 0, 'point')}.`
                  : clock.running ? 'Une seule réponse, définitive.'
                    : clock.spent ? 'En pause' : 'Prépare-toi, le chrono va partir…'
                : accused ? `Tu accuses ${accused}. Tu peux encore changer.` : voteCount(view)}</b><br />
              {clock && accused ? voteCount(view) : "C'est ton titre ? Vote quand même, ça brouille les pistes."}
            </p>
          </>
        )}
      <Help view={view} />
    </main>
  )
}

function Verdict({ view, me }: SeatProps) {
  const [all, setAll] = useState(false)
  const reveal = view.reveal!
  const round = view.round!
  const mine = verdict(view)
  const several = reveal.culprits.length > 1
  const accused = reveal.votes.find(v => v.voter === me.id)?.choice
  const self = view.players.find(p => p.id === me.id)!
  const rank = place(view.players, self)
  return (
    <main className="phone verdictpage">
      <p className="song"><b>{round.title}</b><span>{round.artist}</span></p>
      <div className="faces">{reveal.culprits.map(id => <Avatar key={id} view={view} id={id} size={several ? 120 : 160} />)}</div>
      <h1 className="guilty">{namesOf(view.players, reveal.culprits)}, {several ? 'coupables' : 'coupable'} !</h1>
      <p>{outcome(view.players, reveal)}</p>
      <div className={mine.good ? 'verdict good' : 'verdict'}>
        <p className="fill"><b>{mine.label}</b>{accused && !reveal.culprits.includes(me.id) && <small>Tu avais accusé {nameOf(view.players, accused)}</small>}</p>
        <span>+{mine.points}</span>
      </div>
      <section className="ranks">
        <h2>{rank === 1 ? 'Tu es en tête' : `Tu es ${rank}e`}, avec {plural(self.score ?? 0, 'point')}</h2>
        <Rank view={view} to={all ? undefined : TOP} size={40} self={me.id} />
        {view.players.length > TOP && <button className="quiet" onClick={() => setAll(!all)}>{all ? 'Voir seulement la tête' : 'Voir tout le classement'}</button>}
      </section>
    </main>
  )
}
