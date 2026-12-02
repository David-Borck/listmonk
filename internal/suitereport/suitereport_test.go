package suitereport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFormatting(t *testing.T) {
	opens := 400
	for _, c := range [][2]string{
		{Count(1000), "1.000"},
		{Count((*int)(nil)), "–"},
		{Rate(997, 1000), "99,70 %"},
		{Rate(&opens, 997), "40,12 %"},
		{Rate(1, 0), "–"},
		{Rate((*int)(nil), 997), "–"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/reports/14.json":
			w.Write([]byte(`{"campaign":{"id":14,"started_at":"2026-11-28T09:00:00.5+01:00"},"total":{"sent":1000,"uniqueOpens":null,"bounces":{"blockedComplaints":1,"complaints":2}}}`))
		case "/reports/15.json":
			http.Error(w, "no", http.StatusNotFound)
		default:
			http.Error(w, "down", http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	var r Report
	if found, err := Get(srv.URL+"/", "/reports/14.json", &r); !found || err != nil {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if r.Campaign.ID != 14 || r.Campaign.StartedAt.Day() != 28 || r.Total.Sent != 1000 || r.Total.UniqueOpens != nil || r.Total.Bounces.NewComplaints() != 1 {
		t.Errorf("decoded %+v", r)
	}
	if found, err := Get(srv.URL, "/reports/15.json", &r); found || err != nil {
		t.Errorf("404: found=%v err=%v", found, err)
	}
	if _, err := Get(srv.URL, "/reports.json", &r); err == nil {
		t.Error("a 502 must be an error")
	}
}
