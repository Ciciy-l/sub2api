import { sanitizeSvg } from './sanitize'

// Read presentation attributes and inline overrides on an inert copy only.
function inherited(node: SVGElement, property: string, fallback: string): string {
  for (let el: SVGElement | null = node; el; el = el.parentElement as SVGElement | null) {
    const value = (el.style?.getPropertyValue(property) || el.getAttribute(property))?.trim().toLowerCase()
    if (value && value !== 'inherit' && value !== 'unset') return value
  }
  return fallback
}

export function renderMenuIcon(source: string) {
  const html = sanitizeSvg(source)
  const original = { html, art: true }
  const template = document.createElement('template')
  template.innerHTML = html
  const root = template.content.querySelector('svg')
  if (!root || root.querySelector('style, pattern, linearGradient, radialGradient, filter, use')) return original

  const palette = new Set<string>()
  const paints: Array<[SVGElement, string, string]> = []
  const parser = document.createElement('span').style
  for (const shape of root.querySelectorAll<SVGElement>('path, rect, circle, ellipse, polygon, polyline, line, text, tspan')) {
    if (shape.closest('defs, mask, clipPath, symbol, marker')) continue
    for (const property of ['fill', 'stroke']) {
      if (property === 'fill' && shape.localName === 'line') continue
      const paint = inherited(shape, property, property === 'fill' ? 'black' : 'none')
      if (paint === 'none' || paint === 'transparent') continue
      const value = paint === 'currentcolor' ? inherited(shape, 'color', 'currentcolor') : paint
      parser.color = ''
      parser.color = value
      const color = parser.color
      if (!color || color.includes('var(')) return original
      const rgba = color.match(/^rgba\((.+), ([\d.]+)\)$/)
      const alpha = rgba ? Number(rgba[2]) : 1
      if (alpha === 0) continue
      if (color !== 'currentcolor') {
        const key = rgba ? 'rgb(' + rgba[1] + ')' : color
        palette.add(({ black:'rgb(0, 0, 0)', white:'rgb(255, 255, 255)' } as Record<string,string>)[key] ?? key)
      }
      if (palette.size > 1) return original
      paints.push([shape, property, alpha === 1 ? 'currentColor' : 'color-mix(in srgb, currentColor ' + alpha * 100 + '%, transparent)'])
    }
  }
  for (const el of [root, ...root.querySelectorAll<SVGElement>('[color], [style]')]) {
    if (el.closest('defs, mask, clipPath')) continue
    el.removeAttribute('color')
    el.style?.removeProperty('color')
  }
  for (const [shape, property, value] of paints) shape.style.setProperty(property, value)
  return { html: sanitizeSvg(root.outerHTML), art: false }
}
