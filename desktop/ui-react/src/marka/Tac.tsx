// Marka işareti (docs/brand): üç kristal, bir taç. Renkler stil.css'teki
// --tac-* değişkenlerinden gelir; tema değişince kendiliğinden değişir.
import type {ReactNode} from 'react';

const YAN = {yukseklik: 139, sol: '0,27 28,0 28,139 0,139', sag: '28,0 56,27 56,139 28,139'};
const ORTA = {yukseklik: 198, sol: '0,36 28,0 28,198 0,198', sag: '28,0 56,36 56,198 28,198'};

export type Yer = 'sol' | 'orta' | 'sag';

/** Tek kristal. Dolu: o bağlantı hazır. Boş: kesik çizgi. */
export function Kristal({yer, dolu}: {yer: Yer; dolu: boolean}) {
  const k = yer === 'orta' ? ORTA : YAN;
  return (
    <svg className={`kristal kristal-${yer}`} viewBox={`0 0 56 ${k.yukseklik}`} aria-hidden="true">
      <polygon className="kristal-iz" points={`1,${yer === 'orta' ? 36 : 27} 28,1 55,${yer === 'orta' ? 36 : 27} 55,${k.yukseklik + 4} 1,${k.yukseklik + 4}`} />
      {dolu ? (
        <g className="kristal-dolgu">
          <polygon className="yuz-sol" points={k.sol} />
          <polygon className="yuz-sag" points={k.sag} />
        </g>
      ) : null}
    </svg>
  );
}

export function TacIsareti({className = ''}: {className?: string}): ReactNode {
  return (
    <svg className={`tac-isareti ${className}`} viewBox="0 0 181 198" aria-hidden="true">
      <polygon className="t-acik" points="0,86 28,59 28,198 0,198" />
      <polygon className="t-orta" points="28,59 56,86 56,198 28,198" />
      <polygon className="t-orta" points="63,36 91,0 91,198 63,198" />
      <polygon className="t-koyu" points="91,0 119,36 119,198 91,198" />
      <polygon className="t-koyu" points="125,86 153,59 153,198 125,198" />
      <polygon className="t-acik" points="153,59 181,86 181,198 153,198" />
    </svg>
  );
}

/** Boş durum çizimi: kesik çizgili taç. */
export function BosTac() {
  return (
    <svg className="bos-tac" viewBox="-2 -2 185 202" aria-hidden="true">
      <polygon points="0,86 28,59 56,86 56,198 0,198" />
      <polygon points="63,36 91,0 119,36 119,198 63,198" />
      <polygon points="125,86 153,59 181,86 181,198 125,198" />
    </svg>
  );
}
