package portal

import "github.com/KubeRocketCI/cli/internal/portal/restapi"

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
	codebaseConfig = newK8sResourceConfig(
		"v2.edp.epam.com", "v1", "Codebase", "codebase", "codebases")
	cdPipelineResourceConfig = newK8sResourceConfig(
		"v2.edp.epam.com", "v1", "CDPipeline", "cdpipeline", "cdpipelines")
	stageResourceConfig = newK8sResourceConfig(
		"v2.edp.epam.com", "v1", "Stage", "stage", "stages")
	applicationResourceConfig = newK8sResourceConfig(
		"argoproj.io", "v1alpha1", "Application", "application", "applications")
	podResourceConfig   = newK8sResourceConfig("", "v1", "Pod", "pod", "pods")
	eventResourceConfig = newK8sResourceConfig("", "v1", "Event", "event", "events")
)

const (
	labelAppName        = "app.edp.epam.com/app-name"
	labelCDPipelineName = "app.edp.epam.com/cdPipelineName"
	labelStage          = "app.edp.epam.com/stage"
	labelPipeline       = "app.edp.epam.com/pipeline"
)

type k8sItem = restapi.K8sList200JSONResponseBody_Items_Item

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

func stringVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}

	v, ok := m[key]
	if !ok {
		return ""
	}

	s, _ := v.(string)

	return s
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

// stringSliceVal is never nil: a missing or non-slice value is [] in JSON.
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

func stageOrder(spec map[string]any) int {
	return int(int64Val(spec, "order"))
}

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
