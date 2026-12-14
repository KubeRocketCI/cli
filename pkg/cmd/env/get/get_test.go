package get

import (
	"bytes"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/internal/envtestutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestGet_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	envtestutil.CheckInvalidTarget(t, NewCmdGet)
}

func TestGet_AcceptsValidArgs(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdGet, []string{"my-pipeline", "prod", "-o", "json"})
	if err != nil || opts == nil {
		t.Fatalf("expected the run function to be reached, got error %v", err)
	}

	if opts.Deployment != "my-pipeline" || opts.Env != "prod" {
		t.Errorf("Deployment, Env = %q, %q", opts.Deployment, opts.Env)
	}
}

func TestRenderDetail_ShowsTheEnvironmentFields(t *testing.T) {
	t.Parallel()

	e := &portal.Environment{
		Name:           "qa",
		Deployment:     "my-pipeline",
		Order:          1,
		Cluster:        ptr.To("in-cluster"),
		Namespace:      ptr.To("my-pipeline-qa"),
		TriggerType:    ptr.To("Manual"),
		DeployPipeline: ptr.To("deploy"),
		QualityGates: []portal.EnvironmentQualityGate{
			{Type: "manual", Name: "qa-approval"},
			{Type: "autotests", Name: "smoke", AutotestProject: ptr.To("my-autotests"), AutotestBranch: ptr.To("main")},
		},
		Status:    ptr.To("failed"),
		Message:   ptr.To("previous stage not found"),
		PortalURL: ptr.To("https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline/stages/qa"),
	}

	var buf bytes.Buffer
	if err := renderDetail(&buf, false, e); err != nil {
		t.Fatalf("renderDetail error: %v", err)
	}

	want := `Environment:       qa
Deployment:        my-pipeline
Order:             1
Status:            failed
Message:           previous stage not found
Available:         No
Cluster:           in-cluster
Namespace:         my-pipeline-qa
Trigger Type:      Manual
Deploy Pipeline:   deploy
Clean Pipeline:    -
Portal:            https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline/stages/qa

Quality Gates (2):
  - manual: qa-approval
  - autotests: smoke (autotests: my-autotests, branch: main)
`
	if got := buf.String(); got != want {
		t.Errorf("renderDetail =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderDetail_NoMessageNoGates(t *testing.T) {
	t.Parallel()

	e := &portal.Environment{Name: "dev", Deployment: "my-pipeline", QualityGates: []portal.EnvironmentQualityGate{}}

	var buf bytes.Buffer
	if err := renderDetail(&buf, false, e); err != nil {
		t.Fatalf("renderDetail error: %v", err)
	}

	out := buf.String()
	if strings.Contains(out, "Message:") {
		t.Errorf("output has a Message line without a message:\n%s", out)
	}

	for _, want := range []string{"Status:            -", "Portal:            -", "Quality Gates (0):\n  (none)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
}
