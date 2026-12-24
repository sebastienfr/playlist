import { useState } from 'react'
import { call, gamePath } from '../api'
import { Disc } from '../drawings'
import { Problem, useAction } from '../ui'

const CODE_LENGTH = 6

export function Home() {
  const [code, setCode] = useState('')
  const { error, busy, run } = useAction()
  const submit = async () => {
    if (await run(() => call('GET', gamePath(code)))) location.assign(`/j/${code}`)
  }
  return (
    <main className="phone">
      <Disc />
      <h1 className="title">Délit de playlist</h1>
      <p className="lead">Qui a osé mettre ce morceau ?</p>
      <form className="card" onSubmit={e => { e.preventDefault(); void submit() }}>
        <label>Le code affiché sur la télé
          <input className="code" value={code} maxLength={CODE_LENGTH} autoComplete="off" autoCapitalize="characters" spellCheck={false}
            onChange={e => setCode(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))} />
        </label>
        <Problem text={error} />
        <button className="go" disabled={busy || code.length !== CODE_LENGTH}>Rejoindre</button>
      </form>
      <a className="quiet push" href="/hote">Organiser une soirée</a>
    </main>
  )
}
