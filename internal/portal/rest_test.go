package portal

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

const fastifyRouteMissing = `{"message":"Route POST:/rest/v1/projects/my-app/branches/feat%2Fx/builds not found",` +
	`"error":"Not Found","statusCode":404}`

func TestCheckResponse_ReasonWithStatusPhraseIsUntagged(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status   int
		sentinel error
		message  string
	}{
		{http.StatusNotFound, ErrNotFound, ErrNotFound.Error()},
		{http.StatusForbidden, ErrPermissionDenied, ErrPermissionDenied.Error()},
	}

	for _, tt := range tests {
		body := `{"error":{"code":"X","reason":"project_not_found","message":"` + http.StatusText(tt.status) + `"}}`
		err := checkResponse(tt.status, []byte(body))

		var apiErr *APIError
		if errors.As(err, &apiErr) {
			t.Errorf("%d: a status phrase is not a public message, got *APIError %q", tt.status, err)
		}

		if !errors.Is(err, tt.sentinel) || err.Error() != tt.message {
			t.Errorf("%d: got %v, want %q matching %v", tt.status, err, tt.message, tt.sentinel)
		}

		if !IsUntaggedNotFound(err) && tt.status == http.StatusNotFound {
			t.Errorf("%d: a 404 with no public message keeps the verb's not-found text", tt.status)
		}
	}
}

func TestWithContext(t *testing.T) {
	t.Parallel()

	apiErr := &APIError{Status: http.StatusNotFound, Reason: "project_archived", Message: "The Project p is archived."}
	if got := withContext(apiErr, "getting project %q", "p"); got != error(apiErr) {
		t.Errorf("an *APIError takes no context, got %q", got)
	}

	if got := withContext(ErrNotFound, "getting project %q", "p"); got.Error() != `getting project "p": resource not found` ||
		!errors.Is(got, ErrNotFound) {
		t.Errorf("another error takes the context, got %q", got)
	}
}

func TestRouteMissingError(t *testing.T) {
	t.Parallel()

	err := routeMissingError([]byte(fastifyRouteMissing))
	if !errors.Is(err, ErrPortalUnsupported) {
		t.Fatalf("expected ErrPortalUnsupported, got %v", err)
	}

	if !strings.Contains(err.Error(), "Route POST:/rest/v1/projects/my-app/branches/feat%2Fx/builds not found") ||
		!strings.Contains(err.Error(), "upgrade the portal") {
		t.Fatalf("message should name the route and the remedy: %q", err.Error())
	}

	for name, body := range map[string]string{
		"portal envelope": `{"error":{"code":"NOT_FOUND","reason":"project_not_found","message":"Not Found"}}`,
		"plain text":      `not found`,
		"other message":   `{"message":"gone","error":"Not Found","statusCode":404}`,
	} {
		if err := routeMissingError([]byte(body)); err != nil {
			t.Errorf("%s: expected nil, got %v", name, err)
		}
	}
}

func contractReasons(node any, into map[string]bool) {
	switch n := node.(type) {
	case map[string]any:
		for k, v := range n {
			if list, ok := v.([]any); ok && k == "x-krci-reasons" {
				for _, r := range list {
					into[r.(string)] = true
				}

				continue
			}

			contractReasons(v, into)
		}
	case []any:
		for _, v := range n {
			contractReasons(v, into)
		}
	}
}

func TestReasonTables_AreTagsOfTheContractCopy(t *testing.T) {
	t.Parallel()

	tags := map[string]bool{}
	contractReasons(readSpec(t), tags)

	if len(tags) == 0 {
		t.Fatal("contract copy has no x-krci-reasons")
	}

	for name, table := range map[string]reasonTable{
		"build": buildReasons, "start": startReasons, "branch create": branchCreateReasons,
		"rerun": rerunReasons, "deploy": deployReasons,
	} {
		for reason := range table {
			if !tags[reason] {
				t.Errorf("%s reason %q is not a tag of the contract copy", name, reason)
			}
		}
	}
}

