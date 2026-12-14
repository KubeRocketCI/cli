package portal

import (
	"context"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// newK8sResourceConfig assembles a K8sListJSONBody whose ResourceConfig
// identifies a single kind by its group/version/kind triple. The core group is
// "": its apiVersion is the bare version.
func newK8sResourceConfig(group, version, kind, singular, plural string) restapi.K8sListJSONBody {
	apiVersion := version
	if group != "" {
		apiVersion = group + "/" + version
	}

	var body restapi.K8sListJSONBody

	rc := &body.ResourceConfig
	rc.ApiVersion = apiVersion
	rc.Group = group
	rc.Version = version
	rc.Kind = kind
	rc.SingularName = singular
	rc.PluralName = plural

	return body
}

var (
	cdPipelineResourceConfig = newK8sResourceConfig(
		"v2.edp.epam.com", "v1", "CDPipeline", "cdpipeline", "cdpipelines")
	stageResourceConfig = newK8sResourceConfig(
		"v2.edp.epam.com", "v1", "Stage", "stage", "stages")
	applicationResourceConfig = newK8sResourceConfig(
		"argoproj.io", "v1alpha1", "Application", "application", "applications")
	podResourceConfig   = newK8sResourceConfig("", "v1", "Pod", "pod", "pods")
	eventResourceConfig = newK8sResourceConfig("", "v1", "Event", "event", "events")
)

// Canonical KRCI / ArgoCD label keys used by the deployment-discovery surface.
const (
	labelAppName        = "app.edp.epam.com/app-name"
	labelCDPipelineName = "app.edp.epam.com/cdPipelineName"
	labelStage          = "app.edp.epam.com/stage"
	labelPipeline       = "app.edp.epam.com/pipeline"
)

// k8sItem is the type of items returned by K8sList.
type k8sItem = restapi.K8sList_200_Items_Item

// buildK8sListBody assembles a K8sListJSONRequestBody from the given cluster,
// namespace, resource config, and optional label selector. Labels are omitted
// (kept nil) when empty.
func buildK8sListBody(
	clusterName, namespace string,
	rc restapi.K8sListJSONBody,
	labels map[string]string,
) restapi.K8sListJSONRequestBody {
	ns := namespace
	body := restapi.K8sListJSONRequestBody{
		ClusterName:    clusterName,
		Namespace:      &ns,
		ResourceConfig: rc.ResourceConfig,
	}

	if len(labels) > 0 {
		body.Labels = &labels
	}

	return body
}

// DeploymentService reads Deployments over the Deployments routes, one API
// call for each method. An empty namespace is not sent, and the Portal
// default applies.
type DeploymentService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewDeploymentService(client *restapi.ClientWithResponses, namespace string) *DeploymentService {
	return &DeploymentService{client: client, namespace: namespace}
}

// DeploymentQuery: a nil Limit and an empty Cursor are not sent. Limit is sent
// as given; the API checks its range.
type DeploymentQuery struct {
	Limit  *int
	Cursor string
}

func (s *DeploymentService) List(ctx context.Context, q DeploymentQuery) (*DeploymentPage, error) {
	resp, err := s.client.DeploymentListWithResponse(ctx, &restapi.DeploymentListParams{
		Namespace: optional(s.namespace),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	})
	if err != nil {
		return nil, withContext(err, "listing deployments")
	}

	return decodeTagged[DeploymentPage](resp.StatusCode(), resp.Body, "deployment list")
}

func (s *DeploymentService) Get(ctx context.Context, name string) (*Deployment, error) {
	resp, err := s.client.DeploymentGetWithResponse(ctx, name,
		&restapi.DeploymentGetParams{Namespace: optional(s.namespace)})
	if err != nil {
		return nil, withContext(err, "getting deployment")
	}

	return decodeTagged[Deployment](resp.StatusCode(), resp.Body, "deployment")
}

// stringSliceVal returns the strings of the slice at m[key], skipping other
// items; never nil, so a missing or non-slice value is [] in JSON.
func stringSliceVal(m map[string]any, key string) []string {
	items := sliceVal(m, key)
	result := make([]string, 0, len(items))

	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			continue
		}

		result = append(result, s)
	}

	return result
}

func int64Val(m map[string]any, key string) int64 {
	if m == nil {
		return 0
	}

	raw, ok := m[key]
	if !ok {
		return 0
	}

	switch v := raw.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	default:
		return 0
	}
}

// stageOrder returns the integer Stage.spec.order. Defaults to 0 when missing
// or non-numeric.
func stageOrder(spec map[string]any) int {
	return int(int64Val(spec, "order"))
}

// findSliceItem returns the first map within slice whose entry at key equals
// val, or nil when no match exists.
func findSliceItem(slice []any, key, val string) map[string]any {
	for _, raw := range slice {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}

		if stringVal(m, key) == val {
			return m
		}
	}

	return nil
}

// deepGet walks a nested *map[string]any tree by key. Returns nil if any
// intermediate key is missing or a non-map value blocks the path. Defensive
// against the schemaless `*map[string]any` shape returned by k8s.list.
func deepGet(m map[string]any, keys ...string) map[string]any {
	cur := m
	for _, k := range keys {
		if cur == nil {
			return nil
		}

		raw, ok := cur[k]
		if !ok {
			return nil
		}

		next, ok := raw.(map[string]any)
		if !ok {
			return nil
		}

		cur = next
	}

	return cur
}

// sliceVal returns the slice at m[key] as []any, or nil when missing or not a
// slice.
func sliceVal(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}

	raw, ok := m[key]
	if !ok {
		return nil
	}

	items, _ := raw.([]any)

	return items
}
