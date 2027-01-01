import { useCallback, useEffect, useState } from 'react'
import { call, gamePath } from '../api'
import type { Recap as RecapData } from '../types'
import { Cover, PlaylistLinks, PlaylistMaker, Problem, Rank } from '../ui'
import { nameOf, namesOf, plural, winner } from '../rules'
import { titleOf } from './Host'

export function Recap({ code }: { code: string }) {
  const [recap, setRecap] = useState<RecapData>()
  const [error, setError] = useState('')
  const load = useCallback(() => {
    void call<RecapData>('GET', `${gamePath(code)}/recap`).then(res => {
      if (res.ok) setRecap(res.data)
      else if (res.status === 401) location.assign('/hote')
      else setError(res.error)
    })
  }, [code])
  useEffect(load, [load])
  const typed = recap?.rounds.filter(r => r.typed).length ?? 0
  return (
    <main className="desk">
      <a className="quiet left" href="/hote">Mes soirées</a>
      <Problem text={error} />
      {recap && (
        <>
          <h1>{titleOf(recap)}</h1>
          {recap.rounds.length === 0
            ? <p>Le bilan apparaît quand la partie est terminée.</p>
            : (
              <>
                <p className="lead">{winner(recap.players)}</p>
                <div className="card"><Rank view={recap} /></div>
                {(recap.playlistsLeft || recap.playlists.length > 0) && (
                  <section className="card">
                    <h2>Les playlists Spotify</h2>
                    <PlaylistLinks playlists={recap.playlists} />
                    {recap.playlistsLeft && <PlaylistMaker code={code} some={recap.playlists.length > 0} login="/api/spotify/login" onDone={load} />}
                    <p className="small">Une par thème, dans ton compte Spotify, avec les titres joués. Les joueurs reçoivent les liens à la fin de la partie.{typed > 0 && ` Sans ${plural(typed, 'titre écrit', 'titres écrits')} à la main.`}</p>
                  </section>
                )}
                <h2>Les morceaux joués</h2>
                {recap.rounds.map((r, i) => (
                  <section key={i} className="card played">
                    <Cover url={r.track.cover} size={72} />
                    <div className="fill">
                      <p className="small">{r.theme}</p>
                      <b>{r.track.title}</b>, {r.track.artist}
                      <p>{r.culprits.length > 1 ? 'Coupables' : 'Coupable'} : <b>{namesOf(recap.players, r.culprits)}</b>, trouvé par {r.found} sur {r.voters}</p>
                    </div>
                  </section>
                ))}
              </>
            )}
          {recap.shots.length > 0 && (
            <>
              <div className="line wrap">
                <h2 className="fill">{plural(recap.shots.length, 'photo')} de la soirée</h2>
                <a className="btn go" href={`${gamePath(code)}/shots.zip`} download>Tout télécharger</a>
              </div>
              <div className="album">
                {recap.shots.map((s, i) => {
                  const url = `${gamePath(code)}/photos/${s.name}`
                  const by = nameOf(recap.players, s.by)
                  return (
                    <figure key={s.name}>
                      <a href={url} target="_blank" rel="noreferrer"><img src={url} alt={`Photo ${i + 1}, prise par ${by}`} loading="lazy" /></a>
                      <figcaption><span className="fill">{by}</span><a href={url} download={`photo-${i + 1}.jpg`}>Télécharger</a></figcaption>
                    </figure>
                  )
                })}
              </div>
              <p className="small">Les photos disparaissent au bout d'un an, ou quand tu supprimes la soirée.</p>
            </>
          )}
        </>
      )}
    </main>
  )
}
