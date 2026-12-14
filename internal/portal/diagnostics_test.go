package portal

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestEnvService_Projects_ArgoDiagnostics(t *testing.T) {
	t.Parallel()

	rec := &envTestRecorder{
		t: t,
		listByKind: map[string]string{
			"Stage": stageListJSON([]stageStub{
				{name: "my-pipeline-dev", deployment: "my-pipeline", env: "dev", cluster: "remote", namespace: "my-pipeline-dev", trigger: "Auto", order: 0, status: "failed", message: "namespace creation failed"},
			}),
			"Application": applicationListJSON([]applicationStub{
				{
					appName: "foo", pipeline: "my-pipeline", stage: "dev", health: "Unknown", sync: "Unknown",
					conditions:   []conditionStub{{condType: "ComparisonError", message: "Failed to load live state", since: "2026-09-21T10:00:00Z"}},
					opPhase:      "Error",
					opMessage:    "cluster unreachable",
					opFinishedAt: "2026-09-21T10:01:00Z",
				},
				{appName: "bar", pipeline: "my-pipeline", stage: "dev", health: "Healthy", sync: "Synced", imageRepo: "registry/bar", imageTag: "2.0.1"},
			}),
		},
		getByName: map[string]string{
			"my-pipeline": cdPipelineGetJSON([]string{"foo", "bar", "baz"}),
		},
	}

	svc, closer := newEnvServiceForTest(t, rec)
	defer closer()

	d, err := svc.Projects(context.Background(), "my-pipeline", "dev")
	if err != nil {
		t.Fatalf("Projects error: %v", err)
	}

	byName := map[string]EnvProject{}
	for _, p := range d.Projects {
		byName[p.Name] = p
	}

	foo := byName["foo"]
	if len(foo.Conditions) != 1 {
		t.Fatalf("foo.conditions = %+v, want 1 entry", foo.Conditions)
	}

	if foo.Conditions[0].Type != "ComparisonError" || foo.Conditions[0].Message != "Failed to load live state" {
		t.Errorf("foo.conditions[0] = %+v", foo.Conditions[0])
	}

	if foo.Conditions[0].LastTransitionTime == nil || *foo.Conditions[0].LastTransitionTime != "2026-09-21T10:00:00Z" {
		t.Errorf("foo.conditions[0].lastTransitionTime = %v", foo.Conditions[0].LastTransitionTime)
	}

	if foo.Operation == nil || foo.Operation.Phase != "Error" {
		t.Fatalf("foo.operation = %+v, want phase Error", foo.Operation)
	}

	if foo.Operation.Message == nil || *foo.Operation.Message != "cluster unreachable" {
		t.Errorf("foo.operation.message = %v", foo.Operation.Message)
	}

	if foo.DeployedAt == nil || *foo.DeployedAt != "2026-09-21T10:01:00Z" {
		t.Errorf("foo.deployedAt = %v, want the operation finishedAt", foo.DeployedAt)
	}

	for _, name := range []string{"bar", "baz"} {
		p := byName[name]
		if p.Conditions == nil || len(p.Conditions) != 0 {
			t.Errorf("%s.conditions = %+v, want an empty array", name, p.Conditions)
		}

		if p.Operation != nil {
			t.Errorf("%s.operation = %+v, want null", name, p.Operation)
		}
	}

	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	for _, want := range []string{`"conditions":[]`, `"operation":null`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("JSON missing %s: %s", want, raw)
		}
	}
}

func TestDeploymentByProjectService_List_ArgoDiagnostics(t *testing.T) {
	t.Parallel()

	rec := &envTestRecorder{
		t: t,
		listByKind: map[string]string{
			"Application": applicationListJSON([]applicationStub{
				{
					appName: "foo", pipeline: "my-pipeline", stage: "dev", health: "Unknown", sync: "Unknown",
					conditions: []conditionStub{{condType: "ComparisonError", message: "unable to resolve 'build/NaN' to a commit SHA"}},
					opPhase:    "Error",
					opMessage:  "manifest generation failed",
				},
			}),
			"Stage": stageListJSON([]stageStub{
				{name: "my-pipeline-dev", deployment: "my-pipeline", env: "dev", cluster: "in-cluster", namespace: "my-pipeline-dev", trigger: "Auto", order: 0, status: "created"},
				{name: "my-pipeline-qa", deployment: "my-pipeline", env: "qa", cluster: "in-cluster", namespace: "my-pipeline-qa", trigger: "Manual", order: 1, status: "created"},
			}),
			"CDPipeline": cdPipelineListJSON([]cdPipelineStub{
				{name: "my-pipeline", applications: []string{"foo"}},
			}),
		},
	}

	svc, closer := newDeploymentByProjectServiceForTest(t, rec)
	defer closer()

	rows, err := svc.List(context.Background(), "foo")
	if err != nil {
		t.Fatalf("List error: %v", err)
	}

	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}

	dev := rows[0]
	if len(dev.Conditions) != 1 || dev.Conditions[0].Type != "ComparisonError" {
		t.Errorf("dev.conditions = %+v, want the ComparisonError", dev.Conditions)
	}

	if dev.Operation == nil || dev.Operation.Phase != "Error" || dev.Operation.Message == nil {
		t.Errorf("dev.operation = %+v, want phase Error with a message", dev.Operation)
	}

	qa := rows[1]
	if qa.Conditions == nil || len(qa.Conditions) != 0 {
		t.Errorf("qa.conditions = %+v, want an empty array on a not-deployed row", qa.Conditions)
	}

	if qa.Operation != nil {
		t.Errorf("qa.operation = %+v, want null on a not-deployed row", qa.Operation)
	}
}
