import { useCallback, useEffect, useRef, useState } from 'react'
import { call, gamePath } from './api'
import { ROUND_TIME } from './rules'
import type { Clock, HostInfo, View } from './types'

const TICK = 200
const BANNER_DELAY = 4000
const RETRY_DELAY = 2000
const NOT_FOUND = 404
const UNAUTHORIZED = 401

export type Link = 'ok' | 'lost' | 'gone' | 'denied'

/** Follows a session. The stream reconnects by itself; lost is reported only when it lasts. */
export function useGame(code: string, as: 'tv' | 'phone') {
  const [view, setView] = useState<View>()
  const [link, setLink] = useState<Link>('ok')
  const [attempt, setAttempt] = useState(0)
  // Kept across attempts, or quick failures would postpone the banner forever.
  const banner = useRef<ReturnType<typeof setTimeout>>(undefined)
  const reconnect = useCallback(() => setAttempt(n => n + 1), [])

  useEffect(() => () => clearTimeout(banner.current), [])

  useEffect(() => {
    let stopped = false
    const calm = () => { clearTimeout(banner.current); banner.current = undefined }
    let retry: ReturnType<typeof setTimeout> | undefined
    const source = new EventSource(`${gamePath(code)}/events?as=${as}`)
    source.onmessage = e => {
      calm()
      setLink('ok')
      setView(JSON.parse(e.data))
    }
    source.addEventListener('gone', () => {
      source.close()
      calm()
      setLink('gone')
    })
    source.onerror = async () => {
      banner.current ??= setTimeout(() => setLink('lost'), BANNER_DELAY)
      if (source.readyState !== EventSource.CLOSED) return
      // The browser gave up: find out whether the session or the sign-in is gone.
      const check = await call<HostInfo | undefined>('GET', as === 'tv' ? '/api/host' : gamePath(code))
      if (stopped) return
      const foreign = check.ok && check.data && !check.data.sessions.some(s => s.code === code)
      if (foreign || (!check.ok && check.status === NOT_FOUND)) { calm(); setLink('gone'); return }
      if (!check.ok && check.status === UNAUTHORIZED) { calm(); setLink('denied'); return }
      retry = setTimeout(reconnect, RETRY_DELAY)
    }
    return () => {
      stopped = true
      source.close()
      clearTimeout(retry)
    }
  }, [code, as, attempt, reconnect])

  // A phone coming back from sleep may hold a dead stream without knowing it.
  useEffect(() => {
    const wake = () => { if (!document.hidden) reconnect() }
    document.addEventListener('visibilitychange', wake)
    return () => document.removeEventListener('visibilitychange', wake)
  }, [reconnect])

  return { view, link, reconnect }
}

/** The listening time left, counted from the last view received: no clock is compared with the server's. */
export function useTimeLeft(clock?: Clock) {
  const [left, setLeft] = useState(ROUND_TIME)
  useEffect(() => {
    if (!clock) return
    const from = performance.now()
    const tick = () => setLeft(Math.max(0, ROUND_TIME - clock.spent - (clock.running ? performance.now() - from : 0)))
    tick()
    if (!clock.running) return
    const timer = setInterval(tick, TICK)
    return () => clearInterval(timer)
  }, [clock])
  return left
}
