package data

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientGetErrorShapesAndClose(t *testing.T) {
	t.Parallel()

	c, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.Close()
	(*Client)(nil).Close()

	cases := []struct {
		name       string
		status     int
		body       string
		wantSubstr string
	}{
		{
			name:       "json_error_without_code",
			status:     http.StatusBadRequest,
			body:       `{"error":"invalid parameter"}`,
			wantSubstr: "status 400: invalid parameter",
		},
		{
			name:       "plain_text_truncated",
			status:     http.StatusInternalServerError,
			body:       strings.Repeat("x", 600),
			wantSubstr: "...",
		},
		{
			name:       "empty_error_body",
			status:     http.StatusServiceUnavailable,
			body:       "",
			wantSubstr: "status 503",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			cl := &Client{host: srv.URL, http: srv.Client(), pageLimit: defaultPageLimit}
			var out map[string]any
			err := cl.get("/v2/positions", nil, &out)
			if err == nil || !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("err = %v, want substring %q", err, tc.wantSubstr)
			}
		})
	}
}
