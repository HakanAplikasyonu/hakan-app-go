import {createContext, use, useCallback, useMemo, useState, type ReactNode} from 'react';
import {readStore} from '../storage';

export const PAGES = ['summary', 'transfers', 'documents', 'web', 'connections', 'guide', 'settings', 'help'] as const;
export type Page = (typeof PAGES)[number];
export type ConnectionName = 'luca' | 'sgk' | 'zirve' | 'logo' | 'mikro';
export type SettingsSection = 'app' | 'permissions' | 'appearance' | 'layout' | 'update';
export type SubPage = ConnectionName | SettingsSection | 'folder-add';

interface Navigation {
  page: Page;
  sub?: SubPage;
  go: (page: Page, sub?: SubPage) => void;
}
const Context = createContext<Navigation | null>(null);

export function NavigationProvider({children}: {children: ReactNode}) {
  const [place, setPlace] = useState<{page: Page; sub?: SubPage}>(() => {
    const first = readStore<{landing?: Page}>('hakan.layout', {}).landing;
    return {page: first && PAGES.includes(first) ? first : 'summary'};
  });
  const go = useCallback((page: Page, sub?: SubPage) => setPlace({page, sub}), []);
  const value = useMemo(() => ({...place, go}), [go, place]);
  return <Context value={value}>{children}</Context>;
}

export function useNavigation(): Navigation {
  const b = use(Context);
  if (!b) throw new Error('NavigationProvider is missing');
  return b;
}
