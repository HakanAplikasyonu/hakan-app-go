import {useCallback, useEffect, useRef, useState} from 'react';
import {dinle} from './kabuk';
import type {Olaylar} from './turler';

/** Kabuktan bir değeri okur. Okunamazsa `undefined` kalır. */
export function useKabukDegeri<T>(oku: () => Promise<T>) {
  const [deger, setDeger] = useState<T>();
  const okuRef = useRef(oku);
  const yenile = useCallback(async () => {
    try {
      setDeger(await okuRef.current());
    } catch {
      // Değer okunamadı: ekran o bölümü boş gösterir.
    }
  }, []);
  useEffect(() => {
    void yenile();
  }, [yenile]);
  return [deger, setDeger, yenile] as const;
}

/** Kabuk olayına abone olur; son verilen işlev çağrılır. */
export function useKabukOlayi<K extends keyof Olaylar>(ad: K, is: (veri: Olaylar[K]) => void) {
  const isRef = useRef(is);
  useEffect(() => {
    isRef.current = is;
  });
  useEffect(() => dinle(ad, (v) => isRef.current(v)), [ad]);
}
