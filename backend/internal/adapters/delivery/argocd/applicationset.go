package argocd

import (
	"fmt"

	port "orchestrator/internal/ports/delivery"
)

// ApplicationSetSample renders the platform team's ApplicationSet for a
// binding (UC-19 CFG-03, contract "ApplicationSet sample"). It reads the
// Environment entries of the index repository and contains no credential:
// repository credentials are platform-team Secrets in the Argo CD namespace.
func ApplicationSetSample(b port.BindingVersion) (string, error) {
	cfg, err := ParseConfig(b.Config)
	if err != nil {
		return "", err
	}
	if cfg.IndexURL == "" {
		return "", ErrConfig
	}
	return fmt.Sprintf(`apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: orchestrator
  namespace: %s
spec:
  goTemplate: true
  goTemplateOptions: ["missingkey=error"]
  syncPolicy:
    preserveResourcesOnDeletion: true
  generators:
    - git:
        repoURL: %s
        revision: %s
        files:
          - path: %s/*/%s
  template:
    metadata:
      name: "{{ .application }}"
      labels:
        app.kubernetes.io/managed-by: orchestrator
    spec:
      project: orchestrator
      source:
        repoURL: "{{ .repoURL }}"
        targetRevision: "{{ .revision }}"
        path: "{{ .directory }}"
        directory: {recurse: true}
      destination:
        name: "{{ .cluster }}"
        namespace: "{{ .namespace }}"
      syncPolicy:
        automated: {prune: false, selfHeal: true}
        syncOptions: [CreateNamespace=false, ServerSideApply=true]
`, cfg.Namespace, cfg.IndexURL, IndexBranch, indexRoot, indexFile), nil
}

// SetupSample implements port.SetupSample.
func (p *Provider) SetupSample(b port.BindingVersion) (string, error) {
	return ApplicationSetSample(b)
}
