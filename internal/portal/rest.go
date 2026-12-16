package portal

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// maxErrorBodyLen bounds the portion of a portal error body that is echoed back
// to the user. Keeps stderr readable and avoids dumping long HTML error pages.
const maxErrorBodyLen = 200

const maxRequestIDLen = 128

func answerError(err error, header http.Header, body []byte, tags map[string]bool) error {
	reason, _ := parseErrorEnvelope(body)
	if !tags[reason] {
		reason = ""
	}

	return &AnswerError{Err: err, Reason: reason, RequestID: requestID(header)}
}

// requestID drops a value that is not short visible ASCII: the value is shown
// to the user.
func requestID(header http.Header) string {
	id := header.Get("X-Request-Id")
	if len(id) > maxRequestIDLen {
		return ""
	}

	for i := range len(id) {
		if id[i] < '!' || id[i] > '~' {
			return ""
		}
	}

	return id
}

// checkResponse returns nil only for HTTP 200: on a client from NewRestClient
// the response's JSON200 is then set, and callers read it without a nil check.
func checkResponse(statusCode int, body []byte) error {
	if statusCode == http.StatusOK {
		return nil
	}

	if err := apiError(statusCode, body); err != nil {
		return err
	}

	switch statusCode {
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return ErrPermissionDenied
	case http.StatusNotFound:
		if err := routeMissingError(body); err != nil {
			return err
		}

		return ErrNotFound
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return upstreamUnavailableError(statusCode, body)
	default:
		return fmt.Errorf("portal returned HTTP %d: %s", statusCode, errorBodyText(statusCode, body))
	}
}

func errorBodyText(statusCode int, body []byte) string {
	var env struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &env); err != nil || env.Error == nil {
		return truncateBody(body)
	}

	return cmp.Or(env.Error.Message, http.StatusText(statusCode))
}

// upstreamUnavailableError wraps ErrUpstreamUnavailable with the Portal's
// static envelope message, or the status phrase when the body is not the
// envelope (an ingress error page).
func upstreamUnavailableError(statusCode int, body []byte) error {
	_, message := parseErrorEnvelope(body)

	return fmt.Errorf("%w: %s", ErrUpstreamUnavailable, cmp.Or(message, http.StatusText(statusCode)))
}

// truncateBody shortens a server-provided byte body to maxErrorBodyLen ASCII
// characters, appending "..." when the body was cut. Shared by every caller
// that needs to surface a remote response body in an error message.
func truncateBody(b []byte) string {
	if len(b) <= maxErrorBodyLen {
		return string(b)
	}

	return string(b[:maxErrorBodyLen]) + "..."
}

// reasonError is one entry of a reasonTable: the sentinel callers match with
// errors.Is, and the message format. Format verbs are positional (%[1]s, …)
// over the args passed to checkReasonedResponse. format is the whole message
// when the Portal sends none; hint is appended to a Portal message. A hint
// without % skips fmt, which reports unused args.
type reasonError struct {
	sentinel error
	format   string
	hint     string
}

func (r reasonError) err(args ...any) error {
	return newRichErr(fmt.Sprintf(r.format, args...), r.sentinel)
}

func (r reasonError) apiErr(message string, args ...any) error {
	switch {
	case strings.Contains(r.hint, "%"):
		message += " " + fmt.Sprintf(r.hint, args...)
	case r.hint != "":
		message += " " + r.hint
	}

	return newRichErr(message, r.sentinel)
}

// reasonTable maps the stable `error.reason` tags one portal endpoint emits
// to the CLI error for each. Tags are unique across HTTP statuses; the
// status is not part of the key.
type reasonTable map[string]reasonError

// checkReasonedResponse maps a response from a create endpoint whose error
// bodies carry `error.reason`; 201 is success. args feed every reasonError
// format and hint.
func checkReasonedResponse(statusCode int, body []byte, reasons reasonTable, notFound reasonError, args ...any) error {
	if statusCode == http.StatusCreated {
		return nil
	}

	reason, message := parseErrorEnvelope(body)
	if r, ok := reasons[reason]; ok {
		if message != "" && message != http.StatusText(statusCode) {
			return r.apiErr(message, args...)
		}

		return r.err(args...)
	}

	if err := apiError(statusCode, body); err != nil {
		return err
	}

	if statusCode == http.StatusNotFound {
		if err := routeMissingError(body); err != nil {
			return err
		}

		if reason != "" {
			return newRichErr(fmt.Sprintf("portal answered %d %s with reason %s",
				statusCode, http.StatusText(statusCode), reason), ErrNotFound)
		}

		return notFound.err(args...)
	}

	if err := platformStatusError(statusCode, body); err != nil {
		return err
	}

	return checkResponse(statusCode, body)
}

// apiError returns nil for 401: ErrUnauthorized names the CLI remedy
// 'krci auth login'.
func apiError(statusCode int, body []byte) error {
	if statusCode == http.StatusUnauthorized {
		return nil
	}

	reason, message := parseErrorEnvelope(body)
	if reason == "" || message == "" || message == http.StatusText(statusCode) {
		return nil
	}

	return &APIError{Status: statusCode, Reason: reason, Message: message}
}

// withContext leaves an *APIError unprefixed: the Portal message is shown as
// is.
func withContext(err error, format string, args ...any) error {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return err
	}

	return fmt.Errorf(format+": %w", append(args, err)...)
}

// parseErrorEnvelope reads error.reason and the user-facing message from a
// Portal error body. Returns ("", "") on parse failure. message prefers
// error.message, falling back to top-level message.
func parseErrorEnvelope(body []byte) (reason, message string) {
	var env struct {
		Error struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}

	if err := json.Unmarshal(body, &env); err != nil {
		return "", ""
	}

	message = env.Error.Message
	if message == "" {
		message = env.Message
	}

	return env.Error.Reason, message
}

// platformStatusError maps the statuses the portal forwards from Kubernetes
// without a stable reason tag: admission-class 4xx to ErrPlatformReject with
// the static phrase, 500 to ErrUpstreamUnavailable with errorBodyText. nil
// for every other status.
func platformStatusError(statusCode int, body []byte) error {
	switch statusCode {
	case http.StatusBadRequest, http.StatusRequestTimeout, http.StatusConflict,
		http.StatusUnprocessableEntity, http.StatusTooManyRequests:
		_, message := parseErrorEnvelope(body)
		return fmt.Errorf("%w: %s", ErrPlatformReject, cmp.Or(message, http.StatusText(statusCode)))
	case http.StatusInternalServerError:
		return fmt.Errorf("%w: %s", ErrUpstreamUnavailable, errorBodyText(statusCode, body))
	}

	return nil
}

// routeMissingError returns ErrPortalUnsupported when a 404 body is Fastify's
// route-not-found response, i.e. the portal predates the endpoint:
// {"message":"Route POST:/rest/v1/... not found","error":"Not Found","statusCode":404}.
// Portal application errors nest an object under "error"; here it is a string.
// nil for any other body.
func routeMissingError(body []byte) error {
	var b struct {
		Message    string `json:"message"`
		Error      string `json:"error"`
		StatusCode int    `json:"statusCode"`
	}

	if err := json.Unmarshal(body, &b); err != nil ||
		b.StatusCode != http.StatusNotFound || !strings.HasPrefix(b.Message, "Route ") {
		return nil
	}

	return newRichErr(
		fmt.Sprintf("portal has no endpoint for this command (%s); upgrade the portal", b.Message),
		ErrPortalUnsupported)
}
