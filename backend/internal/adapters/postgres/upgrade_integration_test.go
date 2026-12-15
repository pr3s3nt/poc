package postgres

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence/persistencetest"
)

// legacyDatabase creates populated, frozen release data with old runtime grants.
// It never touches a retained installation.
func legacyDatabase(t *testing.T, sql string) (string, string, Roles) {
	t.Helper()
	db := rolesOnly(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
	catalog, err := catalogDump(ctx, tx, "public")
	if err != nil {
		t.Fatal(err)
	}
	identity := "orchestrator-fresh-baseline-v02"
	if sql == versionThreeSQL || sql == versionFourSQL || sql == versionFiveSQL || sql == versionSixSQL || sql == versionSevenSQL || sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v3"
		if err = recordVersionOne(ctx, tx, digest(versionOneSQL)); err != nil {
			t.Fatal(err)
		}
		if err = recordVersionTwo(ctx, tx); err != nil {
			t.Fatal(err)
		}
		if err = recordVersionThree(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionFourSQL || sql == versionFiveSQL || sql == versionSixSQL || sql == versionSevenSQL || sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v4"
		if err = recordVersionFour(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionFiveSQL || sql == versionSixSQL || sql == versionSevenSQL || sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v5"
		if err = recordVersionFive(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionSixSQL || sql == versionSevenSQL || sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v6"
		if err = recordVersionSix(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionSevenSQL || sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v7"
		if err = recordVersionSeven(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v8"
		if err = recordVersionEight(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v9"
		if err = recordVersionNine(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v10"
		if err = recordVersionTen(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v11"
		if err = recordVersionEleven(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionTwelveSQL || sql == versionThirteenSQL {
		identity = "orchestrator-schema-v12"
		if err = recordVersionTwelve(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionThirteenSQL {
		identity = "orchestrator-schema-v13"
		if err = recordVersionThirteen(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionTwoSQL {
		identity = "orchestrator-schema-v2"
		if err = recordVersionOne(ctx, tx, digest(versionOneSQL)); err != nil {
			t.Fatal(err)
		}
		if err = recordVersionTwo(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionOneSQL {
		identity = "orchestrator-schema-v1"
		if err = recordVersionOne(ctx, tx, digest(versionOneSQL)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO schema_baseline(baseline,baseline_sha256,catalog_sha256,installation_id,schema_name) VALUES($3,$1,$2,'11111111-1111-4111-8111-111111111111','public')`, digest(sql), digest(strings.Join(catalog, "\n")), identity); err != nil {
		t.Fatal(err)
	}
	templateRow := `INSERT INTO render_bundles(id,organization_id,source_url,source_path,source_revision,content_sha256,engine_contract,renderer_version,renderer_binary_sha256,contract,created_at) VALUES('66666666-6666-4666-8666-666666666666','22222222-2222-4222-8222-222222222222','https://example.invalid/retained.git','.',repeat('a',40),repeat('b',64),'git-render-v1','0.15.0',repeat('c',64),'{}',now())`
	if sql == versionEightSQL || sql == versionNineSQL || sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
		templateRow = `INSERT INTO template_sources(id,organization_id,source_url,source_path,source_revision,content_sha256,engine_contract,renderer_version,renderer_binary_sha256,contract,created_at) VALUES('66666666-6666-4666-8666-666666666666','22222222-2222-4222-8222-222222222222','https://example.invalid/retained.git','.',repeat('a',40),repeat('b',64),'template-v1','1.0.0',repeat('c',64),'{}',now())`
	}
	for _, q := range []string{
		`INSERT INTO organizations VALUES('22222222-2222-4222-8222-222222222222','retained-org','Retained')`,
		`INSERT INTO applications(id,application_key,organization_id,name,subdomain,version) VALUES('33333333-3333-4333-8333-333333333333','retained-app','22222222-2222-4222-8222-222222222222','Retained','retained',7)`,
		`INSERT INTO user_accounts(id,organization_id,username,password_hash,role,status) VALUES('44444444-4444-4444-8444-444444444444','22222222-2222-4222-8222-222222222222','retained-user','retained-password-hash','ADMIN','ACTIVE')`,
		`INSERT INTO sessions(id,user_account_id,token_hash,expires_at) VALUES('55555555-5555-4555-8555-555555555555','44444444-4444-4444-8444-444444444444','retained-token-hash',now()+interval '1 hour')`,
		templateRow,
		`REVOKE ALL ON DATABASE ` + pgx.Identifier{db.Name}.Sanitize() + ` FROM PUBLIC`,
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		`REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM PUBLIC`,
		`GRANT CONNECT ON DATABASE ` + pgx.Identifier{db.Name}.Sanitize() + ` TO ` + pgx.Identifier{db.ConsoleRole}.Sanitize() + `,` + pgx.Identifier{db.StateRole}.Sanitize(),
		`GRANT USAGE ON SCHEMA public TO ` + pgx.Identifier{db.ConsoleRole}.Sanitize() + `,` + pgx.Identifier{db.StateRole}.Sanitize(),
	} {
		if sql == versionTenSQL || sql == versionElevenSQL || sql == versionTwelveSQL || sql == versionThirteenSQL {
			q = strings.ReplaceAll(q, "name,subdomain,version", "name,version")
			q = strings.ReplaceAll(q, "'Retained','retained',7", "'Retained',7")
		}
		if _, err = tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionTwoSQL {
		if _, err = tx.Exec(ctx, `INSERT INTO platform_git_settings(organization_id,url,version,updated_at,updated_by) VALUES('22222222-2222-4222-8222-222222222222','https://git.example/retained',7,now(),'retained-user')`); err != nil {
			t.Fatal(err)
		}
	}
	for role, name := range map[RuntimeRole]string{ConsoleRuntime: db.ConsoleRole, StateRuntime: db.StateRole} {
		for _, g := range grantsOf(role) {
			if g.table == "application_purge_policy" || isClusterSetupTable(g.table) {
				continue // introduced by versions 12 and 13
			}
			if (g.table == "endpoint_hosts" || g.table == "endpoint_paths") && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL {
				continue // introduced by version 10
			}
			if g.table == "template_sources" && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL {
				g.table = "render_bundles"
			}
			if ((g.table == "platform_delivery_defaults" || g.table == "application_delivery_repositories") && sql != versionFiveSQL && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL) || ((g.table == "resource_definition_versions" || g.table == "resource_definition_policies" || g.table == "environment_definition_selections") && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL) || (catalogTable(g.table) && sql != versionFourSQL && sql != versionFiveSQL && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL) || (reconciliationTable(g.table) && sql != versionThreeSQL && sql != versionFourSQL && sql != versionFiveSQL && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL) || (g.table == "platform_git_settings" && sql != versionTwoSQL && sql != versionThreeSQL && sql != versionFourSQL && sql != versionFiveSQL && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL) || (g.table == "schema_upgrade_history" && sql != versionOneSQL && sql != versionTwoSQL && sql != versionThreeSQL && sql != versionFourSQL && sql != versionFiveSQL && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL) {
				continue
			}
			if role == StateRuntime && sql != versionThreeSQL && sql != versionFourSQL && sql != versionFiveSQL && sql != versionSixSQL && sql != versionSevenSQL && sql != versionEightSQL && sql != versionNineSQL && sql != versionTenSQL && sql != versionElevenSQL && sql != versionTwelveSQL && sql != versionThirteenSQL {
				if g.table == "environments" {
					g.columns = []string{"id", "application_id", "active_operation_id", "generation_high"}
				}
				if g.table == "environment_operations" && g.privilege == "SELECT" {
					g.columns = []string{"id", "environment_id", "owner_instance", "fence", "status"}
				}
			}
			// Source Applications use whole-table grants already, no new-column backfill privileges.
			statement := `GRANT ` + g.privilege
			if len(g.columns) > 0 {
				statement += ` (` + strings.Join(g.columns, ",") + `)`
			}
			statement += ` ON ` + g.table + ` TO ` + pgx.Identifier{name}.Sanitize()
			if _, err = tx.Exec(ctx, statement); err != nil {
				t.Fatal(err)
			}
		}
	}
	if sql == versionThirteenSQL {
		// Version 13 granted the Console CRUD on the ADR-044 tables; keep a
		// populated row so migration 14 drops data, not only structure.
		console := pgx.Identifier{db.ConsoleRole}.Sanitize()
		for _, table := range clusterSetupTables {
			if _, err = tx.Exec(ctx, `GRANT SELECT,INSERT,UPDATE,DELETE ON `+pgx.Identifier{table}.Sanitize()+` TO `+console); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = tx.Exec(ctx, `INSERT INTO platform_registry_settings(organization_id,host,project,version,updated_at,updated_by) VALUES('22222222-2222-4222-8222-222222222222','registry.invalid','retained',1,now(),'test')`); err != nil {
			t.Fatal(err)
		}
	}
	if sql == versionTwelveSQL || sql == versionThirteenSQL {
		// Version 12 granted the Console the purge policy and routine.
		console := pgx.Identifier{db.ConsoleRole}.Sanitize()
		for _, q := range []string{`GRANT SELECT ON application_purge_policy TO ` + console, webPurgeGrant(console)} {
			if _, err = tx.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	if sql == versionNineSQL {
		// Version 9 granted the Console CRUD on its single reservation ledger.
		if _, err = tx.Exec(ctx, `GRANT SELECT,INSERT,UPDATE,DELETE ON endpoint_reservations TO `+pgx.Identifier{db.ConsoleRole}.Sanitize()); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// Runtime URLs are kept in the test only; never logged.
	t.Run("old runtime requires upgrade", func(t *testing.T) {
		if _, err := Open(ctx, db.Console); err != ErrUpgradeRequired {
			t.Fatalf("expected upgrade required, got %v", err)
		}
	})
	return db.Owner, db.Console, setupRoles(db)
}

func TestUpgradeSupportedPopulatedSources(t *testing.T) {
	for name, source := range map[string]string{"staging-1516dec": sourceOldSQL, "preview-2a111db": sourceCurrentSQL, "version-1": versionOneSQL, "version-2": versionTwoSQL, "version-3": versionThreeSQL, "version-4": versionFourSQL, "version-5": versionFiveSQL, "version-6": versionSixSQL, "version-7": versionSevenSQL, "version-8": versionEightSQL, "version-9": versionNineSQL, "version-10": versionTenSQL, "version-11": versionElevenSQL, "version-12": versionTwelveSQL, "version-13": versionThirteenSQL} {
		t.Run(name, func(t *testing.T) {
			owner, console, roles := legacyDatabase(t, source)
			stamp := scalar[string](t, owner, `SELECT created_at::text FROM schema_baseline`)
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); _, err := Setup(context.Background(), owner, roles); errs <- err }()
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			if n := scalar[int](t, owner, `SELECT count(*) FROM schema_upgrade_history`); n != 14 {
				t.Fatal(n)
			}
			if got := scalar[string](t, owner, `SELECT installation_id::text FROM schema_baseline`); got != "11111111-1111-4111-8111-111111111111" {
				t.Fatal("installation changed")
			}
			if scalar[string](t, owner, `SELECT created_at::text FROM schema_baseline`) != stamp {
				t.Fatal("creation time changed")
			}
			if n := scalar[int](t, owner, `SELECT count(*) FROM applications WHERE application_key='retained-app' AND version=7 AND status='ACTIVE' AND deletion='{}'::jsonb`); n != 1 {
				t.Fatal("retained application changed")
			}
			if changed, err := Setup(context.Background(), owner, roles); err != nil || changed {
				t.Fatalf("repeat = %v %v", changed, err)
			}
			store, err := Open(context.Background(), console)
			if err != nil {
				t.Fatal(err)
			}
			account, err := store.GetUserAccountByUsername(context.Background(), "retained-user")
			if err != nil || account.PasswordHash != "retained-password-hash" {
				t.Fatal("retained login data changed")
			}
			if _, err = store.GetSessionByTokenHash(context.Background(), "retained-token-hash"); err != nil {
				t.Fatal("retained session missing")
			}
			retainedTemplates := 0
			if source == versionEightSQL || source == versionNineSQL || source == versionTenSQL || source == versionElevenSQL || source == versionTwelveSQL || source == versionThirteenSQL {
				retainedTemplates = 1 // current template sources survive the upgrade
			}
			if n := scalar[int](t, owner, `SELECT count(*) FROM template_sources WHERE source_kind='git' AND source_url='https://example.invalid/retained.git'`); n != retainedTemplates {
				t.Fatal("template source retention changed", n)
			}
			if n := scalar[int](t, owner, `SELECT count(*) FROM endpoint_hosts`); n != 0 {
				t.Fatal("upgrade invented endpoint reservations", n)
			}
			if source == versionTwoSQL && scalar[int](t, owner, `SELECT count(*) FROM platform_git_settings WHERE url='https://git.example/retained' AND version=7`) != 1 {
				t.Fatal("retained Git settings changed")
			}
			persistencetest.Registration(t, store)
			fx := persistencetest.WorkloadSnapshots(t, store)
			store.Close()
			reopened, err := Open(context.Background(), console)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			persistencetest.AssertReloaded(t, reopened, fx)
		})
	}
}

func TestActiveBaselineMatchesFrozenVersion(t *testing.T) {
	db := rolesOnly(t)
	if _, err := Setup(context.Background(), db.Owner, setupRoles(db)); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(context.Background(), db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if err := compareSchemaSQL(context.Background(), tx, "public", versionSQL); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeRollbackOnGrantFailure(t *testing.T) {
	owner, _, roles := legacyDatabase(t, sourceOldSQL)
	// A valid ordinary role with wrong privileges is refused at final verification.
	conn, err := pgx.Connect(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(context.Background(), `GRANT DELETE ON schema_baseline TO `+pgx.Identifier{roles.Console}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if _, err = Setup(context.Background(), owner, roles); err == nil {
		t.Fatal("expected grant verification failure")
	}
	if got := scalar[string](t, owner, `SELECT baseline_sha256 FROM schema_baseline`); got != digest(sourceOldSQL) {
		t.Fatal("marker committed after failure")
	}
	if scalar[bool](t, owner, `SELECT to_regclass('schema_upgrade_history') IS NOT NULL`) {
		t.Fatal("DDL committed after failure")
	}
	if n := scalar[int](t, owner, `SELECT count(*) FROM applications`); n != 1 {
		t.Fatal("data changed")
	}
}

func TestUpgradePreservesStateAndRuntimeIsolation(t *testing.T) {
	for name, source := range map[string]string{"staging": sourceOldSQL, "preview": sourceCurrentSQL, "version-1": versionOneSQL, "version-2": versionTwoSQL, "version-3": versionThreeSQL, "version-4": versionFourSQL, "version-5": versionFiveSQL, "version-6": versionSixSQL} {
		t.Run(name, func(t *testing.T) {
			f := newStateFixture(t)
			f.console.Close()
			f.state.Close()
			ctx := context.Background()
			owner := connectAs(t, f.db.Owner)
			tx, err := owner.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			// Reconstruct only the retired empty source table in this disposable fixture.
			// Use the frozen version-7 DDL rather than mutating a released reference.
			start := strings.Index(versionSevenSQL, "CREATE TABLE render_bundles (")
			end := strings.Index(versionSevenSQL[start:], "-- Terraform v2 resource identity") + start
			if _, err = tx.Exec(ctx, `ALTER TABLE user_accounts DROP CONSTRAINT user_accounts_oidc_identity, DROP COLUMN oidc_issuer, DROP COLUMN oidc_subject; DROP TABLE endpoint_paths; DROP TABLE endpoint_hosts; ALTER TABLE applications ADD COLUMN subdomain text NOT NULL DEFAULT ''; ALTER TABLE applications ALTER COLUMN subdomain DROP DEFAULT; CREATE UNIQUE INDEX applications_subdomain_key ON applications(subdomain) WHERE status <> 'DELETED'; ALTER TABLE environments ADD COLUMN public_routes_pending boolean NOT NULL DEFAULT false; DROP TABLE template_sources; DROP FUNCTION template_source_immutable(); ALTER TABLE workload_drafts RENAME COLUMN workload_document TO score_document;`+versionSevenSQL[start:end]); err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec(ctx, `GRANT SELECT,INSERT ON render_bundles TO `+pgx.Identifier{f.db.ConsoleRole}.Sanitize()); err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec(ctx, `ALTER TABLE connections DROP CONSTRAINT connections_kind_check;
ALTER TABLE connections ADD CONSTRAINT connections_kind_check CHECK (kind IN ('AWS','KUBERNETES'));
ALTER TABLE connections DROP CONSTRAINT connections_authentication_type_check;
ALTER TABLE connections ADD CONSTRAINT connections_authentication_type_check CHECK ((kind='KUBERNETES' AND authentication_type='KUBECONFIG') OR (kind='AWS' AND authentication_type IN ('AWS_ACCESS_KEY','AWS_EC2_ROLE')))`); err != nil {
				t.Fatal(err)
			}
			if source != versionSixSQL {
				if _, err = tx.Exec(ctx, `DROP TABLE environment_definition_selections,resource_definition_policies,resource_definition_versions;DROP FUNCTION definition_revision_immutable_guard()`); err != nil {
					t.Fatal(err)
				}
			}
			if source != versionFiveSQL && source != versionSixSQL {
				if _, err = tx.Exec(ctx, `DROP TABLE application_delivery_repositories; DROP TABLE platform_delivery_defaults; DROP FUNCTION application_delivery_repository_guard(); ALTER TABLE applications DROP CONSTRAINT applications_id_organization_key`); err != nil {
					t.Fatal(err)
				}
			}
			// Reconstruct historical shape only inside this disposable owned fixture.
			if source != versionFourSQL && source != versionFiveSQL && source != versionSixSQL {
				if _, err = tx.Exec(ctx, `ALTER TABLE active_resources DROP CONSTRAINT active_resources_catalog_release_fk, DROP CONSTRAINT active_resources_definition_provenance_check, DROP COLUMN catalog_source, DROP COLUMN catalog_tag, DROP COLUMN catalog_definition_key, ALTER COLUMN resource_definition_id SET NOT NULL; DROP TABLE environment_catalog_bindings; DROP TABLE catalog_releases; DROP TABLE catalog_sources; DROP FUNCTION catalog_release_immutable_guard()`); err != nil {
					t.Fatal(err)
				}
			}
			if source != versionThreeSQL && source != versionFourSQL && source != versionFiveSQL && source != versionSixSQL {
				for _, function := range reconciliationFunctions {
					if _, err = tx.Exec(ctx, `DROP FUNCTION `+function+` CASCADE`); err != nil {
						t.Fatal(err)
					}
				}
				for i := len(reconciliationTables) - 1; i >= 0; i-- {
					if _, err = tx.Exec(ctx, `DROP TABLE `+pgx.Identifier{reconciliationTables[i]}.Sanitize()+` CASCADE`); err != nil {
						t.Fatal(err)
					}
				}
				if _, err = tx.Exec(ctx, `ALTER TABLE environments DROP COLUMN desired_delivery, DROP COLUMN applied_delivery, DROP COLUMN delivery_config_revision, DROP COLUMN delivery_epoch`); err != nil {
					t.Fatal(err)
				}
				if _, err = tx.Exec(ctx, `REVOKE SELECT(version) ON environments FROM `+pgx.Identifier{f.db.StateRole}.Sanitize()); err != nil {
					t.Fatal(err)
				}
				if _, err = tx.Exec(ctx, `REVOKE SELECT(kind) ON environment_operations FROM `+pgx.Identifier{f.db.StateRole}.Sanitize()); err != nil {
					t.Fatal(err)
				}
				if source != versionTwoSQL {
					if _, err = tx.Exec(ctx, `DROP TABLE platform_git_settings`); err != nil {
						t.Fatal(err)
					}
				}
				if source != versionOneSQL && source != versionTwoSQL {
					if _, err = tx.Exec(ctx, `DROP TABLE schema_upgrade_history`); err != nil {
						t.Fatal(err)
					}
				}
				if source == sourceOldSQL {
					for _, q := range []string{
						`DROP INDEX applications_subdomain_key`,
						`DROP INDEX applications_organization_lower_name_key`,
						`ALTER TABLE applications DROP COLUMN status, DROP COLUMN deletion, ADD CONSTRAINT applications_subdomain_key UNIQUE(subdomain), ADD CONSTRAINT applications_organization_id_name_key UNIQUE(organization_id,name)`,
						`CREATE UNIQUE INDEX applications_organization_lower_name_key ON applications(organization_id,lower(name))`,
						`ALTER TABLE render_bundles DROP CONSTRAINT render_bundles_check, DROP COLUMN source_kind, DROP CONSTRAINT render_bundles_source_url_check, ADD CONSTRAINT render_bundles_source_url_check CHECK (source_url ~ '^https://' AND length(source_url)<=2048)`,
					} {
						if _, err = tx.Exec(ctx, q); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			// The populated fixture starts on the current schema. Restore the
			// guard bodies from the targeted release before checking its shape.
			for _, name := range []string{"terraform_retained", "terraform_dependency_guard", "delivery_immutable_guard", "reconciliation_artifact_guard"} {
				declaration := "CREATE FUNCTION " + name + "()"
				_, body, found := strings.Cut(source, declaration)
				if !found {
					continue
				}
				body, _, found = strings.Cut(body, "$$;")
				if !found {
					t.Fatalf("frozen guard %s has no end", name)
				}
				if _, err = tx.Exec(ctx, "CREATE OR REPLACE FUNCTION "+name+"()"+body+"$$;"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = tx.Exec(ctx, `DROP FUNCTION purge_one_application(text,text,uuid,text,boolean);
DROP FUNCTION application_purge_scope_matches(uuid);
DROP TABLE application_purge_policy;`); err != nil {
				t.Fatal(err)
			}

			if err = compareSchemaSQL(ctx, tx, "public", source); err != nil {
				t.Fatal(err)
			}
			catalog, err := catalogDump(ctx, tx, "public")
			if err != nil {
				t.Fatal(err)
			}
			identity := "orchestrator-fresh-baseline-v02"
			if source == versionSixSQL {
				identity = "orchestrator-schema-v6"
				if _, err = tx.Exec(ctx, `DELETE FROM schema_upgrade_history WHERE version>6`); err != nil {
					t.Fatal(err)
				}
			}
			if source == versionFiveSQL {
				identity = "orchestrator-schema-v5"
				if _, err = tx.Exec(ctx, `DELETE FROM schema_upgrade_history WHERE version>5`); err != nil {
					t.Fatal(err)
				}
			}
			if source == versionFourSQL {
				identity = "orchestrator-schema-v4"
				if _, err = tx.Exec(ctx, `DELETE FROM schema_upgrade_history WHERE version>4`); err != nil {
					t.Fatal(err)
				}
			}
			if source == versionThreeSQL {
				identity = "orchestrator-schema-v3"
				if _, err = tx.Exec(ctx, `DELETE FROM schema_upgrade_history WHERE version>3`); err != nil {
					t.Fatal(err)
				}
			}
			if source == versionTwoSQL {
				identity = "orchestrator-schema-v2"
				if _, err = tx.Exec(ctx, `DELETE FROM schema_upgrade_history WHERE version>2`); err != nil {
					t.Fatal(err)
				}
			}
			if source == versionOneSQL {
				identity = "orchestrator-schema-v1"
				if _, err = tx.Exec(ctx, `DELETE FROM schema_upgrade_history WHERE version>1`); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = tx.Exec(ctx, `UPDATE schema_baseline SET baseline=$3,baseline_sha256=$1,catalog_sha256=$2`, digest(source), digest(strings.Join(catalog, "\n")), identity); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			before := retainedFingerprints(t, f.db.Owner)
			if _, err = Setup(ctx, f.db.Owner, setupRoles(f.db)); err != nil {
				t.Fatal(err)
			}
			if scalar[int](t, f.db.Owner, `SELECT count(*) FROM environments WHERE desired_delivery<> '{"mode":"DIRECT","selfHeal":false}'::jsonb OR applied_delivery<> '{"mode":"DIRECT","selfHeal":false}'::jsonb OR delivery_epoch<>0 OR delivery_config_revision<>0`) != 0 {
				t.Fatal("upgrade enabled delivery on retained Environments")
			}
			after := retainedFingerprints(t, f.db.Owner)
			for table, hash := range before {
				if after[table] != hash {
					t.Errorf("retained rows changed in %s", table)
				}
			}
			console, err := Open(ctx, f.db.Console)
			if err != nil {
				t.Fatal(err)
			}
			defer console.Close()
			state, err := OpenState(ctx, f.db.State)
			if err != nil {
				t.Fatal(err)
			}
			defer state.Close()
			if state.Identity() != console.Identity() {
				t.Fatal("installation identity differs")
			}
			denied(t, connectAs(t, f.db.Console), "history write", `DELETE FROM schema_upgrade_history`)
			denied(t, connectAs(t, f.db.State), "history write", `UPDATE schema_upgrade_history SET version=3 WHERE version=2`)
			denied(t, connectAs(t, f.db.State), "Git credentials metadata", `SELECT credential_ref FROM platform_git_settings`)
			denied(t, connectAs(t, f.db.Console), "private ciphertext", `SELECT ciphertext FROM terraform_states`)
		})
	}
}

func retainedFingerprints(t *testing.T, url string) map[string]string {
	t.Helper()
	conn := connectAs(t, url)
	rows, err := conn.Query(context.Background(), `SELECT tablename FROM pg_tables WHERE schemaname='public' AND tablename NOT IN ('schema_baseline','schema_upgrade_history','resource_definition_versions','resource_definition_policies','environment_definition_selections')`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var table string
		if err = rows.Scan(&table); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, table)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	result := map[string]string{}
	for _, table := range tables {
		expr := `to_jsonb(t)`
		if table == "user_accounts" {
			// Compare every retained pre-v11 field. Additive identity defaults
			// are checked separately by TestOIDCUpgradeFromPopulatedVersionTen.
			expr += ` - 'oidc_issuer' - 'oidc_subject'`
		}
		if table == "active_resources" {
			expr += ` - 'catalog_source' - 'catalog_tag' - 'catalog_definition_key'`
		}
		if table == "environments" {
			expr += ` - 'desired_delivery' - 'applied_delivery' - 'delivery_config_revision' - 'delivery_epoch' - 'public_routes_pending'`
		}
		if table == "applications" {
			expr += ` - 'status' - 'deletion' - 'subdomain'` // subdomain retired in v10
		}
		if table == "template_sources" || table == "render_bundles" {
			expr += ` - 'source_kind'`
		}
		var hash string
		q := `SELECT md5(COALESCE(jsonb_agg(x ORDER BY x::text)::text,'')) FROM (SELECT ` + expr + ` AS x FROM ` + pgx.Identifier{table}.Sanitize() + ` t) data`
		if err = conn.QueryRow(context.Background(), q).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		if table == "render_bundles" {
			table = "template_sources"
		}
		result[table] = hash
	}
	return result
}

func TestUpgradeRejectsUnknownOrDamagedSource(t *testing.T) {
	for name, mutation := range map[string]string{
		"unknown":        `UPDATE schema_baseline SET baseline_sha256=repeat('0',64)`,
		"drift":          `ALTER TABLE applications ADD COLUMN unexpected text`,
		"forged-catalog": `ALTER TABLE applications ADD COLUMN unexpected text`,
	} {
		t.Run(name, func(t *testing.T) {
			owner, _, roles := legacyDatabase(t, sourceOldSQL)
			conn := connectAs(t, owner)
			if _, err := conn.Exec(context.Background(), mutation); err != nil {
				t.Fatal(err)
			}
			if name == "forged-catalog" {
				tx, err := conn.Begin(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				catalog, err := catalogDump(context.Background(), tx, "public")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = tx.Exec(context.Background(), `UPDATE schema_baseline SET catalog_sha256=$1`, digest(strings.Join(catalog, "\n"))); err != nil {
					t.Fatal(err)
				}
				if err = tx.Commit(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Setup(context.Background(), owner, roles); err == nil {
				t.Fatal("unexpected adoption of unsupported schema")
			}
			if scalar[bool](t, owner, `SELECT to_regclass('schema_upgrade_history') IS NOT NULL`) {
				t.Fatal("DDL changed on rejection")
			}
		})
	}
}

func TestBaselineCommentChangesDoNotRequireUpgrade(t *testing.T) {
	original := baselineSQL
	defer func() { baselineSQL = original }()
	baselineSQL = "-- formatting-only change\n\n" + original
	db := rolesOnly(t)
	if _, err := Setup(context.Background(), db.Owner, setupRoles(db)); err != nil {
		t.Fatal(err)
	}
	baselineSQL = original + "\n-- another comment\n"
	if changed, err := Setup(context.Background(), db.Owner, setupRoles(db)); err != nil || changed {
		t.Fatalf("comment-only update = %v %v", changed, err)
	}
	store, err := Open(context.Background(), db.Console)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
}

func TestUpgradeHistoryTamperingIsRejected(t *testing.T) {
	for name, mutation := range map[string]string{
		"checksum":       `UPDATE schema_upgrade_history SET migration_sha256=repeat('0',64)`,
		"future-version": `UPDATE schema_upgrade_history SET version=15 WHERE version=14`,
		"source":         `UPDATE schema_upgrade_history SET source_sha256=repeat('0',64)`,
		"missing":        `DELETE FROM schema_upgrade_history`,
	} {
		t.Run(name, func(t *testing.T) {
			db := freshDatabase(t)
			sqlOn(t, db.Admin, mutation)
			if _, err := Open(context.Background(), db.Console); err == nil {
				t.Fatal("runtime accepted altered history")
			}
			if _, err := Setup(context.Background(), db.Owner, setupRoles(db)); err == nil {
				t.Fatal("owner accepted altered history")
			}
		})
	}
}

func TestUpgradeBackupRestore(t *testing.T) {
	ownerURL, _, roles := legacyDatabase(t, sourceOldSQL)
	source, err := url.Parse(ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	container := os.Getenv("ORCHESTRATOR_POSTGRES_TEST_CONTAINER")
	runTool := func(tool, database string, input []byte, args ...string) []byte {
		t.Helper()
		var cmd *exec.Cmd
		if container != "" {
			dockerArgs := []string{"exec", "-i", container, tool, "-U", source.User.Username(), "-d", database}
			cmd = exec.Command("docker", append(dockerArgs, args...)...)
		} else {
			if _, err := exec.LookPath(tool); err != nil {
				t.Fatal("backup/restore test requires PostgreSQL client tools or ORCHESTRATOR_POSTGRES_TEST_CONTAINER")
			}
			cmd = exec.Command(tool, args...)
			password, _ := source.User.Password()
			cmd.Env = append(os.Environ(), "PGHOST="+source.Hostname(), "PGPORT="+source.Port(), "PGUSER="+source.User.Username(), "PGPASSWORD="+password, "PGDATABASE="+database, "PGSSLMODE=disable")
		}
		cmd.Stdin = bytes.NewReader(input)
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s failed; private output omitted", tool)
		}
		return output
	}
	backup := runTool("pg_dump", strings.TrimPrefix(source.Path, "/"), nil, "-Fc")
	runTool("pg_restore", strings.TrimPrefix(source.Path, "/"), backup, "--list")
	before := retainedFingerprints(t, ownerURL)
	if _, err := Setup(context.Background(), ownerURL, roles); err != nil {
		t.Fatal(err)
	}
	admin := connectAs(t, persistencetest.PostgresTestURL(t))
	restoredName := "restore_" + strings.ReplaceAll(ids.New(), "-", "")
	if _, err = admin.Exec(context.Background(), `CREATE DATABASE `+pgx.Identifier{restoredName}.Sanitize()+` OWNER `+pgx.Identifier{source.User.Username()}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := admin.Exec(context.Background(), `DROP DATABASE `+pgx.Identifier{restoredName}.Sanitize()+` WITH (FORCE)`)
		if err != nil {
			t.Error("restore fixture cleanup failed")
		}
	})
	for _, q := range []string{`REVOKE ALL ON DATABASE ` + pgx.Identifier{restoredName}.Sanitize() + ` FROM PUBLIC`, `GRANT CONNECT ON DATABASE ` + pgx.Identifier{restoredName}.Sanitize() + ` TO ` + pgx.Identifier{roles.Console}.Sanitize() + `,` + pgx.Identifier{roles.State}.Sanitize()} {
		if _, err = admin.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	runTool("pg_restore", restoredName, backup, "--no-owner", "--exit-on-error")
	source.Path = "/" + restoredName
	restoredURL := source.String()
	if scalar[string](t, restoredURL, `SELECT baseline_sha256 FROM schema_baseline`) != digest(sourceOldSQL) {
		t.Fatal("backup did not restore the source version")
	}
	after := retainedFingerprints(t, restoredURL)
	for table, hash := range before {
		if after[table] != hash {
			t.Errorf("restored data differs in %s", table)
		}
	}
	if _, err = Setup(context.Background(), restoredURL, roles); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeHistoryGrantFailureIsClassified(t *testing.T) {
	db := freshDatabase(t)
	sqlOn(t, db.Admin, `REVOKE SELECT ON schema_upgrade_history FROM `+pgx.Identifier{db.ConsoleRole}.Sanitize())
	if _, err := Open(context.Background(), db.Console); !errors.Is(err, ErrRuntimeRole) {
		t.Fatalf("expected runtime grant error, got %v", err)
	}
}

func TestVersionTwoRollbackPreservesVersionOne(t *testing.T) {
	owner, _, roles := legacyDatabase(t, versionOneSQL)
	sqlOn(t, owner, `GRANT DELETE ON schema_baseline TO `+pgx.Identifier{roles.Console}.Sanitize())
	if _, err := Setup(context.Background(), owner, roles); err == nil {
		t.Fatal("expected grant verification failure")
	}
	if scalar[string](t, owner, `SELECT baseline_sha256 FROM schema_baseline`) != digest(versionOneSQL) {
		t.Fatal("source marker changed")
	}
	if scalar[bool](t, owner, `SELECT to_regclass('platform_git_settings') IS NOT NULL`) {
		t.Fatal("migration DDL was committed")
	}
	if scalar[int](t, owner, `SELECT count(*) FROM schema_upgrade_history`) != 1 {
		t.Fatal("history changed")
	}
	if scalar[int](t, owner, `SELECT count(*) FROM applications WHERE version=7`) != 1 {
		t.Fatal("retained data changed")
	}
}

func TestVersionThreeRollbackPreservesVersionTwo(t *testing.T) {
	owner, _, roles := legacyDatabase(t, versionTwoSQL)
	before := retainedFingerprints(t, owner)
	sqlOn(t, owner, `GRANT DELETE ON schema_baseline TO `+pgx.Identifier{roles.Console}.Sanitize())
	if _, err := Setup(context.Background(), owner, roles); err == nil {
		t.Fatal("expected grant verification failure")
	}
	if scalar[string](t, owner, `SELECT baseline_sha256 FROM schema_baseline`) != digest(versionTwoSQL) {
		t.Fatal("source marker changed")
	}
	if scalar[bool](t, owner, `SELECT to_regclass('delivery_bindings') IS NOT NULL`) {
		t.Fatal("migration DDL committed")
	}
	if scalar[int](t, owner, `SELECT count(*) FROM schema_upgrade_history`) != 2 {
		t.Fatal("history changed")
	}
	after := retainedFingerprints(t, owner)
	for table, hash := range before {
		if after[table] != hash {
			t.Errorf("retained rows changed in %s", table)
		}
	}
}

func TestVersionFourRollbackPreservesVersionThree(t *testing.T) {
	owner, _, roles := legacyDatabase(t, versionThreeSQL)
	before := retainedFingerprints(t, owner)
	sqlOn(t, owner, `GRANT DELETE ON schema_baseline TO `+pgx.Identifier{roles.Console}.Sanitize())
	if _, err := Setup(context.Background(), owner, roles); err == nil {
		t.Fatal("expected grant validation failure")
	}
	if scalar[string](t, owner, `SELECT baseline_sha256 FROM schema_baseline`) != digest(versionThreeSQL) {
		t.Fatal("source marker changed")
	}
	if scalar[bool](t, owner, `SELECT to_regclass('catalog_sources') IS NOT NULL`) {
		t.Fatal("catalog DDL committed")
	}
	if scalar[int](t, owner, `SELECT count(*) FROM schema_upgrade_history`) != 3 {
		t.Fatal("history changed")
	}
	after := retainedFingerprints(t, owner)
	for table, hash := range before {
		if after[table] != hash {
			t.Errorf("retained data changed in %s", table)
		}
	}
}

func TestVersionFiveRollbackPreservesVersionFour(t *testing.T) {
	owner, _, roles := legacyDatabase(t, versionFourSQL)
	before := retainedFingerprints(t, owner)
	sqlOn(t, owner, `GRANT DELETE ON schema_baseline TO `+pgx.Identifier{roles.Console}.Sanitize())
	if _, err := Setup(context.Background(), owner, roles); err == nil {
		t.Fatal("expected grant verification failure")
	}
	if scalar[string](t, owner, `SELECT baseline_sha256 FROM schema_baseline`) != digest(versionFourSQL) {
		t.Fatal("source marker changed")
	}
	if scalar[bool](t, owner, `SELECT to_regclass('application_delivery_repositories') IS NOT NULL`) {
		t.Fatal("migration DDL committed")
	}
	if scalar[int](t, owner, `SELECT count(*) FROM schema_upgrade_history`) != 4 {
		t.Fatal("history changed")
	}
	after := retainedFingerprints(t, owner)
	for table, hash := range before {
		if after[table] != hash {
			t.Errorf("retained data changed in %s", table)
		}
	}
}

func TestVersionSevenRollbackPreservesVersionSix(t *testing.T) {
	owner, _, roles := legacyDatabase(t, versionSixSQL)
	before := retainedFingerprints(t, owner)
	sqlOn(t, owner, `GRANT DELETE ON schema_baseline TO `+pgx.Identifier{roles.Console}.Sanitize())
	if _, err := Setup(context.Background(), owner, roles); err == nil {
		t.Fatal("expected grant verification failure")
	}
	if scalar[string](t, owner, `SELECT baseline_sha256 FROM schema_baseline`) != digest(versionSixSQL) {
		t.Fatal("source marker changed")
	}
	if scalar[int](t, owner, `SELECT count(*) FROM schema_upgrade_history`) != 6 {
		t.Fatal("history changed")
	}
	if scalar[bool](t, owner, `SELECT count(*)>0 FROM pg_constraint WHERE conrelid='connections'::regclass AND conname='connections_kind_check' AND pg_get_constraintdef(oid) LIKE '%GIT%'`) {
		t.Fatal("migration DDL committed")
	}
	after := retainedFingerprints(t, owner)
	for table, hash := range before {
		if after[table] != hash {
			t.Errorf("retained data changed in %s", table)
		}
	}
}

func TestVersionSevenPreservesConnectionsAndAdmitsGit(t *testing.T) {
	owner, console, roles := legacyDatabase(t, versionSixSQL)
	sqlOn(t, owner, `INSERT INTO connections(id,organization_id,connection_key,name,kind,authentication_type,config,secret_ref,status,verification) VALUES('88888888-8888-4888-8888-888888888888','22222222-2222-4222-8222-222222222222','retained-cluster','Retained cluster','KUBERNETES','KUBECONFIG','{}','private-credential-ref','READY','{}')`)
	before := retainedFingerprints(t, owner)
	if _, err := Setup(context.Background(), owner, roles); err != nil {
		t.Fatal(err)
	}
	after := retainedFingerprints(t, owner)
	for table, hash := range before {
		if after[table] != hash {
			t.Fatalf("retained rows changed in %s", table)
		}
	}
	store, err := Open(context.Background(), console)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	conn := application.Connection{ID: ids.New(), OrganizationKey: "retained-org", Key: "team-git", Name: "Team Git", Kind: application.ConnectionGit, AuthenticationType: application.AuthGitToken, Version: 1, Config: map[string]any{"url": "https://github.com/team"}, SecretRef: "scoped-private-ref", Status: application.ConnectionReady, Verification: map[string]any{"verified": false}}
	if err := store.CreateConnection(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetConnection(context.Background(), "retained-org", "team-git")
	if err != nil || got.ID != conn.ID || got.Kind != application.ConnectionGit || got.AuthenticationType != application.AuthGitToken {
		t.Fatal("Git connection did not survive persistence", err)
	}
	denied(t, connectAs(t, console), "runtime cannot change connection schema", `ALTER TABLE connections DROP CONSTRAINT connections_kind_check`)
	if changed, err := Setup(context.Background(), owner, roles); err != nil || changed {
		t.Fatal("repeat setup changed schema", err)
	}
}

func isClusterSetupTable(name string) bool {
	for _, table := range clusterSetupTables {
		if table == name {
			return true
		}
	}
	return false
}
