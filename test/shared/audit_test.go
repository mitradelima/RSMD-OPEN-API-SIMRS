package shared_test

import (
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/middleware"
	"api-simrs/test/testutil"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestAuditRecordsEveryRequest(t *testing.T) {
	audit := &testutil.FakeAudit{}
	app := fiber.New(providers.FiberGlobalConfig(nil))
	app.Use(middleware.RequestID())
	v1 := app.Group("/api/v1", middleware.Audit(audit))
	v1.Get("/contoh", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"ok": true}) })

	for _, path := range []string{"/api/v1/contoh?kd=U0001", "/api/v1/tidak-ada"} {
		if _, err := app.Test(httptest.NewRequest("GET", path, nil), -1); err != nil {
			t.Fatal(err)
		}
	}

	entries := audit.All()
	if len(entries) != 2 {
		t.Fatalf("audit = %d entri, mau 2", len(entries))
	}
	if e := entries[0]; e.Path != "/api/v1/contoh" || e.Query != "kd=U0001" || e.Status != 200 || e.RequestID == "" {
		t.Fatalf("audit salah: %+v", e)
	}
	if e := entries[1]; e.Status != 404 {
		t.Fatalf("404 harus tercatat: %+v", e)
	}
}
