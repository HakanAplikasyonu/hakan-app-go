package officesite

import (
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// Module mounts the routes. Every member reads the site (settings read);
// changing and publishing it is the settings writer's. The live site and
// its logo are public.
type Module struct{ H *Handler }

// Name implements module.Module.
func (Module) Name() string { return "officesite" }

// Routes implements module.Module.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	r.Tenant("GET /v1/tenant/site", rbac.PermTenantSettingsRead, h.Get)
	r.Tenant("PUT /v1/tenant/site", rbac.PermTenantSettingsWrite, h.Save)
	r.Tenant("POST /v1/tenant/site/publish", rbac.PermTenantSettingsWrite, h.Publish)
	r.Tenant("DELETE /v1/tenant/site/publish", rbac.PermTenantSettingsWrite, h.Unpublish)
	r.Tenant("PUT /v1/tenant/site/logo", rbac.PermTenantSettingsWrite, h.UploadLogo)
	r.Tenant("DELETE /v1/tenant/site/logo", rbac.PermTenantSettingsWrite, h.DeleteLogo)
	r.Public("GET /v1/public/sites/{subdomain}", h.Public)
	r.Public("GET /v1/public/sites/{subdomain}/logo", h.PublicLogo)
	// Site images, "Mükellefimiz olun" applications (#1167).
	r.Tenant("POST /v1/tenant/site/images", rbac.PermTenantSettingsWrite, h.UploadImage)
	r.Tenant("GET /v1/tenant/site/images/{imageUuid}", rbac.PermTenantSettingsRead, h.TenantImage)
	r.Tenant("GET /v1/tenant/site/applications", rbac.PermTenantSettingsRead, h.Applications)
	r.Tenant("PATCH /v1/tenant/site/applications/{applicationUuid}", rbac.PermTenantSettingsWrite, h.ApplicationStatus)
	r.Public("GET /v1/public/sites/{subdomain}/images/{imageUuid}", h.PublicImage)
	r.Public("POST /v1/public/sites/{subdomain}/applications", h.Apply)
}
