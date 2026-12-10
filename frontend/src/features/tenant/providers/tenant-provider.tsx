"use client";

import { useQuery } from "@tanstack/react-query";
import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useRef,
  type ReactNode,
} from "react";

import { TenantAccessCard } from "@/features/tenant/components/tenant-access-card";
import { denyReasonFromError } from "@/features/tenant/lib/access";
import {
  tenantContextQuery,
  type TenantContextResponse,
} from "@/features/tenant/services/tenant.service";
import { rememberLastOrg } from "@/lib/auth/last-org";
import { findOrganization, type AuthOrganization } from "@/lib/auth/types";
import { useAuth } from "@/providers/auth-provider";
import { useLocale } from "@/providers/locale-provider";
import { ScopedPermissionProvider } from "@/providers/permission-provider";

export type TenantScope = {
  /** Slug from the URL; sent as `X-Organization` by `tenantRequest`. */
  slug: string;
  organization: {
    uuid: string;
    slug: string;
    name: string;
    logoUrl?: string;
    status: string;
    accessEndsAt: string | null;
  };
  role: { key: string; name: string };
  /** `tenant.*` permissions of the membership in this organization. */
  permissions: string[];
  /** False while the API check is still in flight (cached membership shown). */
  verified: boolean;
};

const TenantContext = createContext<TenantScope | null>(null);

/**
 * Oturumun kişisel izinleri (sunucudaki withSessionBaseline): her oturum açmış
 * kullanıcının kendi bildirim kutusu. Ofis kabuğunda izin seti üyeliğe göre
 * değiştirildiği için bunlar düşüyor, üst çubuktaki bildirim zili hiç
 * görünmüyordu.
 */
const SESSION_PERMISSIONS = ["auth.session", "notifications.read"];

function scopeFromMembership(slug: string, m: AuthOrganization): TenantScope {
  return {
    slug,
    organization: {
      uuid: m.uuid,
      slug: m.slug,
      name: m.name,
      logoUrl: m.logoUrl,
      status: m.status,
      accessEndsAt: m.accessEndsAt,
    },
    role: m.role,
    permissions: m.permissions,
    verified: false,
  };
}

function scopeFromContext(
  slug: string,
  ctx: TenantContextResponse,
  m: AuthOrganization | undefined,
): TenantScope {
  return {
    slug,
    organization: {
      uuid: ctx.organization.uuid,
      slug: ctx.organization.slug,
      name: ctx.organization.name,
      logoUrl: m?.logoUrl,
      status: ctx.organization.status,
      accessEndsAt: ctx.organization.access_ends_at ?? null,
    },
    role: {
      key: ctx.role,
      // /tenant/context only carries the key; reuse the display name from
      // /me when it still matches.
      name: m && m.role.key === ctx.role ? m.role.name : ctx.role,
    },
    permissions: ctx.permissions ?? [],
    verified: true,
  };
}

/** Returns the previous value while the new one has the same JSON content. */
function useStableValue<T>(value: T): T {
  const key = JSON.stringify(value);
  // eslint-disable-next-line react-hooks/exhaustive-deps -- keyed by content
  return useMemo(() => value, [key]);
}

function TenantLoader() {
  const { t } = useLocale();
  return (
    <div className="text-muted-foreground flex min-h-svh items-center justify-center text-sm">
      {t("common.loading")}
    </div>
  );
}

/**
 * Resolves the organization of a `/t/{slug}` page and gates it.
 *
 * Renders at once from the cached `/me` membership (no loader on navigation),
 * while `GET /v1/tenant/context` re-checks membership, status and access
 * window on the server. That answer wins: a 403 replaces the page with an
 * explanation card, and its permission list feeds `usePermission()` for
 * everything below (sidebar, buttons, guards).
 */
export function TenantProvider({
  slug,
  children,
}: {
  slug: string;
  children: ReactNode;
}) {
  const { user, hydrateProfile } = useAuth();
  const membership = findOrganization(user, slug);

  // Keyed by the slug only: /me arriving or refreshing (a new user object,
  // same account) must not restart the check and flip the page back to the
  // cached membership.
  const query = useQuery(tenantContextQuery(slug));

  // The cached /me is stale when the server disagrees with it (membership
  // added, role changed): refresh once so the switcher and nav catch up.
  const refreshedFor = useRef<string | null>(null);
  const ctx = query.data;
  useEffect(() => {
    if (!ctx) return;
    const serverPerms = [...(ctx.permissions ?? [])].sort().join(",");
    const stale =
      !membership ||
      membership.role.key !== ctx.role ||
      [...membership.permissions].sort().join(",") !== serverPerms;
    const key = `${slug}:${ctx.role}:${serverPerms}`;
    if (stale && refreshedFor.current !== key) {
      refreshedFor.current = key;
      void hydrateProfile();
    }
  }, [ctx, membership, slug, hydrateProfile]);

  const nextScope = useMemo<TenantScope | null>(() => {
    if (ctx) return scopeFromContext(slug, ctx, membership);
    if (membership) return scopeFromMembership(slug, membership);
    return null;
  }, [ctx, membership, slug]);
  // Same content, same object: a refreshed /me (new user object) or the
  // server confirming the cached membership does not re-render every
  // useTenant() consumer.
  const scope = useStableValue(nextScope);

  // Son açılan ofis bu tarayıcıda hatırlanır (#890 B): girişte buraya dönülür.
  // Yalnızca sunucu ofisi açınca (erişimi kapalı ofis hatırlanmaz).
  const openedSlug = ctx && !query.error ? ctx.organization.slug : null;
  useEffect(() => {
    if (openedSlug) rememberLastOrg(openedSlug);
  }, [openedSlug]);

  // İzin ve rol listeleri içeriğe göre sabit tutulur: önbellekteki üyelik
  // ile sunucunun yanıtı aynıysa (/tenant/context gelince) usePermission
  // kullanan her şey yeniden çizilmez, düğmeler yerinden oynamaz.
  const roleKey = scope?.role.key ?? "";
  const roles = useMemo(() => (roleKey ? [roleKey] : []), [roleKey]);
  const globalPermissions = user?.permissions;
  const permissionKey = useMemo(() => {
    const own = scope?.permissions ?? [];
    const extra = SESSION_PERMISSIONS.filter(
      (p) => globalPermissions?.includes(p) && !own.includes(p),
    );
    return [...own, ...extra].sort().join("\n");
  }, [scope, globalPermissions]);
  const permissions = useMemo(
    () => (permissionKey ? permissionKey.split("\n") : []),
    [permissionKey],
  );

  if (query.error) {
    return (
      <TenantAccessCard
        reason={denyReasonFromError(query.error)}
        slug={slug}
        onRetry={() => void query.refetch()}
      />
    );
  }

  if (!scope) return <TenantLoader />;

  return (
    <TenantContext.Provider value={scope}>
      <ScopedPermissionProvider permissions={permissions} roles={roles}>
        {children}
      </ScopedPermissionProvider>
    </TenantContext.Provider>
  );
}

/** Current organization of the tenant shell. */
export function useTenant(): TenantScope {
  const ctx = useContext(TenantContext);
  if (!ctx) throw new Error("useTenant must be used within TenantProvider");
  return ctx;
}

/** Same as useTenant, but null outside the tenant shell. */
export function useOptionalTenant(): TenantScope | null {
  return useContext(TenantContext);
}
