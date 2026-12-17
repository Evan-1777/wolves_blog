export function Bookplate() {
  return <svg className="bookplate" viewBox="0 0 256 112" fill="currentColor" aria-hidden="true">
    <defs>
      <path id="fir" d="M0 0 2 8 1 7 4 13 2 12 5 18 2 17 7 23 3 22 8 29 3 27 9 34 1 32 1 37 -1 37 -1 32 -8 34 -4 29 -7 30 -2 23 -6 25 -2 18 -5 20 -2 13 -4 14 -1 7 -2 9Z"/>
    </defs>
    <circle cx="150" cy="34" r="25" fill="var(--clay)"/>
    <path d="M49 49h41m-26-6h35m54-22h39m-15-6h25m-37 12h15M7 95h234M34 99h49m78 0h60m-113 5h29" opacity=".55" stroke="currentColor" strokeWidth=".8"/>
    <path d="M65 26q5-1 9 3 2-6 11-8-8 5-10 11zm20 7q4 0 6 2 2-4 8-4-6 3-7 7zM49 37q4-1 6 2 1-3 6-4l-6 6z"/>
    <path d="m62 72 36-25 5 2 15-17 13 14 6-2 13 11 17-9 28 28Z" stroke="currentColor" fill="var(--color-canvas)"/>
    <path d="m118 32-6 16 7-7-2 8 5-5 15 19-9-17 3 1-3-5zm-20 15-2 8 7-6-4 8 13-17zm39-3 5 11 8 1-7-6zm30 2-8 10 9-5 6 3z"/>
    <g stroke="currentColor" strokeWidth=".8" opacity=".82">
      {Array.from({length: 16},(_,i)=><path key={i} d={`M${84+i*3} ${67-i%5}l${10+i%7} -${10+i%8}`}/>)}
    </g>
    <use href="#fir" transform="translate(69 45) scale(.68)"/>
    <use href="#fir" transform="translate(55 35) scale(.95)"/>
    <use href="#fir" transform="translate(43 51) scale(.6)"/>
    <use href="#fir" transform="translate(175 33) scale(.92)"/>
    <use href="#fir" transform="translate(190 18) scale(1.36)"/>
    <use href="#fir" transform="translate(205 39) scale(.9)"/>
    <use href="#fir" transform="translate(216 50) scale(.63)"/>
    <path d="M10 90 32 70h189l24 20-8 3q-57-4-99 2-10 10-21 0-49-6-102-2Z"/>
    <g stroke="currentColor" strokeLinejoin="round" fill="var(--color-canvas)">
      <path d="M16 89 34 63q57-10 94 9 36-18 94-9l17 26q-60-5-103 4-9 9-17 0-43-9-103-4Z"/>
      <path d="M22 83 40 57q42-7 88 15 42-21 87-15l18 26q-57-6-105 10-50-16-106-10Z"/>
      <path d="M128 72v21M34 73q40-8 88 14m13 0q42-19 84-14M21 86q56-5 98 6m116-6q-56-5-98 6" fill="none"/>
      <path d="M50 61q38-1 66 12m-69-9q43-2 72 13m-77-9q40-3 68 11m43-10q23-10 52-8m-62 14q39-14 66-11m-70 15q43-16 74-11" opacity=".75" fill="none"/>
    </g>
    <path d="M156 81q12-4 19-4l12 29-10-4-7 7Z" fill="var(--clay)"/>
  </svg>;
}
