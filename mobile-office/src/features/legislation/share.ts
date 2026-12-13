import { useCallback, useState } from 'react';
import { Share } from 'react-native';

import { errorMessage } from '@/core/api/envelope';
import { useAuth, useOrganization } from '@/core/auth/auth-provider';
import { env } from '@/core/config/env';
import { publicPostUrl } from '@/core/config/web-url';

import { countLegislationShare, fetchLegislationPost } from './api';
import { shareText } from './format';

/**
 * Paylaşımı telefonun paylaş menüsüyle gönderir (#1167, mobil): ofisin
 * başlığı ve notu, herkese açık sayfanın bağlantısı ve ofis adı. Alıcıyı ve
 * uygulamayı (WhatsApp…) kullanıcı seçer. Gönderilince paylaşım sayacı artar.
 */
export function useSharePost() {
  const org = useOrganization();
  const { office } = useAuth();
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const share = useCallback(
    async (postUuid: string) => {
      setBusy(postUuid);
      setError(null);
      try {
        const post = await fetchLegislationPost(org, postUuid);
        const url = post.status === 'published' ? publicPostUrl(env.webUrl, org, post.uuid) : '';
        const message = shareText(post, url, office?.organization.name ?? '');
        const res = await Share.share({ message, title: post.title });
        if (res.action === Share.sharedAction) void countLegislationShare(org, post.uuid);
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setBusy(null);
      }
    },
    [org, office],
  );

  return { share, busy, error };
}
