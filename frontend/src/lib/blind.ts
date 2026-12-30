/** Every item twice: all in random order, then all again in a new order. Never the same one twice in a row. */
export function twice<T>(list: T[], random = Math.random): T[] {
  const shuffled = () => list.map((item) => ({ item, at: random() })).sort((a, b) => a.at - b.at).map((x) => x.item)
  const first = shuffled(), second = shuffled()
  if (second.length > 1 && second[0] === first.at(-1)) second.push(second.shift()!)
  return [...first, ...second]
}

export interface Answer<T> { item: T; score: number }
export interface Rank<T> { name: string; item: T; scores: number[]; average: number }

/** Average scores by name, the best first. */
export function rank<T>(answers: Answer<T>[], name: (item: T) => string): Rank<T>[] {
  const groups = new Map<string, Answer<T>[]>()
  for (const a of answers) groups.set(name(a.item), [...(groups.get(name(a.item)) ?? []), a])
  return [...groups].map(([name, list]) => {
    const scores = list.map((a) => a.score)
    return { name, item: list[0].item, scores, average: scores.reduce((a, b) => a + b, 0) / scores.length }
  }).sort((a, b) => b.average - a.average)
}

/** The best item of each group. A group with a tie has no winner. */
export function winners<T>(answers: Answer<T>[], group: (item: T) => string, name: (item: T) => string): { found: T[]; ties: number } {
  const found: T[] = []
  let ties = 0
  for (const g of new Set(answers.map((a) => group(a.item)))) {
    const [first, second] = rank(answers.filter((a) => group(a.item) === g), name)
    if (second && second.average === first.average) ties++
    else found.push(first.item)
  }
  return { found, ties }
}
