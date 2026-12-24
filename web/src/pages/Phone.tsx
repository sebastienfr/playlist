import { useEffect, useRef, useState } from 'react'
import { call, gamePath } from '../api'
import { Avatar, Disc, Tick } from '../drawings'
import { useGame } from '../live'
import { base64, squarePhoto } from '../photo'
import { nameOf, namesOf, outcome, plural, tally, verdict, voteCount, winner } from '../rules'
import type { Me, Track, View } from '../types'
import { Offline, Podium, Problem, Rank, useAction } from '../ui'

const BAD_PHOTO = 'Photo illisible, reprends-la.'
const MAX_NAME = 16
const LINK = /spotify\.(com|link|app\.link)|^spotify:/

interface ScreenProps { view: View; reconnect: () => void }
interface SeatProps extends ScreenProps { me: Me }

export function Phone({ code }: { code: string }) {
  const { view, link, reconnect } = useGame(code, 'phone')
  if (link === 'gone') return <Message title="Session introuvable" text="Vérifie le code affiché sur la télé."><a className="btn go" href="/">Taper un code</a></Message>
  if (!view) return <><Message title="Délit de playlist" text="Connexion…" /><Offline link={link} /></>
  return (
    <div className={view.phase === 'reveal' && view.me ? 'page sun' : 'page'}>
      <Screen view={view} reconnect={reconnect} />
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
    case 'end': return (
      <main className="phone">
        <h1>{winner(view.players)}</h1>
        <p>Après {plural(view.rounds, 'titre')}</p>
        <Podium view={view} />
        {view.players.length > 3 && <div className="card under"><Rank view={view} from={3} /></div>}
      </main>
    )
  }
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

/** The camera and the phone's photos need one input each: `capture` skips the choice. */
function PhotoChoice({ preview, onPhoto, onError, small }: { preview?: React.ReactNode; onPhoto: (photo: Blob) => void; onError: (text: string) => void; small?: boolean }) {
  const take = async (file?: File) => {
    if (!file) return
    try { onPhoto(await squarePhoto(file)) } catch { onError(BAD_PHOTO) }
  }
  return (
    <div className={small ? 'photo small' : 'photo'}>
      <div className="snap">{preview ?? <b>Ta photo</b>}</div>
      <div className="ways">
        {(['Prendre une photo', 'Choisir une photo'] as const).map((label, i) => (
          <label key={label} className="btn">{label}
            <input type="file" accept="image/*" capture={i === 0 ? 'user' : undefined}
              onChange={e => { void take(e.target.files?.[0]); e.target.value = '' }} />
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
      <h1 className="title">Délit de playlist</h1>
      <p className="lead">Qui a osé mettre ce morceau ?</p>
      <form className="card" onSubmit={e => { e.preventDefault(); void join(true) }}>
        <PhotoChoice preview={photo && <img src={photo.url} alt="Ta photo" />} onError={setError}
          onPhoto={blob => { setError(''); setPhoto({ blob, url: URL.createObjectURL(blob) }) }} />
        <label>Ton prénom
          <input value={name} maxLength={MAX_NAME} autoComplete="off" onChange={e => setName(e.target.value)} />
        </label>
        <Problem text={error} />
        <button className="go" disabled={busy}>Rejoindre</button>
        <button type="button" className="quiet" disabled={busy} onClick={() => void join(false)}>Continuer sans photo</button>
      </form>
      <p className="small">Les photos disparaissent au bout d'un an.</p>
      <Recover view={view} reconnect={reconnect} />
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

function Me({ view, me }: SeatProps) {
  const { error, setError, run } = useAction()
  return (
    <>
      <b>{nameOf(view.players, me.id)}</b>
      <PhotoChoice small preview={<Avatar view={view} id={me.id} size={64} />} onError={setError}
        onPhoto={blob => void run(() => call('PUT', `${gamePath(view.code)}/photo`, blob))} />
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
      <h1>Ta liste secrète</h1>
      <Me {...props} />
      <p>{plural(done, 'morceau', 'morceaux')} sur {view.themes.length}</p>
      <div className="prog" aria-hidden="true">{view.themes.map((t, i) => <i key={t} className={i < done ? 'on' : ''} />)}</div>
      {view.themes.map(theme => {
        const track = pickOf(theme)
        if (theme === open) return <Chooser key={theme} view={view} theme={theme} current={track} onChosen={() => chosen(theme)} />
        return (
          <button key={theme} className={track ? 'item' : 'item todo'} onClick={() => setOpen(theme)}>
            {track && <Tick />}
            <span>{track ? <><small>{theme}</small>{track.title}, {track.artist}</> : theme}</span>
          </button>
        )
      })}
      <Problem text={error} />
      {done === view.themes.length && (
        <button className="go push" disabled={busy} onClick={() => void run(() => call('POST', `${gamePath(view.code)}/submit`))}>Envoyer ma liste</button>
      )}
    </main>
  )
}

function Chooser({ view, theme, current, onChosen }: { view: View; theme: string; current?: Track; onChosen: () => void }) {
  const [text, setText] = useState('')
  const [found, setFound] = useState<Track[]>()
  const { error, busy, run } = useAction()
  const card = useRef<HTMLElement>(null)
  useEffect(() => { card.current?.scrollIntoView({ block: 'nearest' }) }, [])
  const pick = async (track: string) => {
    if (await run(() => call('PUT', `${gamePath(view.code)}/pick`, { theme, track }))) onChosen()
  }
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
      <form className="search" onSubmit={e => { e.preventDefault(); void search() }}>
        <label>Titre, artiste ou lien Spotify
          <input value={text} type="search" enterKeyHint="search" autoComplete="off" maxLength={200} onChange={e => setText(e.target.value)} />
        </label>
        <button className="go" disabled={busy || !text.trim()}>{busy ? 'Un instant…' : LINK.test(text.trim()) ? 'Valider ce lien' : 'Chercher'}</button>
      </form>
      <Problem text={error} />
      {found && !found.length && <p>Aucun résultat. Essaie avec le nom de l'artiste.</p>}
      {found?.map(t => (
        <button key={t.id} className="track" disabled={busy} onClick={() => void pick(t.id)}>
          <img src={t.cover} alt="" width="52" height="52" />
          <span><b>{t.title}</b><br />{t.artist}</span>
        </button>
      ))}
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
      <h1 className="title">Liste envoyée</h1>
      <Me {...props} />
      <p>{plural(ready, 'prêt')} sur {view.players.length}. Garde tes choix secrets.</p>
      <Problem text={error} />
      <button disabled={busy} onClick={() => void run(() => call('POST', `${gamePath(view.code)}/reopen`))}>Modifier ma liste</button>
    </main>
  )
}

function Ballot({ view, me }: SeatProps) {
  const { error, run } = useAction()
  const round = view.round!
  const away = view.players.find(p => p.id === me.id)?.away
  const vote = (choice: string) => run(() => call('POST', `${gamePath(view.code)}/vote`, { round: round.index, choice }))
  return (
    <main className="phone">
      <p><b>Titre {round.index + 1} sur {round.total}</b></p>
      <h1 className="theme">{round.theme}</h1>
      <p className="lead"><b>{round.title}</b>, {round.artist}</p>
      <section className="vote">
        <h2>Qui est coupable ?</h2>
        {away
          ? <p>Tu as été mis de côté. Demande à l'hôte de te faire revenir dans la partie.</p>
          : (
            <>
              <div className="names">
                {round.choices.map(id => (
                  <button key={id} aria-pressed={me.vote === id} onClick={() => void vote(id)}>
                    <Avatar view={view} id={id} size={84} /><span>{nameOf(view.players, id)}</span>
                  </button>
                ))}
              </div>
              <Problem text={error} />
              <p className="small"><b>{voteCount(view)}</b> Si c'est ton titre, vote quand même : ça brouille les pistes et ça ne compte pas.</p>
            </>
          )}
      </section>
    </main>
  )
}

function Verdict({ view, me }: SeatProps) {
  const reveal = view.reveal!
  const round = view.round!
  const mine = verdict(view)
  const voters = reveal.votes.length
  return (
    <main className="phone">
      <p><b>{round.title}</b>, {round.artist}</p>
      <div className="faces">{reveal.culprits.map(id => <Avatar key={id} view={view} id={id} size={reveal.culprits.length > 1 ? 120 : 200} />)}</div>
      <h1 className="guilty">{namesOf(view.players, reveal.culprits)},<br />{reveal.culprits.length > 1 ? 'coupables' : 'coupable'} !</h1>
      <div className={mine.good ? 'verdict good' : 'verdict'}><b className="fill">{mine.label}</b><span>+{mine.points}</span></div>
      <div className="card tight">
        <b>{outcome(view.players, reveal)}</b>
        {tally(round.choices, reveal).filter(t => t.voters.length).map(t => (
          <div key={t.id} className={t.guilty ? 'line ok' : 'line'}>
            <Avatar view={view} id={t.id} size={34} />
            <span className="name">{nameOf(view.players, t.id)}</span>
            <div className="fill"><div className="bar" style={{ width: `${(t.voters.length / voters) * 100}%` }} /></div>
            <b>{t.voters.length}</b>
          </div>
        ))}
      </div>
      <p className="centre">Ton total : <b>{view.players.find(p => p.id === me.id)?.score}</b></p>
      <div className="card"><h2>Classement provisoire</h2><Rank view={view} /></div>
    </main>
  )
}
