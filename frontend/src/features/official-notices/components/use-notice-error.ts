import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import { noticeApiErrorKey } from "../lib/notice-form";

/** Uç hatasını kullanıcının okuyacağı metne çevirir. */
export function useNoticeError() {
  const { t } = useLocale();
  return (err: unknown) => {
    const key = isApiError(err) ? noticeApiErrorKey(err.code) : null;
    return t(key ?? "notices.api_failed");
  };
}
