import {useCallback, useEffect, useRef, useState} from 'react';
import {subscribe} from './shell';
import type {ShellEvents} from './types';

/** Kabuktan bir değeri okur. Okunamazsa `undefined` kalır. */
export function useShellValue<T>(read: () => Promise<T>) {
  const [value, setValue] = useState<T>();
  const readRef = useRef(read);
  const refresh = useCallback(async () => {
    try {
      setValue(await readRef.current());
    } catch {
      // Değer okunamadı: ekran o bölümü boş gösterir.
    }
  }, []);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  return [value, setValue, refresh] as const;
}

/** Kabuk olayına abone olur; son verilen işlev çağrılır. */
export function useShellEvent<K extends keyof ShellEvents>(name: K, run: (data: ShellEvents[K]) => void) {
  const runRef = useRef(run);
  useEffect(() => {
    runRef.current = run;
  });
  useEffect(() => subscribe(name, (v) => runRef.current(v)), [name]);
}
