export const usd = (v: number) => `$${v > 0 && v < 0.1 ? v.toFixed(3) : v.toFixed(2)}`

export function duration(seconds: number): string {
  const s = Math.max(0, Math.round(seconds))
  if (s < 90) return `${s} s`
  const min = Math.floor(s / 60)
  return min >= 10 || s % 60 === 0 ? `${Math.round(s / 60)} min` : `${min} min ${s % 60} s`
}

export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** Width of a photo in a box at zoom 1. */
export const fitWidth = (width: number, height: number, ratio: number) => Math.max(1, Math.min(width, height * ratio))

/**
 * The part of a photo that a square tile shows around a spot, at zoom 1 as much as fits.
 * All numbers are fractions: `photo` is the place of the photo in the tile, `part` the place of the tile in the photo.
 */
export function crop(ratio: number, spot: { x: number; y: number }, zoom: number) {
  const width = Math.max(ratio, 1) * zoom, height = Math.max(1 / ratio, 1) * zoom
  const start = (size: number, at: number) => Math.min(0, Math.max(1 - size, 0.5 - at * size))
  const left = start(width, spot.x), top = start(height, spot.y)
  return { photo: { left, top, width, height }, part: { left: -left / width, top: -top / height, width: 1 / width, height: 1 / height } }
}
export type Part = ReturnType<typeof crop>['part']
