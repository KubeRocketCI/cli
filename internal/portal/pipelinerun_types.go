package portal

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// PipelineRun status values of the contract enum. A response can carry a value
// outside this list.
const (
	StatusPending    = string(restapi.PipelineRunListParamsStatusPending)
	StatusRunning    = string(restapi.PipelineRunListParamsStatusRunning)
	StatusCancelling = string(restapi.PipelineRunListParamsStatusCancelling)
	StatusSucceeded  = string(restapi.PipelineRunListParamsStatusSucceeded)
	StatusFailed     = string(restapi.PipelineRunListParamsStatusFailed)
	StatusTimeout    = string(restapi.PipelineRunListParamsStatusTimeout)
	StatusCancelled  = string(restapi.PipelineRunListParamsStatusCancelled)
	StatusUnknown    = string(restapi.PipelineRunListParamsStatusUnknown)
)

var pipelineRunStatuses = []string{
	StatusPending, StatusRunning, StatusCancelling, StatusSucceeded,
	StatusFailed, StatusTimeout, StatusCancelled, StatusUnknown,
}

func PipelineRunStatuses() []string {
	return slices.Clone(pipelineRunStatuses)
}

// PipelineRunStatus matches status without case. name is how the error refers
// to the value, such as the flag.
func PipelineRunStatus(name, status string) (string, error) {
	for _, s := range pipelineRunStatuses {
		if strings.EqualFold(s, status) {
			return s, nil
		}
	}

	return "", fmt.Errorf("invalid %s=%s; must be one of %s",
		name, status, strings.Join(pipelineRunStatuses, ", "))
}

// InProgress: every other value, unknown values included, is an end status.
func InProgress(status string) bool {
	switch status {
	case StatusPending, StatusRunning, StatusCancelling:
		return true
	default:
		return false
	}
}

// PipelineRun: a nil field is null in the API response.
type PipelineRun struct {
	Name           string  `json:"name"`
	Namespace      string  `json:"namespace"`
	Project        *string `json:"project"`
	Branch         *string `json:"branch"`
	SourceBranch   *string `json:"sourceBranch"`
	ChangeNumber   *string `json:"changeNumber"`
	ChangeURL      *string `json:"changeUrl"`
	Author         *string `json:"author"`
	Type           *string `json:"type"`
	Pipeline       *string `json:"pipeline"`
	Deployment     *string `json:"deployment"`
	Environment    *string `json:"environment"`
	Status         string  `json:"status"`
	Message        *string `json:"message"`
	StartTime      *string `json:"startTime"`
	CompletionTime *string `json:"completionTime"`
	CommitSHA      *string `json:"commitSha"`
	// GitTag: nil unless the run is a Build run with a VCS_TAG result.
	GitTag     *string `json:"gitTag"`
	RerunOf    *string `json:"rerunOf"`
	AutoDeploy bool    `json:"autoDeploy"`
	// Versions: nil unless the run is a Deploy run with a readable payload.
	Versions  []PipelineRunVersion `json:"versions"`
	Origin    string               `json:"origin"`
	PortalURL *string              `json:"portalUrl"`
}

type PipelineRunBasic struct {
	Name           string        `json:"name"`
	Namespace      string        `json:"namespace"`
	Project        *string       `json:"project"`
	Branch         *string       `json:"branch"`
	ChangeNumber   *string       `json:"changeNumber"`
	Type           *string       `json:"type"`
	Deployment     *string       `json:"deployment"`
	Environment    *string       `json:"environment"`
	Status         string        `json:"status"`
	Message        *string       `json:"message"`
	StartTime      *string       `json:"startTime"`
	CompletionTime *string       `json:"completionTime"`
	CommitSHA      *string       `json:"commitSha"`
	GitTag         *string       `json:"gitTag"`
	RerunOf        *string       `json:"rerunOf"`
	PortalURL      *string       `json:"portalUrl"`
	FailureCause   *FailureCause `json:"failureCause"`
}

type PipelineRunVersion struct {
	Project      string `json:"project"`
	Version      string `json:"version"`
	CustomValues *bool  `json:"customValues"`
}

type PipelineRunPage struct {
	Items      []PipelineRun `json:"items"`
	NextCursor *string       `json:"nextCursor"`
	Archive    string        `json:"archive"`
}

const (
	ArchiveReady         = "ready"
	ArchiveNotConfigured = "notConfigured"
	ArchiveUnreachable   = "unreachable"
)

type PipelineRunDetail struct {
	PipelineRun

	Results      []PipelineRunResult `json:"results"`
	Tasks        []PipelineRunTask   `json:"tasks"`
	FailureCause *FailureCause       `json:"failureCause"`
}

// PipelineRunResult: an array or object value is JSON text.
type PipelineRunResult struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type PipelineRunTask struct {
	Name           string            `json:"name"`
	Status         string            `json:"status"`
	Message        *string           `json:"message"`
	StartTime      *string           `json:"startTime"`
	CompletionTime *string           `json:"completionTime"`
	Retries        int               `json:"retries"`
	Steps          []PipelineRunStep `json:"steps"`
}

type PipelineRunStep struct {
	Name           string  `json:"name"`
	Status         string  `json:"status"`
	ExitCode       *int    `json:"exitCode"`
	StartTime      *string `json:"startTime"`
	CompletionTime *string `json:"completionTime"`
}

// FailureCause: Excerpt is nil while the run history has no log of the Step.
type FailureCause struct {
	Task    string  `json:"task"`
	Step    *string `json:"step"`
	Excerpt *string `json:"excerpt"`
}

const (
	LogsAvailable   = "available"
	LogsNotReady    = "notReady"
	LogsUnavailable = "unavailable"
	LogsEmpty       = "empty"
	LogsNoMatch     = "noMatch"
)

const (
	LogsRunInProgress  = "runInProgress"
	LogsNotArchivedYet = "notArchivedYet"
	LogsTaskNotRun     = "taskNotRun"
	LogsLogNotStored   = "logNotStored"
)

// PipelineRunLogs encodes to JSON as the API response body it was decoded
// from, unknown fields included.
type PipelineRunLogs struct {
	State             string `json:"state"`
	Reason            string `json:"reason,omitempty"`
	RetryAfterSeconds int    `json:"retryAfterSeconds,omitempty"`
	Text              string `json:"text,omitempty"`
	TotalLines        int    `json:"totalLines,omitempty"`
	ReturnedLines     int    `json:"returnedLines,omitempty"`
	Truncated         bool   `json:"truncated,omitempty"`
	StepFiltered      bool   `json:"stepFiltered,omitempty"`
	MatchedLines      *int   `json:"matchedLines,omitempty"`
	SearchedLines     int    `json:"searchedLines,omitempty"`

	raw json.RawMessage
}

func (l *PipelineRunLogs) UnmarshalJSON(b []byte) error {
	type fields PipelineRunLogs

	return decodeAnswer(b, (*fields)(l), &l.raw)
}

func (l PipelineRunLogs) MarshalJSON() ([]byte, error) {
	type fields PipelineRunLogs

	return encodeAnswer(l.raw, fields(l))
}
