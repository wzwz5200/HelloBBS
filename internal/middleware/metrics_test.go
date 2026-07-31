package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
)

func TestMetricsRecordsRequest(t *testing.T) {
	app := fiber.New()
	app.Use(Metrics())
	app.Get("/hello", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	got := testutil.ToFloat64(httpRequestsTotal.WithLabelValues("GET", "/hello", "200"))
	if got != 1 {
		t.Errorf("http_requests_total = %v, want 1", got)
	}
	durHist := httpRequestDuration.WithLabelValues("GET", "/hello").(prometheus.Histogram)
	var pb dto.Metric
	if err := durHist.Write(&pb); err != nil {
		t.Fatalf("直方图写入失败: %v", err)
	}
	if pb.Histogram.GetSampleCount() != 1 {
		t.Errorf("http_request_duration_seconds sample count = %d, want 1", pb.Histogram.GetSampleCount())
	}
}
