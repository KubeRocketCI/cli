package portal

import (
	"errors"
	"fmt"
	"net/http"
)

// Sentinel errors for portal API failures.
var (
	ErrUnauthorized        = errors.New("unauthorized: please run 'krci auth login'")
	ErrNotFound            = errors.New("resource not found")
	ErrInvalidPortalURL    = errors.New("invalid portal URL")
	ErrUpstreamUnavailable = errors.New("upstream service unavailable")

	// ErrRedirectRefused is returned when a portal response redirects to
	// another host or port, or from https to http.
	ErrRedirectRefused = errors.New("redirect refused")

	// ErrUnexpectedResponse is returned when the portal answers 200 or 201
	// with a Content-Type that is not JSON, e.g. a web page from a proxy or
	// the SPA fallback, and by `branch create` for a 2xx other than 201.
	ErrUnexpectedResponse = errors.New("unexpected portal response")

	// ErrResponseTooLarge is returned when a portal response body exceeds
	// the read cap.
	ErrResponseTooLarge = errors.New("portal response too large")

	// ErrDeploymentNotFound is returned when a CDPipeline (deployment)
	// look-up fails. Wraps ErrNotFound so callers using errors.Is for
	// generic not-found handling still match.
	ErrDeploymentNotFound = fmt.Errorf("deployment %w", ErrNotFound)

	// ErrEnvNotFound is returned when a Stage (env) lookup within a known
	// deployment fails. Wraps ErrNotFound similarly.
	ErrEnvNotFound = fmt.Errorf("environment %w", ErrNotFound)

	// ErrRemoteCluster is returned by `env pods` and `env events` for an
	// environment on a cluster other than the one the Portal runs on.
	ErrRemoteCluster = errors.New("environment runs on another cluster")

	// ErrPipelineNotFound is returned by `pipelinerun start` when the named
	// Tekton Pipeline does not exist. Wraps ErrNotFound for generic-not-found
	// handling.
	ErrPipelineNotFound = fmt.Errorf("pipeline %w", ErrNotFound)

	ErrPipelineRunNotFound = fmt.Errorf("pipeline run %w", ErrNotFound)

	// ErrTriggerTemplateNotFound is returned by `pipelinerun start` when the
	// Pipeline carries a TriggerTemplate label but the named TriggerTemplate
	// does not exist.
	ErrTriggerTemplateNotFound = fmt.Errorf("trigger template %w", ErrNotFound)

	// ErrPlatformReject is returned when the platform rejects the start
	// request (e.g. missing required Pipeline param).
	ErrPlatformReject = errors.New("platform rejected request")

	// ErrPermissionDenied is returned for HTTP 403 from the portal. The
	// message must not leak resource metadata.
	ErrPermissionDenied = errors.New("permission denied")

	// ErrProjectNotFound is returned by `project build` when the named
	// Codebase does not exist. Wraps ErrNotFound for generic-not-found
	// handling.
	ErrProjectNotFound = fmt.Errorf("project %w", ErrNotFound)

	// ErrBranchNotFound is returned by `project build` when no CodebaseBranch
	// of the project carries the requested git branch.
	ErrBranchNotFound = fmt.Errorf("branch %w", ErrNotFound)

	// ErrVersionNotFound is returned by `env deploy` when a requested Version
	// does not exist for its Project in the Environment.
	ErrVersionNotFound = fmt.Errorf("version %w", ErrNotFound)

	// ErrBranchExists is returned by `branch create` when a Branch of the
	// project has the Git branch name.
	ErrBranchExists = errors.New("branch already exists")

	// ErrBranchNotReady is returned by `project build` when the CodebaseBranch
	// status is not 'created'.
	ErrBranchNotReady = errors.New("branch not ready")

	// ErrBuildInProgress is returned by `project build` when a build run for
	// the branch is already active. Best effort: the check is list-then-create,
	// so two concurrent callers can both pass it.
	ErrBuildInProgress = errors.New("build already in progress")

	// ErrGitLabCIUnsupported is returned by `project build` for codebases whose
	// spec.ciTool is 'gitlab'; those builds are triggered through GitLab CI.
	ErrGitLabCIUnsupported = errors.New("GitLab CI builds are not supported")

	// ErrManagedParam is returned when --param targets a parameter the portal
	// derives from the project and branch (see BuildManagedParams).
	ErrManagedParam = errors.New("managed parameter cannot be overridden")

	// ErrPortalUnsupported is returned when the portal has no route for the
	// command at all (Fastify route-not-found): it predates the feature.
	ErrPortalUnsupported = errors.New("portal does not support this command")

	ErrContractVersion = errors.New("portal API contract version not supported")
)

// APIError is a Portal error answer with a reason tag and a public message.
type APIError struct {
	Status  int
	Reason  string
	Message string
}

func (e *APIError) Error() string { return e.Message }
func (e *APIError) Unwrap() error { return statusSentinel(e.Status) }

// AnswerError keeps the text and sentinels of Err. Reason is empty for a tag
// that the route does not document.
type AnswerError struct {
	Err       error
	Reason    string
	RequestID string
}

func (e *AnswerError) Error() string { return e.Err.Error() }
func (e *AnswerError) Unwrap() error { return e.Err }

func AnswerOf(err error) *AnswerError {
	var answer *AnswerError
	if errors.As(err, &answer) {
		return answer
	}

	return nil
}

// ProjectReadError is an error of the Project read that gives the default
// Branch of an sca command. Its text is that of Err.
type ProjectReadError struct{ Err error }

func (e *ProjectReadError) Error() string { return e.Err.Error() }
func (e *ProjectReadError) Unwrap() error { return e.Err }

// IsProjectReadError reports whether err is a ProjectReadError.
func IsProjectReadError(err error) bool {
	var target *ProjectReadError

	return errors.As(err, &target)
}

func statusSentinel(statusCode int) error {
	switch statusCode {
	case http.StatusForbidden:
		return ErrPermissionDenied
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return ErrUpstreamUnavailable
	default:
		return ErrPlatformReject
	}
}

// IsUntaggedNotFound reports a not-found error with no Portal message. Only
// such an error may be replaced by a message that names the missing object.
func IsUntaggedNotFound(err error) bool {
	var apiErr *APIError

	return errors.Is(err, ErrNotFound) && !errors.As(err, &apiErr)
}

// richError carries a user-facing message while still matching
// errors.Is(err, sentinel) via Unwrap.
type richError struct {
	msg      string
	sentinel error
}

func (e *richError) Error() string { return e.msg }
func (e *richError) Unwrap() error { return e.sentinel }

// newRichErr replaces the sentinel text with msg; errors.Is(err, sentinel)
// still matches. Sentinels for a missing resource must wrap ErrNotFound
// (e.g. ErrPipelineNotFound).
func newRichErr(msg string, sentinel error) error {
	return &richError{msg: msg, sentinel: sentinel}
}
