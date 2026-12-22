// Copyright 2026 Canonical Ltd
// SPDX-License-Identifier: AGPL-3.0-only

package handler

import (
	"crypto/subtle"
	"net/http"
)

// BasicAuthMiddleware protects a handler with HTTP Basic Authentication.
// If both credentials are empty, it leaves the handler unprotected.
func BasicAuthMiddleware(username, password string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if username == "" && password == "" {
			return next
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			providedUsername, providedPassword, ok := r.BasicAuth()
			usernameMatches := subtle.ConstantTimeCompare([]byte(providedUsername), []byte(username)) == 1
			passwordMatches := subtle.ConstantTimeCompare([]byte(providedPassword), []byte(password)) == 1
			if !ok || !usernameMatches || !passwordMatches {
				w.Header().Set("WWW-Authenticate", `Basic realm="SAML Provider", charset="UTF-8"`)
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
