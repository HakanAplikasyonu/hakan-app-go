import { Platform } from 'react-native';

import { api } from '@/core/api/client';
import { session } from '@/core/auth/session';
import { env } from '@/core/config/env';

import { createAsistanApi } from './client';

/** Uygulamanın oturumuna bağlı Asistan istemcisi. */
export const asistanApi = createAsistanApi({
  api,
  baseUrl: () => env.apiUrl,
  token: () => session.get()?.accessToken ?? null,
  // /auth/me isteği gerekirse oturumu tazeler (istemcinin ortak yenilemesi).
  refresh: () => api.get('/v1/auth/me').catch(() => undefined),
  appendFile:
    Platform.OS === 'web'
      ? async (form, file) => form.append('file', await (await fetch(file.uri)).blob(), file.name)
      : undefined,
});

export const asistanKeys = {
  all: (org: string) => ['asistan', org] as const,
  messages: (org: string) => ['asistan', org, 'messages'] as const,
  taxpayers: (org: string, q: string) => ['asistan', org, 'taxpayers', q] as const,
};
