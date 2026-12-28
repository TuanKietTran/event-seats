package httpapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// site is the tenant a request is for.
type site struct {
	tenant registration.Tenant
	store  *registration.Store
	// auth is the tenant's own login; nil on the main site, where only the
	// owner signs in.
	auth *adminauth.Auth
	// base is the path the tenant's pages live under: "" or "/t/slug".
	base string
}

type siteKey struct{}

// site returns the tenant of the request. Routes without withSite have none,
// and asking there is a programming error.
func (h *handler) site(r *http.Request) site {
	return r.Context().Value(siteKey{}).(site)
}

// db is the store of the request's tenant. Handlers have no other store.
func (h *handler) db(r *http.Request) *registration.Store { return h.site(r).store }

// withMainSite serves the root address.
func (h *handler) withMainSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := site{tenant: registration.Tenant{ID: registration.MainTenant}}
		if h.stores != nil {
			s.store = h.stores.For(registration.MainTenant)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), siteKey{}, s)))
	})
}

// withTenantSite serves /api/t/{tenant}. An unknown and a paused tenant look
// the same.
func (h *handler) withTenantSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.stores == nil {
			writeError(w, http.StatusNotFound, "not_found", "tenant not found")
			return
		}
		t, err := h.stores.TenantBySlug(r.Context(), chi.URLParam(r, "tenant"))
		if err != nil {
			writeStoreError(w, "find tenant", err)
			return
		}
		s := site{tenant: t, store: h.stores.For(t.ID), base: "/t/" + t.Slug}
		if h.admin.auth != nil {
			s.auth = h.admin.auth.Realm(t.Slug, t.PasswordHash, "/api"+s.base)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), siteKey{}, s)))
	})
}

// getTenant tells the web app whose site it shows and every look it may need.
func (h *handler) getTenant(w http.ResponseWriter, r *http.Request) {
	t := h.site(r).tenant
	if t.Slug == "" {
		var err error
		if t, err = h.stores.TenantBySlug(r.Context(), "main"); err != nil {
			writeStoreError(w, "find tenant", err)
			return
		}
	}
	looks, err := h.db(r).Looks(r.Context())
	if err != nil {
		writeStoreError(w, "list looks", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slug": t.Slug, "name": t.Name, "look": t.Look, "looks": looks})
}

func (h *handler) listTenants(w http.ResponseWriter, r *http.Request) {
	tenants, err := h.stores.Tenants(r.Context())
	if err != nil {
		writeStoreError(w, "list tenants", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func (h *handler) createTenant(w http.ResponseWriter, r *http.Request) {
	var req registration.NewTenant
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	t, err := h.stores.CreateTenant(r.Context(), req)
	if err != nil {
		writeStoreError(w, "create tenant", err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *handler) updateTenant(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r, "tenantID")
	if !ok {
		return
	}
	var patch registration.TenantPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	t, err := h.stores.UpdateTenant(r.Context(), id, patch)
	if err != nil {
		writeStoreError(w, "update tenant", err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
