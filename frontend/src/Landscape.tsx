// The cover is drawn entirely from local vector shapes.
function Pine({ x, y, h }: { x: number; y: number; h: number }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${h / 100})`}>
      <path d="M-1 0V-36H1V0Z" />
      {[0, 1, 2, 3, 4, 5, 6, 7].map((i) => {
        const r = 5 + i * 2,
          top = -100 + i * 9;
        return (
          <path
            key={i}
            d={`M0 ${top} Q${r * 0.35} ${top + 13} ${r} ${top + 21} L0 ${top + 17} L${-r} ${top + 21} Q${-r * 0.35} ${top + 13} 0 ${top}`}
          />
        );
      })}
    </g>
  );
}

export function Landscape() {
  return (
    <svg
      className="landscape"
      viewBox="0 0 480 740"
      preserveAspectRatio="xMidYMax slice"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="sky" x2="0%" y2="100%">
          <stop stopColor="#143f3a" />
          <stop offset=".32" stopColor="#32685e" />
          <stop offset=".68" stopColor="#edc48f" />
          <stop offset="1" stopColor="#efaa70" />
        </linearGradient>
        <linearGradient id="lake" x2="0%" y2="100%">
          <stop stopColor="#f6d6a4" />
          <stop offset=".33" stopColor="#90ad92" />
          <stop offset="1" stopColor="#32635e" />
        </linearGradient>
        <filter id="paper">
          <feTurbulence
            type="fractalNoise"
            baseFrequency=".65"
            numOctaves="3"
            stitchTiles="stitch"
          />
        </filter>
      </defs>
      <rect width="480" height="740" fill="url(#sky)" />
      <circle cx="306" cy="373" r="57" fill="#ffe4ae" />
      <path
        fill="#f6ddac"
        opacity=".45"
        d="M158 347q49-7 72-4l55 4zM351 382q35-5 91 1zM32 319q32-7 83-1z"
      />
      <path
        stroke="#163f37"
        strokeWidth="2"
        fill="none"
        d="M155 309q7-2 12 4 4-8 13-8m6-16q6-1 10 3 4-7 10-7m-1 40q6 0 9 4 3-7 10-7"
      />
      <path
        fill="#a9ad88"
        d="M0 385 42 367 87 400 147 375 203 407 233 397 295 427 351 393 373 397 446 335 480 351V520H0Z"
      />
      <path
        fill="#698d7a"
        d="M0 325 60 366 73 363 140 412 177 417 246 458 300 442 346 433 455 380 480 388V528H0Z"
      />
      <path
        fill="#407669"
        d="M0 424Q80 390 128 428L287 495 389 431 480 408V540H0Z"
      />
      <path fill="#265a50" d="M0 424Q55 420 245 509L480 425V550H0Z" />
      <rect y="510" width="480" height="230" fill="url(#lake)" />
      <g stroke="#ffe1a9" strokeLinecap="round">
        {Array.from({ length: 28 }, (_, i) => (
          <path
            key={i}
            strokeWidth={1 + (i % 3)}
            d={`M${282 + Math.sin(i * 9) * 24} ${515 + i * 5}h${18 + i * 1.1}`}
          />
        ))}
      </g>
      <g fill="#204f47">
        {Array.from({ length: 44 }, (_, i) => (
          <Pine
            key={i}
            x={i * 5}
            y={507 - i * 0.15}
            h={(48 - i) * (0.9 + 0.9 * Math.sin(i * 13) ** 2)}
          />
        ))}
        {Array.from({ length: 38 }, (_, i) => (
          <Pine
            key={i}
            x={480 - i * 5}
            y={508 - i * 0.13}
            h={(44 - i) * (1.3 + Math.sin(i * 19) ** 2)}
          />
        ))}
        <path d="M0 480 239 510 0 526ZM480 468 265 510 480 528Z" />
      </g>
      <g fill="#143f39">
        <path d="M0 497 120 533 197 545 0 566ZM480 529L373 562 311 571 480 583Z" />
        {[13, 43, 65, 92, 116, 142, 169].map((x, i) => (
          <Pine
            key={i}
            x={x}
            y={517 + i * 5}
            h={[170, 114, 130, 92, 68, 50, 31][i]}
          />
        ))}
        {[475, 449, 421, 395, 372, 351].map((x, i) => (
          <Pine
            key={i}
            x={x}
            y={562 + i * 2}
            h={[160, 113, 130, 76, 52, 36][i]}
          />
        ))}
      </g>
      <g fill="#0f332e">
        <path d="M0 582Q159 650 243 685Q372 656 480 581V740H0Z" />
        {Array.from({ length: 13 }, (_, i) => (
          <Pine
            key={i}
            x={i * 19}
            y={606 + i * 8}
            h={(14 - i) * (9 + Math.sin(i * 4) ** 2 * 6)}
          />
        ))}
        {Array.from({ length: 12 }, (_, i) => (
          <Pine
            key={i}
            x={480 - i * 21}
            y={611 + i * 8}
            h={(13 - i) * (8 + Math.sin(i * 7) ** 2 * 7)}
          />
        ))}
      </g>
      <rect width="480" height="740" filter="url(#paper)" opacity=".095" />
    </svg>
  );
}
