package portal

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestProjectService_defaultBranch(t *testing.T) {
	t.Parallel()

	errMissingProject := errors.New("missing project")
	errMissingBranch := errors.New("missing branch")

	cases := []struct {
		name    string
		status  int
		body    string
		want    string
		wantErr error
	}{
		{name: "default branch", status: http.StatusOK, body: projectBody(`"main"`), want: "main"},
		{name: "null default branch", status: http.StatusOK, body: projectBody(`null`), wantErr: errMissingBranch},
		{name: "empty default branch", status: http.StatusOK, body: projectBody(`""`), wantErr: errMissingBranch},
		{name: "untagged 404", status: http.StatusNotFound, body: `not found`, wantErr: errMissingProject},
		{
			name:    "tagged 404 keeps the Portal error",
			status:  http.StatusNotFound,
			body:    scaProjectNotFound,
			wantErr: ErrNotFound,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})
			defer closer()

			got, err := NewProjectService(client, "edp").defaultBranch(
				context.Background(), "my-app", errMissingProject, errMissingBranch)

			if tt.wantErr == nil {
				if err != nil || got != tt.want {
					t.Fatalf("got (%q, %v), want (%q, nil)", got, err, tt.want)
				}

				return
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErr == ErrNotFound && (errors.Is(err, errMissingProject) || errors.Is(err, errMissingBranch)) {
				t.Fatalf("tagged 404 replaced: %v", err)
			}
		})
	}
}
