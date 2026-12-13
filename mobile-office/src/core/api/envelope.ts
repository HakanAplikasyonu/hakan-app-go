/**
 * Response envelope of the Go API; the parsing is shared with the mükellef
 * app (@hakan/mobile-core, #295). Pure (no React Native imports) so
 * `node --test` can run it.
 */
import { createErrorMessage } from '@hakan/mobile-core/api/envelope';

import type { components } from './schema';

export { ApiError, isApiError, unwrap, type ErrorDetail } from '@hakan/mobile-core/api/envelope';

export type Schemas = components['schemas'];

/** Turkish, user-facing message for an error (codes the screens can hit). */
export const errorMessage = createErrorMessage({
  NO_TENANT_MEMBERSHIP: 'Bu ofise erişiminiz yok.',
  ORGANIZATION_SUSPENDED: 'Bu ofisin hesabı askıya alınmış.',
  ORGANIZATION_ACCESS_EXPIRED: 'Bu ofisin erişim süresi dolmuş.',
  PERMISSION_DENIED: 'Bu işlem için yetkiniz yok.',
  ALREADY_APPROVED: 'Bu düzenleme zaten onaylandı.',
  FORBIDDEN: 'Bu işlem için yetkiniz yok.',
  RECENTLY_REMINDED: 'Bu isteğe az önce hatırlatma gitti. Birkaç dakika sonra yeniden deneyin.',
  DOC_REQUEST_CHANNELS_DISABLED: 'SMS ve e-posta ile gönderim ofis ayarlarında kapalı. Yalnızca uygulama bildirimi gider.',
  TASK_CLOSED: 'Bu istek kapanmış; hatırlatma gönderilemez.',
  TASK_NOT_SUBMITTED: 'Mükellef henüz belge göndermedi.',
  TAX_CERTIFICATE_OFF: 'Vergi levhasından okuma ofis ayarlarında kapalı.',
  HELPER_DISABLED: 'SGK yardımcısı ofis ayarlarında kapalı.',
  SGK_TASK_OPEN: 'Bu işyeri için zaten açık bir SGK isteği var.',
  SGK_NO_WORKPLACE: 'Seçilen mükelleflerin SGK girişi ofis bilgisayarında kayıtlı değil.',
  CAPTCHA_EXPIRED: 'Güvenlik kodunun süresi doldu; görev bitti. Yeniden isteyin.',
  CAPTCHA_ANSWERED: 'Bu kod zaten gönderildi.',
});
