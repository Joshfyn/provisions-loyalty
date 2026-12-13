package service

import (
	"net/http"
	"testing"
)

func TestHealth(t *testing.T) {
	requireDB(t)

	t.Run("reports database up", func(t *testing.T) {
		status, body := doJSONWith(t, http.MethodGet, "/health", nil, nil)
		if status != http.StatusOK || body["db"] != "up" {
			t.Fatalf("health = %d %v, want 200 with db up", status, body)
		}
	})
}
