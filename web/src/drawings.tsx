import { useState } from 'react'
import { gamePath } from './api'
import type { View } from './types'

export const COLOURS = ['#ffd23f', '#3fb8af', '#f7a6c4', '#8ecae6', '#c3a6ff', '#a7d676', '#ff9f45', '#e4c1a1', '#7fd1ae', '#f28b82', '#b8c0ff', '#f6e27f']
const HAIR = [
  'M22 46Q20 16 50 15Q80 16 78 46Q66 30 50 31Q34 30 22 46Z',
  'M20 62Q12 16 50 13Q88 16 80 62Q76 34 58 30Q40 40 27 36Z',
  'M24 40Q26 22 38 25Q42 10 54 21Q68 10 70 25Q80 28 76 42Q62 30 24 40Z',
  'M25 38Q30 14 74 22Q80 30 76 40Q60 26 25 38Z',
]
const HAIR_COLOURS = ['#2b0d1e', '#8a3b12', '#d9631e', '#5b2a86', '#4a2c20']
const SKINS = ['#f6c9a0', '#8d5a3b', '#ffe0c2', '#c98d5e']

function Face({ index, size, className }: { index: number; size: number; className: string }) {
  const i = Math.max(index, 0)
  const hair = HAIR_COLOURS[i % HAIR_COLOURS.length]
  return (
    <svg className={className} viewBox="0 0 100 100" aria-hidden="true" style={{ width: size, height: size }}>
      <circle cx="50" cy="50" r="50" fill={COLOURS[i % COLOURS.length]} />
      <path d="M18 100Q22 80 50 79Q78 80 82 100Z" fill={hair} opacity=".75" />
      <ellipse cx="50" cy="51" rx="26" ry="30" fill={SKINS[(i * 3 + (i >> 2)) % SKINS.length]} />
      <path d={HAIR[i % HAIR.length]} fill={hair} />
      <g fill="#2b0d1e"><circle cx="40" cy="51" r="3.4" /><circle cx="60" cy="51" r="3.4" /></g>
      {i % 3 === 1 && (
        <g fill="none" stroke="#2b0d1e" strokeWidth="2.5">
          <circle cx="40" cy="51" r="8" /><circle cx="60" cy="51" r="8" /><path d="M48 51h4" />
        </g>
      )}
      <path d={`M40 64Q50 ${70 + (i % 3) * 3} 60 64`} fill="none" stroke="#2b0d1e" strokeWidth="3" strokeLinecap="round" />
    </svg>
  )
}

/** A player's photo, or a drawn face when there is none or it has expired. */
export function Avatar({ view, id, size, late }: { view: Pick<View, 'code' | 'players'>; id: string; size: number; late?: boolean }) {
  const [broken, setBroken] = useState('')
  const index = view.players.findIndex(p => p.id === id)
  const photo = view.players[index]?.photo
  const className = late ? 'av late' : 'av'
  if (!photo || photo === broken) return <Face index={index} size={size} className={className} />
  return (
    <img className={className} src={`${gamePath(view.code)}/photos/${photo}`} alt="" width={size} height={size}
      style={{ width: size, height: size }} onError={() => setBroken(photo)} />
  )
}

export function Disc({ spin = true, colour = COLOURS[0], cover, bare }: { spin?: boolean; colour?: string; cover?: string; bare?: boolean }) {
  return (
    <svg className="cover" viewBox="0 0 300 300" aria-hidden="true">
      {!bare && <ellipse cx="158" cy="160" rx="138" ry="136" fill="#c94a30" />}
      <g className={spin ? 'spin' : 'spin still'}>
        <circle cx="150" cy="150" r="138" fill="#2b0d1e" />
        <g fill="none" stroke="#5a2c46" strokeWidth="1.5">
          {[126, 112, 98, 84, 70].map(r => <circle key={r} cx="150" cy="150" r={r} />)}
        </g>
        <path d="M150 150L60 50A134 134 0 0 1 108 23ZM150 150L240 250A134 134 0 0 1 192 277Z" fill="#fff4de" opacity=".13" />
        <circle cx="150" cy="150" r="56" fill={colour} />
        {cover
          ? <><clipPath id="label"><circle cx="150" cy="150" r="56" /></clipPath><image href={cover} x="94" y="94" width="112" height="112" clipPath="url(#label)" /></>
          : !bare && <path d="M150 94A56 56 0 0 1 206 150H150Z" fill="#00868a" />}
        <circle cx="150" cy="150" r="7" fill="#ff7a59" />
      </g>
      {!bare && (
        <>
          <circle cx="272" cy="38" r="20" fill="#fff4de" />
          <path d="M272 38L262 160L214 206" fill="none" stroke="#fff4de" strokeWidth="9" strokeLinejoin="round" strokeLinecap="round" />
          <rect x="198" y="196" width="30" height="17" rx="4" transform="rotate(-44 213 205)" fill="#fff4de" />
        </>
      )}
    </svg>
  )
}

const RING = 47

/** The time left, as a band around the record. */
export const Ring = ({ part }: { part: number }) => (
  <svg className="ring" viewBox="0 0 100 100" aria-hidden="true">
    <circle cx="50" cy="50" r={RING} />
    <circle className="part" cx="50" cy="50" r={RING} pathLength="1" strokeDasharray={`${part} 1`} />
  </svg>
)

export const Cross = () => (
  <svg aria-hidden="true" viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round"><path d="M5 5l14 14M19 5L5 19" /></svg>
)

export const Loupe = () => (
  <svg aria-hidden="true" viewBox="0 0 24 24" width="26" height="26" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round"><circle cx="10.5" cy="10.5" r="6.5" /><path d="M15.5 15.5L21 21" /></svg>
)

export const Lens = () => (
  <svg aria-hidden="true" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinejoin="round"><path d="M3 7.5h4l2-3h6l2 3h4v12H3z" /><circle cx="12" cy="13" r="3.8" /></svg>
)

export const Tick = () => (
  <svg className="tick" aria-hidden="true" viewBox="0 0 24 24">
    <circle cx="12" cy="12" r="12" fill="#006f73" />
    <path d="M6.5 12.5l3.6 3.6 7.4-7.6" fill="none" stroke="#fff" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" />
  </svg>
)
