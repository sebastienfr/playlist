import libheif from 'libheif-js'

/** Decodes a HEIC picture away from the page, which stays responsive. Answers with its pixels, or null. */
self.onmessage = ({ data }: MessageEvent<ArrayBuffer>) => {
  const [image] = new libheif.HeifDecoder().decode(new Uint8Array(data))
  if (!image) { self.postMessage(null); return }
  image.display(new ImageData(image.get_width(), image.get_height()), pixels => self.postMessage(pixels))
}
