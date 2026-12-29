<template>
  <div class="hero-growth pointer-events-none absolute text-moss-400" aria-hidden="true">
    <svg viewBox="0 0 520 620" fill="none" class="h-full w-full overflow-visible">
      <path class="hero-growth__stem" d="M405 630C400 540 374 474 386 397C400 311 438 251 429 174C424 125 405 83 379 44" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>
      <path class="hero-growth__branch hero-growth__branch--one" d="M385 421C347 409 316 382 292 344" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
      <path class="hero-growth__branch hero-growth__branch--two" d="M409 310C447 296 476 270 495 235" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
      <path class="hero-growth__branch hero-growth__branch--three" d="M427 198C391 184 365 158 347 123" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
      <path class="hero-growth__leaf hero-growth__leaf--one" d="M293 344C257 344 230 324 219 293C253 290 281 307 293 344Z" fill="currentColor" fill-opacity=".16" stroke="currentColor"/>
      <path class="hero-growth__leaf hero-growth__leaf--two" d="M494 236C509 203 534 188 561 195C550 226 527 243 494 236Z" fill="currentColor" fill-opacity=".16" stroke="currentColor"/>
      <path class="hero-growth__leaf hero-growth__leaf--three" d="M348 124C317 120 295 101 289 73C319 74 341 94 348 124Z" fill="currentColor" fill-opacity=".14" stroke="currentColor"/>
      <path class="hero-growth__bud" d="M379 44C358 31 352 12 362-7C384 6 390 24 379 44Z" fill="currentColor" fill-opacity=".2" stroke="currentColor"/>
    </svg>
  </div>
</template>

<style scoped>
.hero-growth { right: 8%; bottom: -2%; width: 58%; height: 40%; opacity: .28; overflow: visible; }
.hero-growth__stem { stroke-dasharray: 720; stroke-dashoffset: 720; animation: grow-line 1.8s .35s cubic-bezier(.22,1,.36,1) forwards; }
.hero-growth__branch { stroke-dasharray: 180; stroke-dashoffset: 180; animation: grow-line .8s 1.35s ease-out forwards; }
.hero-growth__branch--two { animation-delay: 1.6s; }
.hero-growth__branch--three { animation-delay: 1.85s; }
.hero-growth__leaf { opacity: 0; transform-box: fill-box; transform-origin: bottom right; animation: grow-leaf .65s 1.75s cubic-bezier(.22,1,.36,1) forwards; }
.hero-growth__leaf--two { transform-origin: bottom left; animation-delay: 1.95s; }
.hero-growth__leaf--three { animation-delay: 2.1s; }
.hero-growth__bud { opacity: 0; transform-box: fill-box; transform-origin: bottom center; animation: grow-leaf .55s 2.25s cubic-bezier(.22,1,.36,1) forwards; }
@keyframes grow-line { to { stroke-dashoffset: 0; } }
@keyframes grow-leaf { from { opacity: 0; transform: scale(0) rotate(-8deg); } to { opacity: 1; transform: scale(1) rotate(0); } }
@media (min-width: 640px) {
  .hero-growth { right: -8%; width: 42%; height: 62%; opacity: .32; }
}
@media (min-width: 1024px) {
  .hero-growth { right: -1%; bottom: -5%; width: 28%; height: 80%; opacity: .46; }
}
@media (prefers-reduced-motion: reduce) {
  .hero-growth__stem, .hero-growth__branch { stroke-dashoffset: 0; animation: none; }
  .hero-growth__leaf, .hero-growth__bud { opacity: 1; animation: none; }
}
</style>
