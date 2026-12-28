import { it, expect } from 'vitest'
import { renderMenuIcon } from '../menuIcon'

it('inherits the label color without filling holes or transparent strokes', () => {
  const {html,art} = renderMenuIcon('<svg><path fill-rule="evenodd"/><g fill="none"><circle style="stroke:#000" opacity=".4"/></g><line stroke="transparent"/></svg>')
  expect(art).toBe(false)
  expect(html).toMatch(/fill: currentcolor/i)
  expect(html).toMatch(/stroke: currentcolor/i)
  for(const attr of ['fill-rule="evenodd"','fill="none"','opacity=".4"','stroke="transparent"'])expect(html).toContain(attr)
})
it('keeps gradients and multiple paints intact',()=>{
  for(const body of ['<linearGradient id="g"/><path fill="url(#g)"/>','<path fill="red"/><path fill="blue"/>'])expect(renderMenuIcon('<svg>'+body+'</svg>').art).toBe(true)
})
it('removes unsafe markup before rendering',()=>{
  expect(renderMenuIcon('<svg onload="bad()"><script>bad()</script><path/></svg>').html).not.toContain('bad')
})
