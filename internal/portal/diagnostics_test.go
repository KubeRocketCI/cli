package portal

import (
	"context"
	"testing"
)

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
