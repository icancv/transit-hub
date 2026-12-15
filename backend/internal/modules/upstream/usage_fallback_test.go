package upstream

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestUsageStatsFallback(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		status    int
		usage     string
		wantCalls int32
		wantCost  float64
		wantError string
	}{
		{"dashboard", 200, "", 0, 4, ""},
		{"missing", 404, `{"total_actual_cost":3,"actual_cost":1}`, 1, 3, ""},
		{"unavailable", 503, `{"actual_cost":"2"}`, 1, 2, ""},
		{"zero", 500, `{"total_actual_cost":0,"actual_cost":5}`, 1, 0, ""},
		{"invalid", 404, `{}`, 1, 0, ErrorRequest},
		{"both unavailable", 503, "", 1, 0, ErrorRequest},
		{"unauthorized", 401, "", 0, 0, ErrorAuth},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch request.URL.Path {
				case "/api/v1/auth/me":
					fmt.Fprint(writer, `{"data":{"balance":7}}`)
				case "/api/v1/usage/dashboard/stats":
					writer.WriteHeader(scenario.status)
					if scenario.status != 401 {
						fmt.Fprint(writer, `{"data":{"total_actual_cost":8,"today_actual_cost":4}}`)
					}
				case "/api/v1/usage/stats":
					calls.Add(1)
					query := request.URL.Query()
					if query.Get("period") != "today" || query.Get("timezone") != "Asia/Shanghai" {
						t.Error("expected Shanghai business day")
					}
					if scenario.usage == "" {
						writer.WriteHeader(503)
						fmt.Fprint(writer, `{}`)
						return
					}
					fmt.Fprintf(writer, `{"data":%s}`, scenario.usage)
				case "/api/v1/groups/available", "/api/v1/groups/rates":
					fmt.Fprint(writer, `{"data":[]}`)
				default:
					t.Errorf("unexpected route %s", request.URL.Path)
				}
			}))
			defer server.Close()
			service := NewPlatformService(NewHTTPClient(server.Client()))
			metrics, err := service.fetchSub2APIMetrics(Session{Platform: PlatformSub2API, BaseURL: server.URL, AccessToken: "fixture"})
			if calls.Load() != scenario.wantCalls {
				t.Fatalf("fallback calls: %d", calls.Load())
			}
			if scenario.wantError != "" {
				if errorKey(err) != scenario.wantError {
					t.Fatalf("error: %v", err)
				}
				return
			}
			if err != nil || metrics.TodayConsume.Value == nil || *metrics.TodayConsume.Value != scenario.wantCost {
				t.Fatalf("metrics=%+v err=%v", metrics, err)
			}
			if scenario.wantCalls > 0 && metrics.HistoryRecharge.Value != nil {
				t.Error("daily cost must not be used as lifetime cost")
			}
		})
	}
}
