import type { CSSProperties } from 'react'

const star = 'M0 -10l2.9 6.6 7.1.6-5.4 4.7 1.6 7-6.2-3.7-6.2 3.7 1.6-7-5.4-4.7 7.1-.6z'

const looks = {
  white: { fill: '#f4f4f5' },
  red: { fill: '#d91f26' },
  dark: { fill: '#7f1418' },
  outline: { fill: 'none', stroke: '#52525b', strokeWidth: 1.5 },
}

// [x, y, scale, look] on the 1440×980 artboard of the sign-in designs.
const stars: Array<[number, number, number, keyof typeof looks]> = [
  [190, 30, 0.9, 'white'], [500, 90, 1.2, 'white'], [830, 45, 1, 'outline'], [185, 185, 1.3, 'dark'],
  [160, 410, 1.6, 'red'], [85, 500, 1.1, 'outline'], [125, 640, 0.9, 'white'], [130, 760, 1.4, 'red'],
  [345, 770, 1.4, 'white'], [500, 815, 0.9, 'outline'], [640, 860, 1.5, 'red'], [805, 900, 1.4, 'white'],
  [940, 785, 1.3, 'red'], [1075, 760, 1.2, 'red'], [1190, 930, 1.2, 'white'], [1305, 650, 1.5, 'red'],
  [1395, 330, 1.1, 'outline'], [1280, 90, 1.5, 'white'], [1250, 600, 1.2, 'white'], [1300, 180, 1.4, 'red'],
  [345, 60, 1, 'red'], [660, 140, 0.8, 'white'], [1010, 95, 1.2, 'red'], [1130, 30, 0.9, 'outline'],
  [45, 290, 1, 'white'], [270, 300, 0.8, 'outline'], [1170, 290, 0.9, 'white'], [1425, 470, 1, 'red'],
  [55, 900, 1.2, 'white'], [250, 905, 1, 'red'], [720, 955, 0.9, 'outline'], [1380, 830, 1.3, 'white'],
  // Phones only show the middle of the artboard (about x 500–930), so a few more live there.
  [560, 250, 0.9, 'outline'], [890, 230, 1, 'red'],
]

// Each star drifts its own way around its place (.star-drift-* in index.css): how far, how slowly and from which point
// of its swing it starts are picked at random once per page load.
const random = (min: number, max: number) => min + Math.random() * (max - min)
const drifts = stars.map(
  () =>
    ({
      '--drift-x': `${random(14, 32)}px`,
      '--drift-y': `${random(14, 32)}px`,
      '--drift-x-period': `${random(5, 10)}s`,
      '--drift-y-period': `${random(5, 10)}s`,
      '--drift-delay': `${-random(0, 10)}s`,
    }) as CSSProperties,
)

/** `top` pins the artboard's top edge (sign-in pages), so on short screens the stars keep their place around the header instead of sliding onto its text. */
export function StarField({ top = false }: { top?: boolean }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 1440 980"
      preserveAspectRatio={top ? 'xMidYMin slice' : 'xMidYMid slice'}
      className="pointer-events-none absolute inset-0 size-full"
    >
      {stars.map(([x, y, scale, look], i) => (
        <g key={`${x}-${y}`} className="star-drift-x" style={drifts[i]}>
          <g className="star-drift-y">
            <path d={star} transform={`translate(${x} ${y}) scale(${scale})`} {...looks[look]} />
          </g>
        </g>
      ))}
    </svg>
  )
}
