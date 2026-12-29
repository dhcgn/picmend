export const usd = (v: number) => `$${v > 0 && v < 0.1 ? v.toFixed(3) : v.toFixed(2)}`

export function duration(seconds: number): string {
  const s = Math.max(0, Math.round(seconds))
  if (s < 90) return `${s} s`
  const min = Math.floor(s / 60)
  return min >= 10 || s % 60 === 0 ? `${Math.round(s / 60)} min` : `${min} min ${s % 60} s`
}

/** White border around the big photos, in pixels. */
export const BORDER = 14
const SHADOW = 14
/** Width of a photo in a box at zoom 1, with room for the border and its shadow. */
export const fitWidth = (width: number, height: number, ratio: number) =>
  Math.max(1, Math.min(width - 2 * (BORDER + SHADOW), (height - 2 * (BORDER + SHADOW)) * ratio))

export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`
