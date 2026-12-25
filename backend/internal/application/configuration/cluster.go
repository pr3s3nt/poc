package configuration

import (
	"context"
	"encoding/base64"

	"gopkg.in/yaml.v3"

	"orchestrator/internal/application/catalogrelease"
	"orchestrator/internal/application/target"
	"orchestrator/internal/domain/resource"
	"orchestrator/internal/planning"
	"orchestrator/internal/ports/execution"
	"orchestrator/internal/ports/persistence"
)

// ClusterAuthority returns the CA of the API server an Environment runs on, or
// "" when it is not known.
type ClusterAuthority func(ctx context.Context, app, env string) (string, error)

// DefinitionClusterAuthority resolves the cluster from the Environment's
// Definitions and reads the CA from that cluster account's kubeconfig. Only the
// CA leaves this function.
func DefinitionClusterAuthority(store persistence.Store, planner *planning.Service, kubeconfigs execution.KubeconfigSource) ClusterAuthority {
	return func(ctx context.Context, appKey, envKey string) (string, error) {
		var org, account string
		err := store.ReadSnapshot(ctx, func(ctx context.Context, st persistence.Store) error {
			app, err := st.GetApplication(ctx, appKey)
			if err != nil {
				return err
			}
			env, err := st.GetEnvironment(ctx, appKey, envKey)
			if err != nil {
				return err
			}
			definitions, _, err := catalogrelease.ResolveDefinitions(ctx, st, app.OrganizationKey, appKey, envKey)
			if err != nil {
				return err
			}
			types, err := st.ListResourceTypes(ctx, app.OrganizationKey)
			if err != nil {
				return err
			}
			accounts, err := target.Accounts(ctx, st, app.OrganizationKey)
			if err != nil {
				return err
			}
			byKey := make(map[string]resource.Type, len(types))
			for _, typ := range types {
				byKey[typ.Key] = typ
			}
			org = app.OrganizationKey
			account = planner.ClusterAccount(org, app, env, planning.Catalog{Types: byKey, Definitions: definitions, Accounts: accounts})
			return nil
		})
		if err != nil || account == "" || kubeconfigs == nil {
			return "", err
		}
		raw, err := kubeconfigs.ResolveKubeconfig(ctx, execution.Target{Kind: "kubernetes", Organization: org, Connection: account})
		if err != nil {
			return "", nil // the deploy reports an unusable account itself
		}
		return kubeconfigCA(raw), nil
	}
}

// kubeconfigCA returns the CA of the current context's cluster.
func kubeconfigCA(raw []byte) string {
	var file struct {
		Current  string `yaml:"current-context"`
		Contexts []struct {
			Name    string `yaml:"name"`
			Context struct {
				Cluster string `yaml:"cluster"`
			} `yaml:"context"`
		} `yaml:"contexts"`
		Clusters []struct {
			Name    string `yaml:"name"`
			Cluster struct {
				CA string `yaml:"certificate-authority-data"`
			} `yaml:"cluster"`
		} `yaml:"clusters"`
	}
	if yaml.Unmarshal(raw, &file) != nil {
		return ""
	}
	name := ""
	for _, entry := range file.Contexts {
		if entry.Name == file.Current {
			name = entry.Context.Cluster
		}
	}
	for _, entry := range file.Clusters {
		if entry.Name == name {
			ca, _ := base64.StdEncoding.DecodeString(entry.Cluster.CA)
			return string(ca)
		}
	}
	return ""
}
