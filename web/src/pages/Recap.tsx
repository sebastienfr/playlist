import { useEffect, useState } from 'react'
import { call, gamePath } from '../api'
import type { Recap as RecapData } from '../types'
import { Problem, Rank } from '../ui'
import { namesOf, winner } from '../rules'
import { titleOf } from './Host'

export function Recap({ code }: { code: string }) {
  const [recap, setRecap] = useState<RecapData>()
  const [error, setError] = useState('')
  useEffect(() => {
    void call<RecapData>('GET', `${gamePath(code)}/recap`).then(res => {
      if (res.ok) setRecap(res.data)
      else if (res.status === 401) location.assign('/hote')
      else setError(res.error)
    })
  }, [code])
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
                <h2>Les morceaux joués</h2>
                {recap.rounds.map((r, i) => (
                  <section key={i} className="card played">
                    <img src={r.track.cover} alt="" width="72" height="72" />
                    <div className="fill">
                      <p className="small">{r.theme}</p>
                      <b>{r.track.title}</b>, {r.track.artist}
                      <p>{r.culprits.length > 1 ? 'Coupables' : 'Coupable'} : <b>{namesOf(recap.players, r.culprits)}</b>, trouvé par {r.found} sur {r.voters}</p>
                    </div>
                  </section>
                ))}
              </>
            )}
        </>
      )}
    </main>
  )
}
