package gammaext

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestGetAllEventsOffsetPagination(t *testing.T) {
	t.Parallel()

	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/events" {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("limit"); got != "2" {
			t.Errorf("limit = %q, want 2", got)
		}
		off := r.URL.Query().Get("offset")
		offsets = append(offsets, off)
		switch off {
		case "0":
			_, _ = w.Write([]byte(`[{"id":"1","title":"E1"},{"id":"2","title":"E2"}]`))
		case "2":
			_, _ = w.Write([]byte(`[{"id":"3","title":"E3"}]`))
		default:
			t.Errorf("unexpected offset %q", off)
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()

	c := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
	events, err := c.GetAllEvents(&EventsRequest{
		Limit:  ptrOf(int32(2)),
		Active: ptrOf(true),
	})
	if err != nil {
		t.Fatalf("GetAllEvents: %v", err)
	}
	if !reflect.DeepEqual(offsets, []string{"0", "2"}) {
		t.Fatalf("offsets = %v, want [0 2]", offsets)
	}
	if len(events) != 3 || events[0].ID != "1" || events[1].ID != "2" || events[2].ID != "3" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestGetAllEventsHandlesNilRequestAndEmptyPage(t *testing.T) {
	t.Parallel()

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if got := r.URL.Query().Get("limit"); got != "100" {
			t.Errorf("default limit = %q, want 100", got)
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
	events, err := c.GetAllEvents(nil)
	if err != nil {
		t.Fatalf("GetAllEvents(nil): %v", err)
	}
	if calls != 1 || len(events) != 0 {
		t.Fatalf("calls=%d len(events)=%d, want 1 and 0", calls, len(events))
	}
}
