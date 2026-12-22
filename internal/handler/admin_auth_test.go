// Copyright 2026 Canonical Ltd
// SPDX-License-Identifier: AGPL-3.0-only

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/canonical/identity-saml-provider/internal/logging"
	"github.com/go-chi/chi/v5"
)

func TestAdminBasicAuth(t *testing.T) {
	tests := []struct {
		name              string
		username          string
		password          string
		setCredentials    bool
		wantStatus        int
		wantNextCalled    bool
		wantAuthChallenge bool
	}{
		{
			name:              "missing credentials",
			wantStatus:        http.StatusUnauthorized,
			wantAuthChallenge: true,
		},
		{
			name:              "wrong username",
			username:          "other",
			password:          "correct-password",
			setCredentials:    true,
			wantStatus:        http.StatusUnauthorized,
			wantAuthChallenge: true,
		},
		{
			name:              "wrong password",
			username:          "operator",
			password:          "wrong-password",
			setCredentials:    true,
			wantStatus:        http.StatusUnauthorized,
			wantAuthChallenge: true,
		},
		{
			name:           "valid credentials",
			username:       "operator",
			password:       "correct-password",
			setCredentials: true,
			wantStatus:     http.StatusNoContent,
			wantNextCalled: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, "/admin/service-providers", nil)
			if tc.setCredentials {
				req.SetBasicAuth(tc.username, tc.password)
			}
			rec := httptest.NewRecorder()

			BasicAuthMiddleware("operator", "correct-password")(next).ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if nextCalled != tc.wantNextCalled {
				t.Errorf("next called = %t, want %t", nextCalled, tc.wantNextCalled)
			}
			if tc.wantAuthChallenge && rec.Header().Get("WWW-Authenticate") == "" {
				t.Error("missing WWW-Authenticate challenge")
			}
		})
	}
}

func TestBasicAuthMiddlewareWithoutCredentialsPassesThrough(t *testing.T) {
	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	BasicAuthMiddleware("", "")(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !nextCalled {
		t.Error("next handler was not called")
	}
}

func TestRegisterRoutesAppliesBasicAuthOnlyToAdminRoutes(t *testing.T) {
	handlers := NewHandlers(
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		HandlerConfig{
			AdminUsername: "operator",
			AdminPassword: "correct-password",
		},
		logging.NewNopLogger(),
		nil,
	)
	router := chi.NewRouter()
	handlers.RegisterRoutes(router)

	tests := []struct {
		path       string
		wantStatus int
	}{
		{path: "/admin/service-providers", wantStatus: http.StatusUnauthorized},
		{path: "/saml/callback", wantStatus: http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
		})
	}
}
