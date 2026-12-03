// Palet ve açık / koyu seçimi. Eski arayüzle aynı localStorage anahtarları
// okunur; geçişte kullanıcının seçimi yerinde kalır.
import {LayerProvider} from '@astryxdesign/core/Layer';
import {Theme} from '@astryxdesign/core/theme';
import {createContext, use, useCallback, useMemo, useState, type ReactNode} from 'react';
import {hakanM3Theme} from './theme/hakan-m3';
import './theme/hakan-m3.css';
import {hakanN3Theme} from './theme/hakan-n3';
import './theme/hakan-n3.css';

export type Palette = 'm3' | 'n3';
export type ColorMode = 'light' | 'dark' | 'system';
const PALETTES: readonly Palette[] = ['m3', 'n3'];
const MODES: readonly ColorMode[] = ['light', 'dark', 'system'];

function read<T extends string>(key: string, valid: readonly T[], fallback: T): T {
  try {
    const v = localStorage.getItem(key) as T | null;
    return v && valid.includes(v) ? v : fallback;
  } catch {
    return fallback;
  }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Depo kapalıysa seçim bu oturumda geçerli.
  }
}

interface Appearance {
  palette: Palette;
  mode: ColorMode;
  choosePalette: (p: Palette) => void;
  chooseMode: (k: ColorMode) => void;
}
const Context = createContext<Appearance | null>(null);

export function AppearanceProvider({children}: {children: ReactNode}) {
  const [palette, setPalette] = useState(() => read('hakan.palette', PALETTES, 'm3'));
  const [mode, setMode] = useState(() => read('hakan.mode', MODES, 'system'));
  const choosePalette = useCallback((p: Palette) => {
    setPalette(p);
    write('hakan.palette', p);
  }, []);
  const chooseMode = useCallback((k: ColorMode) => {
    setMode(k);
    write('hakan.mode', k);
  }, []);
  const value = useMemo(() => ({palette, mode, choosePalette, chooseMode}), [palette, mode, choosePalette, chooseMode]);
  return (
    <Context value={value}>
      <Theme theme={palette === 'n3' ? hakanN3Theme : hakanM3Theme} mode={mode}>
        <LayerProvider>{children}</LayerProvider>
      </Theme>
    </Context>
  );
}

export function useAppearance(): Appearance {
  const b = use(Context);
  if (!b) throw new Error('AppearanceProvider is missing');
  return b;
}
