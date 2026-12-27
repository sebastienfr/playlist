import { expect, test } from 'vitest'
import { isHeic, photoProblem } from './photo'

const bytes = (text: string) => new TextEncoder().encode(text).buffer as ArrayBuffer

test('recognises HEIC by its content', () => {
  expect(isHeic(bytes('\0\0\0\x18ftypheic\0\0'))).toBe(true)
  expect(isHeic(bytes('\0\0\0\x18ftypavif\0\0'))).toBe(false)
  expect(isHeic(bytes('JFIF'))).toBe(false)
})

test('tells the player why a photo fails', () => {
  expect(photoProblem()).toContain('inaccessible')
  expect(photoProblem(bytes(''))).toContain('vide')
  expect(photoProblem(bytes('\0\0\0\x18ftypheic\0\0'))).toContain('HEIC')
  expect(photoProblem(new ArrayBuffer(4_200_000))).toContain('4,2 Mo')
})
