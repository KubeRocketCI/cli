package list

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestList_Input(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args      []string
		want      string
		wantLimit *int
	}{
		"deployment":           {args: []string{"my-pipeline"}},
		"limit sent as given":  {args: []string{"my-pipeline", "--limit", "0"}, wantLimit: ptr.To(0)},
		"limit over the range": {args: []string{"my-pipeline", "--limit", "101"}, wantLimit: ptr.To(101)},
		"no deployment":        {args: []string{}, want: "requires a deployment"},
		"two positionals":      {args: []string{"a", "b"}, want: "requires a deployment"},
		"invalid deployment": {
			args: []string{"Bad_Name"}, want: "<deployment> is not a valid deployment name: use lowercase",
		},
		"64-char deployment": {
			args: []string{strings.Repeat("a", 64)},
			want: "<deployment> is not a valid deployment name: use at most 63 characters",
		},
		"unknown format": {args: []string{"my-pipeline", "-o", "yaml"}, want: "unknown output format"},
		"empty cursor":   {args: []string{"my-pipeline", "--cursor", ""}, want: "--cursor"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opts, err := cmdtest.RunCmd(t, NewCmdList, tc.args)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || opts != nil {
					t.Errorf("error = %v, want it to contain %q before the run function", err, tc.want)
				}

				return
			}

			if err != nil || opts == nil {
				t.Fatalf("expected the run function to be reached, got error %v", err)
			}

			if (opts.Page.Limit == nil) != (tc.wantLimit == nil) || (opts.Page.Limit != nil && *opts.Page.Limit != *tc.wantLimit) {
				t.Errorf("Limit = %v, want %v", opts.Page.Limit, tc.wantLimit)
			}
		})
	}
}

func TestPrintEnvironments(t *testing.T) {
	t.Parallel()

	page := &portal.EnvironmentPage{
		Items: []portal.Environment{
			{
				Name: "dev", Deployment: "my-pipeline", Order: 0, Cluster: ptr.To("in-cluster"),
				Namespace: ptr.To("my-pipeline-dev"), TriggerType: ptr.To("Auto"), DeployPipeline: ptr.To("deploy"),
				CleanPipeline: ptr.To("clean"),
				QualityGates:  []portal.EnvironmentQualityGate{{Type: "manual", Name: "dev-approval"}},
				Status:        ptr.To("created"), Available: true,
			},
			{
				Name: "prod", Deployment: "my-pipeline", Order: 2, Cluster: ptr.To("prod-cluster"),
				QualityGates: []portal.EnvironmentQualityGate{},
				Status:       ptr.To("failed"), Message: ptr.To("previous stage not found"),
			},
		},
	}

	var out bytes.Buffer
	if err := printEnvironments(&out, false, page.Items); err != nil {
		t.Fatalf("printEnvironments error: %v", err)
	}

	for _, want := range []string{
		"ENV", "ORDER", "CLUSTER", "NAMESPACE", "TRIGGER", "DEPLOY", "CLEAN", "GATES", "STATUS", "AVAILABLE",
		"dev", "my-pipeline-dev", "Auto", "deploy", "clean", "created", "Yes",
		"prod", "prod-cluster", "failed", "No",
		"Messages (1):\n  - prod: previous stage not found",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("table misses %q:\n%s", want, out.String())
		}
	}
}

func TestList_EmptyListOnStdout(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"items":[],"nextCursor":null}`))

	if err := cmdtest.Execute(NewCmdList, f, []string{"my-pipeline"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if !strings.Contains(out.String(), "No environments found") {
		t.Errorf("stdout = %q, want the empty note", out.String())
	}

	if stderr := cmdtest.Stderr(f); stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}
