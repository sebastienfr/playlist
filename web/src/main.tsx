import '@fontsource/outfit/latin-400.css'
import '@fontsource/outfit/latin-600.css'
import '@fontsource/outfit/latin-700.css'
import '@fontsource/shrikhand/latin-400.css'
import './style.css'
import { createRoot } from 'react-dom/client'
import { Home } from './pages/Home'
import { Host } from './pages/Host'
import { Phone } from './pages/Phone'
import { Recap } from './pages/Recap'
import { Tv } from './pages/Tv'

function App() {
  const [, page, code] = location.pathname.split('/')
  const upper = decodeURIComponent(code ?? '').toUpperCase()
  if (page === 'hote') return <Host />
  if (page === 'j' && upper) return <Phone code={upper} />
  if (page === 'ecran' && upper) return <Tv code={upper} />
  if (page === 'bilan' && upper) return <Recap code={upper} />
  return <Home />
}

createRoot(document.getElementById('root')!).render(<App />)