func TestCheckResponse_RouteMissingIsPortalUnsupported(t *testing.T) {
	t.Parallel()

	if err := checkResponse(http.StatusNotFound, []byte(fastifyRouteMissing)); !errors.Is(err, ErrPortalUnsupported) {
		t.Fatalf("expected ErrPortalUnsupported, got %v", err)
	}

	if err := checkResponse(http.StatusNotFound, []byte(`{}`)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCheckResponse_AuthStatuses(t *testing.T) {
	t.Parallel()

	if err := checkResponse(http.StatusUnauthorized, nil); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("401: expected ErrUnauthorized, got %v", err)
	}

	if err := checkResponse(http.StatusForbidden, nil); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("403: expected ErrPermissionDenied, got %v", err)
	}
}

func TestCheckResponse_GatewayStatuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status   int
		body     string
		contains string
	}{
		{http.StatusBadGateway, ``, http.StatusText(http.StatusBadGateway)},
		{http.StatusServiceUnavailable, `{"error":{"code":"SERVICE_UNAVAILABLE","message":"Dependency-Track integration is not configured"}}`, "Dependency-Track integration is not configured"},
		{http.StatusGatewayTimeout, `{"error":{"code":"GATEWAY_TIMEOUT","message":"Gateway Timeout"}}`, "Gateway Timeout"},
		{http.StatusGatewayTimeout, `<html>bad gateway page</html>`, http.StatusText(http.StatusGatewayTimeout)},
	}

	for _, tc := range cases {
		err := checkResponse(tc.status, []byte(tc.body))
		if !errors.Is(err, ErrUpstreamUnavailable) || !strings.Contains(err.Error(), tc.contains) {
			t.Errorf("status %d: got %v", tc.status, err)
		}
	}
}

func TestPlatformStatusError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status   int
		body     string
		sentinel error
		contains string
	}{
		{http.StatusBadRequest, `{"error":{"code":"BAD_REQUEST","message":"Bad Request"}}`, ErrPlatformReject, "Bad Request"},
		{http.StatusConflict, ``, ErrPlatformReject, http.StatusText(http.StatusConflict)},
		{http.StatusUnprocessableEntity, ``, ErrPlatformReject, http.StatusText(http.StatusUnprocessableEntity)},
		{http.StatusInternalServerError, `boom`, ErrUpstreamUnavailable, "boom"},
	}

	for _, tc := range cases {
		err := platformStatusError(tc.status, []byte(tc.body))
		if !errors.Is(err, tc.sentinel) || !strings.Contains(err.Error(), tc.contains) {
			t.Errorf("status %d: got %v", tc.status, err)
		}
	}

	long := strings.Repeat("x", maxErrorBodyLen+1)

	for name, tc := range map[string]struct {
		body, want string
	}{
		"envelope with the status phrase": {
			`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Internal Server Error"}}`, "Internal Server Error",
		},
		"envelope with a message": {
			`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"The Kubernetes API is unavailable"}}`,
			"The Kubernetes API is unavailable",
		},
		"envelope with no message": {`{"error":{"code":"INTERNAL_SERVER_ERROR"}}`, "Internal Server Error"},
		"envelope with a reason":   {errorBody("INTERNAL_SERVER_ERROR", "list_truncated"), "Internal Server Error"},
		"not JSON":                 {`<html>oops</html>`, "<html>oops</html>"},
		"JSON that is not the envelope": {
			`{"statusCode":500,"error":"Internal Server Error","message":"boom"}`,
			`{"statusCode":500,"error":"Internal Server Error","message":"boom"}`,
		},
		"long body that is not the envelope": {long, long[:maxErrorBodyLen] + "..."},
		"empty":                              {``, ``},
	} {
		err := platformStatusError(http.StatusInternalServerError, []byte(tc.body))
		if !errors.Is(err, ErrUpstreamUnavailable) || err.Error() != "upstream service unavailable: "+tc.want {
			t.Errorf("500 %s: got %v, want %q", name, err, "upstream service unavailable: "+tc.want)
		}

		err = checkResponse(http.StatusInternalServerError, []byte(tc.body))
		if err == nil || err.Error() != "portal returned HTTP 500: "+tc.want {
			t.Errorf("checkResponse 500 %s: got %v, want %q", name, err, "portal returned HTTP 500: "+tc.want)
		}
	}

	for _, status := range []int{
		http.StatusOK, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout,
	} {
		if err := platformStatusError(status, nil); err != nil {
			t.Errorf("status %d: expected nil, got %v", status, err)
		}
	}
}
