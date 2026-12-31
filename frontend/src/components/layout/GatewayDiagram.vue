<template>
  <svg viewBox="0 0 600 440" aria-hidden="true" stroke="currentColor" fill="none">
    <defs>
      <pattern id="gateway-grid" width="16" height="16" patternUnits="userSpaceOnUse">
        <circle cx="1" cy="1" r=".9" fill="currentColor" opacity=".23" />
      </pattern>
    </defs>
    <rect x="44" y="40" width="518" height="364" fill="url(#gateway-grid)" stroke="none" />
    <g v-for="y in [295,219,143]" :key="y" :transform="'translate(304 '+y+')'">
      <path d="M-180 0 0-88 180 0 0 88Z" fill="var(--leyia-paper)" />
      <path d="M-180 0v12L0 100l180-88V0L0 88Z" fill="currentColor" fill-opacity=".12" />
      <path v-for="x in 43" :key="x" :d="'M'+(x*8-176)+' '+(88-Math.abs(x*8-176)*.489)+'v12'" opacity=".5" />
      <path d="M-90-44 90 44M-90 44 90-44" opacity=".22" />
      <path v-if="y===143" transform="matrix(3 -1.47 3 1.47 -90 0)" fill="currentColor" d="M0 25 13 3h7L7 25zm10 0 9-15h7l-9 15zm10 0 5-8h7l-5 8z" />
    </g>
    <path stroke-dasharray="4 5" d="M124 143V295M484 143V295M304 55V15M304 395v35M124 219H58V120M484 219h65v105" />
    <g fill="currentColor" stroke="none" font-family="monospace" font-size="12">
      <circle cx="58" cy="120" r="4"/><circle cx="549" cy="324" r="4"/>
      <text x="46" y="105">01 / INPUT</text><text x="466" y="348">03 / OUTPUT</text><text x="436" y="70">02 / ROUTER</text>
    </g>
  </svg>
</template>
