// Kişisel düzen (#1035): menü sırası, gizlenenler, Özet kartları, açılış
// ekranı. Bu bilgisayarda durur.
import {createContext, use, useCallback, useMemo, useState, type ReactNode} from 'react';
import {readStore, writeStore} from './storage';
import type {Page} from './shell/navigation';

/** Sırası ve görünürlüğü değişebilen menü satırları; Özet hep en üsttedir. */
export const MENU_ORDER: readonly Page[] = ['transfers', 'documents', 'web', 'connections', 'guide'];
export const CARDS = ['status', 'task', 'numbers', 'recent'] as const;
export type SummaryCard = (typeof CARDS)[number];

export interface Layout {
  order: Page[];
  hidden: Page[];
  cards: SummaryCard[];
  landing: Page;
  narrow: boolean;
}
export const DEFAULT_LAYOUT: Layout = {order: [...MENU_ORDER], hidden: [], cards: [...CARDS], landing: 'summary', narrow: false};

/** Eksik ya da eski kayıt: bilinmeyenler atılır, yeni ekranlar sona eklenir. */
export function normalizeLayout(k: Partial<Layout>): Layout {
  const order = (k.order ?? []).filter((s, i, a) => MENU_ORDER.includes(s) && a.indexOf(s) === i);
  return {
    order: [...order, ...MENU_ORDER.filter((s) => !order.includes(s))],
    hidden: (k.hidden ?? []).filter((s) => MENU_ORDER.includes(s)),
    cards: (k.cards ?? DEFAULT_LAYOUT.cards).filter((s) => CARDS.includes(s)),
    landing: k.landing ?? 'summary',
    narrow: !!k.narrow,
  };
}

interface LayoutContextValue {
  layout: Layout;
  change: (d: Partial<Layout>) => void;
}
const Context = createContext<LayoutContextValue | null>(null);

export function LayoutProvider({children}: {children: ReactNode}) {
  const [layout, setLayout] = useState(() => normalizeLayout(readStore('hakan.layout', {})));
  const change = useCallback((d: Partial<Layout>) => {
    setLayout((o) => {
      const y = normalizeLayout({...o, ...d});
      writeStore('hakan.layout', y);
      return y;
    });
  }, []);
  const value = useMemo(() => ({layout, change}), [change, layout]);
  return <Context value={value}>{children}</Context>;
}

export function useLayout(): LayoutContextValue {
  const b = use(Context);
  if (!b) throw new Error('LayoutProvider is missing');
  return b;
}
