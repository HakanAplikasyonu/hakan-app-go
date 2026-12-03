// Marka işareti (docs/brand): üç kristal, bir taç. Renkler styles.css'teki
// --tac-* değişkenlerinden gelir; tema değişince kendiliğinden değişir.
import type {ReactNode} from 'react';

const SIDE = {height: 139, left: '0,27 28,0 28,139 0,139', right: '28,0 56,27 56,139 28,139'};
const MIDDLE = {height: 198, left: '0,36 28,0 28,198 0,198', right: '28,0 56,36 56,198 28,198'};

export type CrystalPlace = 'left' | 'middle' | 'right';

/** Tek kristal. Dolu: o bağlantı hazır. Boş: kesik çizgi. */
export function Crystal({place, filled}: {place: CrystalPlace; filled: boolean}) {
  const k = place === 'middle' ? MIDDLE : SIDE;
  return (
    <svg className={`crystal crystal-${place}`} viewBox={`0 0 56 ${k.height}`} aria-hidden="true">
      <polygon className="crystal-trace" points={`1,${place === 'middle' ? 36 : 27} 28,1 55,${place === 'middle' ? 36 : 27} 55,${k.height + 4} 1,${k.height + 4}`} />
      {filled ? (
        <g className="crystal-fill">
          <polygon className="face-left" points={k.left} />
          <polygon className="face-right" points={k.right} />
        </g>
      ) : null}
    </svg>
  );
}

export function CrownMark({className = ''}: {className?: string}): ReactNode {
  return (
    <svg className={`crown-mark ${className}`} viewBox="0 0 181 198" aria-hidden="true">
      <polygon className="t-light" points="0,86 28,59 28,198 0,198" />
      <polygon className="t-middle" points="28,59 56,86 56,198 28,198" />
      <polygon className="t-middle" points="63,36 91,0 91,198 63,198" />
      <polygon className="t-dark" points="91,0 119,36 119,198 91,198" />
      <polygon className="t-dark" points="125,86 153,59 153,198 125,198" />
      <polygon className="t-light" points="153,59 181,86 181,198 153,198" />
    </svg>
  );
}

/** Boş durum çizimi: kesik çizgili taç. */
export function EmptyCrown() {
  return (
    <svg className="empty-crown" viewBox="-2 -2 185 202" aria-hidden="true">
      <polygon points="0,86 28,59 56,86 56,198 0,198" />
      <polygon points="63,36 91,0 119,36 119,198 63,198" />
      <polygon points="125,86 153,59 181,86 181,198 125,198" />
    </svg>
  );
}
