package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

func TestAPIErrorDoesNotLeakInternals(t *testing.T) {
	gr := schema.GroupResource{Group: "velero.io", Resource: "backups"}
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantIn     string
		notIn      string
	}{
		{"not found", fmt.Errorf("failed to get backup: %w", apierrors.NewNotFound(gr, "b1")), 404, "not found", ""},
		{"exists", apierrors.NewAlreadyExists(gr, "b1"), 409, "already exists", ""},
		{"invalid keeps validation message", apierrors.NewInvalid(schema.GroupKind{Group: "velero.io", Kind: "Backup"}, "b1",
			field.ErrorList{field.Invalid(field.NewPath("spec", "ttl"), "x", "bad duration")}), 400, "bad duration", ""},
		{"forbidden hides SA name", apierrors.NewForbidden(gr, "b1", errors.New(`User "system:serviceaccount:velero:velero-dashboard" cannot create`)), 403, "not allowed", "serviceaccount"},
		{"other errors are generic", errors.New("dial tcp 10.0.0.12:6443: connect: connection refused"), 500, "Failed to do it", "10.0.0.12"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/", func(c *fiber.Ctx) error { return apiError(c, tt.err, "Failed to do it") })
			resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(resp.Body)
			var body map[string]string
			_ = json.Unmarshal(raw, &body)
			if resp.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if !strings.Contains(body["error"], tt.wantIn) {
				t.Errorf("error %q should contain %q", body["error"], tt.wantIn)
			}
			if tt.notIn != "" && strings.Contains(string(raw), tt.notIn) {
				t.Errorf("response leaks %q: %s", tt.notIn, raw)
			}
		})
	}
}
