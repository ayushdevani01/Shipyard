import { useId } from "react";

/** A small exploded drawing of a browser canvas and its source layers. */
export function CanvasDrawing({ className = "" }: { className?: string }) {
  const grid = useId();
  return (
    <svg viewBox="0 0 440 300" className={`canvas-drawing ${className}`} aria-hidden="true" fill="none">
      <defs>
        <pattern id={grid} width="16" height="16" patternUnits="userSpaceOnUse">
          <circle cx="1" cy="1" r=".8" fill="#676966" />
        </pattern>
      </defs>
      <rect width="440" height="300" fill={`url(#${grid})`} opacity=".45" />
      <g transform="matrix(.91,-.35,.73,.48,62,163)" strokeLinejoin="round" strokeWidth="1.5">
        <g stroke="#646662" fill="#191a19">
          <rect x="0" y="85" width="194" height="114" rx="5" />
          <rect x="0" y="61" width="194" height="114" rx="5" />
          <path d="M10 162h174" strokeDasharray="3 3" />
        </g>
        <g stroke="#858580" strokeDasharray="3 4">
          <path d="M0 2v69m193-69v69M0 112v80m193-80v80" />
        </g>
        <g className="canvas-drawing-top">
          <rect width="194" height="114" rx="5" fill="#222322" stroke="#aaa8a1" />
          <path d="M0 18h194" stroke="#777973" />
          <path d="M9 9h3m5 0h3m5 0h3" stroke="#c4c2ba" strokeWidth="2.5" />
          <rect x="12" y="29" width="52" height="72" rx="2" fill="#30312e" />
          <path d="M21 42h32m-32 9h22m-22 9h27" stroke="#797b73" strokeWidth="2" />
          <rect x="76" y="29" width="102" height="34" rx="2" stroke="#ff7950" fill="#502d23" />
          <path d="m87 52 17-13 13 9 13-9 15 11" stroke="#ff8866" strokeWidth="2" />
          <path d="M77 77h69m-69 8h89m-89 8h53" stroke="#878981" strokeWidth="2" />
        </g>
      </g>
    </svg>
  );
}
