// Seeded pen strokes keep the print identical across viewports and reloads.
function printPaths() {
  let seed = 73;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  const point = (x: number, y: number) => x.toFixed(1) + " " + y.toFixed(1);
  let trees = "";
  function pine(x: number, base: number, height: number) {
    const top = base - height;
    trees += "M" + point(x, base) + "V" + top.toFixed(1);
    for (let i = 1; i < height * 1.3; i++) {
      const t = i / (height * 1.3);
      const width = (i % 2 ? -1 : 1) * (.04 + t * .15) * height * (.18 + random() * .82);
      trees += "M" + point(x, top + t * height * .84) + "l" + point(width, Math.abs(width) * (.3 + random() * .58));
    }
  }
  for (let i = 0; i < 58; i++) {
    const x = 302 + random() * 139;
    pine(x, 203 - (x - 302) * .27 + random() * 6, 8 + random() * 28);
  }
  for (const [x, y, h] of [[347,196,77],[372,192,123],[397,184,94],[420,176,65],[326,199,49],[203,208,42],[192,210,29],[170,212,23]]) pine(x,y,h);
  let meadow = "";
  for (let i = 0; i < 790; i++) {
    const x = random() * 420 + 24;
    const y = 230 - 22 * Math.sin(x / 120) - x * x * .00035 + random() * 26;
    meadow += "M" + point(x, y) + "l" + point(1 + random() * 11, -random() * 3);
  }
  let sky = "";
  for (let i = 0; i < 46; i++) {
    const x = random() * 354 + 30;
    sky += "M" + point(x, 48 + random() * 103) + "h" + (8 + random() * 49).toFixed(1);
  }
  return { trees, meadow, sky };
}
const strokes = printPaths();

export function Landscape() {
  return <svg className="print" viewBox="0 0 480 272" fill="none" stroke="currentColor" aria-hidden="true">
    <defs>
      <pattern id="hatch" width="4" height="6" patternUnits="userSpaceOnUse">
        <path d="M-1 2L2 -1M0 6L4 2M3 7L5 5" strokeWidth=".8"/>
      </pattern>
      <pattern id="wood" width="4" height="6" patternUnits="userSpaceOnUse">
        <path d="M1 0v6M3 0v6" strokeWidth="1.3"/>
      </pattern>
      <filter id="ink" x="-5%" y="-5%" width="110%" height="110%">
        <feTurbulence type="fractalNoise" baseFrequency=".47" numOctaves="3" result="noise"/>
        <feDisplacementMap in="SourceGraphic" in2="noise" scale="3"/>
      </filter>
    </defs>
    <g filter="url(#ink)">
      <path d={strokes.sky} opacity=".45" strokeWidth=".65"/>
      <circle cx="298" cy="88" r="53" fill="var(--clay)" stroke="none"/>
      <path d="M35 170l50-25 13 2 45-24 9 3 42-21 24 8 16-8 18 5 31-16 64 35 54-5 34 37-124 42-130-2z" fill="var(--color-canvas)" stroke="none"/>
      <path d="M35 170l50-25 13 2 45-24 9 3 42-21 24 8 16-8 18 5 31-16 64 35 54-5 34 37-124 42-130-2z" fill="url(#hatch)" opacity=".52"/>
      <path d="M7 202l52-29 14 2 60-35 12 2 69-57 14 5 16 26 24 6 65 49 66 29-220 15z" fill="var(--color-canvas)"/>
      <path d="M34 193l102-51-33 27 44-20 68-64-23 42 22-16-13 26 27-47 18 29 19 4 57 42-84-24-69 36-39-5z" fill="url(#hatch)"/>
      <path d="M74 207l80-35 20 1 62-38 12-2 17 9 14-3 80 38 47 12-181 21z" fill="var(--color-canvas)"/>
      <path d="M83 205l94-31 72-41-22 22 52-16 76 40 38 8-119 25z" fill="url(#hatch)"/>
      <path d={strokes.trees} strokeWidth="1.25"/>
      <path d="M10 231Q165 202 253 202T456 169L463 241H20" fill="var(--color-canvas)" stroke="none"/>
      <path d={strokes.meadow} strokeWidth=".95"/>
      <path d="M211 187l23-22 22 22v22h-45z" fill="var(--color-canvas)" strokeWidth="2"/>
      <path d="M256 187h56v18l-56 4z" fill="url(#wood)"/>
      <path d="M205 189l28-29h56l28 27-60 2-24-24zM271 169v-19h7v21" fill="currentColor"/>
      <path d="M271 188v18m12-18v18m12-18v17m11-18v18" strokeWidth="2"/>
      <path d="M225 208v-17h11v17" fill="currentColor"/>
      <path d="M239 191h9v9h-9zM269 190h10v9h-10zM289 190h10v9h-10z" fill="var(--clay)"/>
      <path d="M274 145c6-19 41-4 36-25m-37 22c7-15 23-6 30-17" opacity=".7"/>
      <path d="M94 83q9-2 15 5 3-9 15-11m9-15q9-2 13 4 3-8 12-9m-13 37q6 0 10 4 1-6 8-7" strokeWidth="2"/>
    </g>
  </svg>;
}
