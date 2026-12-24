const UNREACHABLE = 'Serveur injoignable. Vérifie ta connexion.'
const FAILED = 'Le serveur a eu un souci. Réessaie.'

export type Result<T> = { ok: true; data: T } | { ok: false; status: number; error: string; retryAfter?: number }

export async function call<T = undefined>(method: string, path: string, body?: unknown): Promise<Result<T>> {
  const raw = body instanceof Blob
  try {
    const res = await fetch(path, {
      method,
      body: raw ? body : body === undefined ? undefined : JSON.stringify(body),
      headers: body === undefined ? undefined : { 'Content-Type': raw ? body.type : 'application/json' },
    })
    const text = await res.text()
    const data = text ? JSON.parse(text) : undefined
    if (res.ok) return { ok: true, data }
    return { ok: false, status: res.status, error: data?.error ?? FAILED, retryAfter: data?.retry_after_seconds }
  } catch {
    return { ok: false, status: 0, error: UNREACHABLE }
  }
}

export const gamePath = (code: string) => `/api/games/${encodeURIComponent(code)}`
