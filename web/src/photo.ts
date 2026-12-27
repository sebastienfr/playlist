const SIDE = 480
const QUALITY = 0.82

const HEIC_BRANDS = ['heic', 'heix', 'hevc', 'hevx', 'heim', 'heis', 'mif1', 'msf1']
const UNREADABLE = "Photo illisible, essaie l'autre bouton ou une autre photo."
const HEIC = "Impossible de convertir cette photo HEIC. Réessaie, ou choisis-en une autre."

/** Phones may name a HEIC picture .jpg: only its first bytes tell. */
export const isHeic = (bytes: ArrayBuffer) => {
  const head = String.fromCharCode(...new Uint8Array(bytes.slice(4, 12)))
  return head.startsWith('ftyp') && HEIC_BRANDS.includes(head.slice(4))
}

/** The text ends with the cause, for a player to report it. */
export function photoProblem(bytes?: ArrayBuffer): string {
  if (!bytes) return `${UNREADABLE} (fichier inaccessible)`
  if (!bytes.byteLength) return `${UNREADABLE} (fichier vide)`
  return isHeic(bytes) ? HEIC : `${UNREADABLE} (${(bytes.byteLength / 1e6).toFixed(1).replace('.', ',')} Mo)`
}

function crop(image: CanvasImageSource, width: number, height: number): Promise<Blob> {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = SIDE
  const side = Math.min(width, height)
  canvas.getContext('2d')!.drawImage(image, (width - side) / 2, (height - side) / 2, side, side, 0, 0, SIDE, SIDE)
  return new Promise((resolve, reject) =>
    canvas.toBlob(blob => (blob ? resolve(blob) : reject(new Error('empty picture'))), 'image/jpeg', QUALITY))
}

/** The frame a camera shows. */
export const shoot = (video: HTMLVideoElement) => crop(video, video.videoWidth, video.videoHeight)

async function read(picture: Blob): Promise<Blob> {
  const url = URL.createObjectURL(picture)
  try {
    const image = new Image()
    await new Promise((resolve, reject) => { image.onload = resolve; image.onerror = reject; image.src = url })
    return await crop(image, image.naturalWidth, image.naturalHeight)
  } finally {
    URL.revokeObjectURL(url)
  }
}

/** Only Safari reads HEIC. The decoder is heavy: loaded for the phones that need it. */
async function readHeic(bytes: ArrayBuffer): Promise<Blob> {
  const worker = new Worker(new URL('./heic.worker.ts', import.meta.url), { type: 'module' })
  try {
    const pixels = await new Promise<ImageData | null>((resolve, reject) => {
      worker.onmessage = e => resolve(e.data)
      worker.onerror = reject
      worker.postMessage(bytes)
    })
    if (!pixels) throw new Error('no picture')
    return await crop(await createImageBitmap(pixels), pixels.width, pixels.height)
  } finally {
    worker.terminate()
  }
}

/** Crops a picture to a small square JPEG, which also drops its location data. Fails with a text for the player. */
export async function squarePhoto(file: File): Promise<Blob> {
  let bytes: ArrayBuffer | undefined
  try {
    // Copied at once: a temporary camera file may not stay readable.
    bytes = await file.arrayBuffer()
    const copy = bytes
    return await read(new Blob([copy], { type: file.type })).catch(e => { if (isHeic(copy)) return readHeic(copy); throw e })
  } catch {
    throw new Error(photoProblem(bytes))
  }
}

export async function base64(blob: Blob): Promise<string> {
  const bytes = new Uint8Array(await blob.arrayBuffer())
  let text = ''
  for (const byte of bytes) text += String.fromCharCode(byte)
  return btoa(text)
}
