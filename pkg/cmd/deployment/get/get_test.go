package get

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestGet_Table(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body string
		want string
	}{
		"all fields": {
			body: `{"name":"my-pipeline","namespace":"ns","description":"Payments","projects":["my-app","my-api"],` +
				`"environments":["dev","qa","prod"],"status":"failed","message":"gitops repository unreachable",` +
				`"available":false,"portalUrl":"https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline"}`,
			want: "Name:         my-pipeline\n" +
				"Namespace:    ns\n" +
				"Projects:     my-app, my-api\n" +
				"Environments: dev → qa → prod\n" +
				"Description:  Payments\n" +
				"Status:       failed\n" +
				"Available:    false\n" +
				"Message:      gitops repository unreachable\n" +
				"Portal URL:   https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline\n",
		},
		"null and empty fields": {
			body: `{"name":"api","namespace":"ns","description":null,"projects":[],"environments":[],` +
				`"status":null,"message":null,"available":true,"portalUrl":null}`,
			want: "Name:         api\n" +
				"Namespace:    ns\n" +
				"Projects:     -\n" +
				"Environments: -\n" +
				"Status:       -\n" +
				"Available:    true\n",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, tc.body))

			require.NoError(t, cmdtest.Execute(NewCmdGet, f, []string{"my-pipeline"}))
			assert.Equal(t, tc.want, out.String())
		})
	}
}

func TestGet_NotFoundKeepsTheSentinel(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusNotFound, `{"error":{"code":"NOT_FOUND","message":"Not Found"}}`))

	err := cmdtest.Execute(NewCmdGet, f, []string{"my-deployment"})
	if err == nil {
		t.Fatal("expected an error for a missing deployment")
	}

	if want := `deployment "my-deployment" not found`; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}

	if !errors.Is(err, portal.ErrNotFound) {
		t.Errorf("errors.Is(%q, portal.ErrNotFound) = false, want true", err)
	}
}

func TestGet_PortalWithoutTheRouteIsNotANotFound(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusNotFound,
		`{"message":"Route GET:/rest/v1/deployments/my-deployment not found","error":"Not Found","statusCode":404}`))

	err := cmdtest.Execute(NewCmdGet, f, []string{"my-deployment"})
	assert.ErrorIs(t, err, portal.ErrPortalUnsupported)
	assert.EqualError(t, err, "portal has no endpoint for this command "+
		"(Route GET:/rest/v1/deployments/my-deployment not found); upgrade the portal")
}

func TestGet_RejectsInvalidNameBeforeTheRequest(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"demo x", "demo=a", "Demo"} {
		f, _ := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Errorf("%q: portal was called", name)
		}))

		err := cmdtest.Execute(NewCmdGet, f, []string{name})
		if want := "<name> is not a valid deployment name: use lowercase"; err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: error = %v, want it to start with %q", name, err, want)
		}
	}
}

func TestGet_NameLength(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdGet, []string{strings.Repeat("a", 63)})
	if err != nil || opts == nil {
		t.Fatalf("63-char name: want the run function reached, got error %v", err)
	}

	opts, err = cmdtest.RunCmd(t, NewCmdGet, []string{strings.Repeat("a", 64)})
	if want := "<name> is not a valid deployment name: use at most 63 characters"; err == nil || err.Error() != want {
		t.Errorf("64-char name: error = %v, want %q", err, want)
	}

	if opts != nil {
		t.Error("64-char name: the run function must not be reached")
	}
}
