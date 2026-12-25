export function latencySpark(values: (number | null)[]) {
  const samples = values.filter((n): n is number => n != null)
  const min = Math.min(...samples)
  const range = Math.max(...samples) - min
  const dots: {x: number; y: number}[] = []
  let solid = '', bridge = ''
  let previous = -1, last = ''
  values.forEach((value, i) => {
    if (value == null) return
    const x = (i + 0.5) * 100 / values.length
    const y = range ? 24 - (value - min) * 20 / range : 14
    const next = x + ' ' + y
    if (previous >= 0 && i - previous === 1) solid += 'M' + last + 'L' + next
    if (previous >= 0 && i - previous === 2) bridge += 'M' + last + 'L' + next
    if (values[i - 1] == null && values[i + 1] == null) dots.push({x, y})
    previous = i
    last = next
  })
  return { solid, bridge, dots }
}
