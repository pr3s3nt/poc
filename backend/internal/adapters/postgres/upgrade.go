package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Frozen references and transitions must never be edited after release.
//
//go:embed migrations/version-001.sql
var versionOneSQL string

//go:embed migrations/version-002.sql
var versionTwoSQL string

//go:embed migrations/version-003.sql
var versionThreeSQL string

//go:embed migrations/version-004.sql
var versionFourSQL string

//go:embed migrations/version-005.sql
var versionFiveSQL string

//go:embed migrations/version-006.sql
var versionSixSQL string

//go:embed migrations/version-007.sql
var versionSevenSQL string

//go:embed migrations/version-008.sql
var versionEightSQL string

//go:embed migrations/version-009.sql
var versionNineSQL string

//go:embed migrations/version-010.sql
var versionTenSQL string

//go:embed migrations/version-011.sql
var versionElevenSQL string

//go:embed migrations/version-012.sql
var versionTwelveSQL string

//go:embed migrations/version-013.sql
var versionThirteenSQL string

//go:embed migrations/version-014.sql
var versionSQL string

//go:embed migrations/014-drop-argocd-cluster-setup.sql
var dropClusterSetupUpgradeSQL string

//go:embed migrations/013-argocd-cluster-setup.sql
var clusterSetupUpgradeSQL string

//go:embed migrations/012-web-application-purge.sql
var webPurgeUpgradeSQL string

//go:embed migrations/011-oidc-identity.sql
var oidcIdentityUpgradeSQL string

//go:embed migrations/010-retire-public-routes.sql
var retirePublicRoutesUpgradeSQL string

//go:embed migrations/009-endpoint-reservations.sql
var endpointReservationsUpgradeSQL string

//go:embed migrations/008-generic-workload.sql
var genericWorkloadUpgradeSQL string

//go:embed migrations/007-git-connections.sql
var gitConnectionsUpgradeSQL string

//go:embed migrations/006-definition-versions.sql
var definitionVersionsUpgradeSQL string

//go:embed migrations/005-managed-delivery.sql
var managedDeliveryUpgradeSQL string

//go:embed migrations/004-catalog-releases.sql
var catalogUpgradeSQL string

//go:embed migrations/003-reconciliation.sql
var reconciliationUpgradeSQL string

//go:embed migrations/002-git-settings.sql
var gitSettingsUpgradeSQL string

//go:embed migrations/source-1516dec.sql
var sourceOldSQL string

//go:embed migrations/source-2a111db.sql
var sourceCurrentSQL string

//go:embed migrations/001-product.sql
var productUpgradeSQL string

//go:embed migrations/001-history.sql
var historyUpgradeSQL string

var ErrUpgradeRequired = errors.New("postgres: database upgrade required; stop old writers, take a verified backup and run owner setup (-setup-database) before starting this version")

func supportedSource(sum string) string {
	for _, sql := range []string{sourceOldSQL, sourceCurrentSQL} {
		if digest(sql) == sum {
			return sql
		}
	}
	return ""
}
func migrationChecksum() string { return digest(productUpgradeSQL + "\n" + historyUpgradeSQL) }

// recordUpgrade records all transitions for a fresh current installation.
func recordUpgrade(ctx context.Context, tx pgx.Tx, source string) error {
	if source == digest(versionSQL) {
		source = digest(versionOneSQL)
	}
	if err := recordVersionOne(ctx, tx, source); err != nil {
		return err
	}
	if err := recordVersionTwo(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionThree(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionFour(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionFive(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionSix(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionSeven(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionEight(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionNine(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionTen(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionEleven(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionTwelve(ctx, tx); err != nil {
		return err
	}
	if err := recordVersionThirteen(ctx, tx); err != nil {
		return err
	}
	return recordVersionFourteen(ctx, tx)
}
func recordVersionOne(ctx context.Context, tx pgx.Tx, source string) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(1,$1,$2)`, migrationChecksum(), source)
	if err != nil {
		return fmt.Errorf("postgres: record upgrade 1 (%s)", sqlState(err))
	}
	return nil
}
func recordVersionTwo(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(2,$1,$2)`, digest(gitSettingsUpgradeSQL), digest(versionOneSQL))
	if err != nil {
		return fmt.Errorf("postgres: record upgrade 2 (%s)", sqlState(err))
	}
	return nil
}
func recordVersionThree(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(3,$1,$2)`, digest(reconciliationUpgradeSQL), digest(versionTwoSQL))
	if err != nil {
		return fmt.Errorf("postgres: record upgrade 3 (%s)", sqlState(err))
	}
	return nil
}
func recordVersionFour(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(4,$1,$2)`, digest(catalogUpgradeSQL), digest(versionThreeSQL))
	if err != nil {
		return fmt.Errorf("postgres: record upgrade 4 (%s)", sqlState(err))
	}
	return nil
}
func recordVersionFive(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(5,$1,$2)`, digest(managedDeliveryUpgradeSQL), digest(versionFourSQL))
	return err
}
func recordVersionSix(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(6,$1,$2)`, digest(definitionVersionsUpgradeSQL), digest(versionFiveSQL))
	return err
}
func recordVersionSeven(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(7,$1,$2)`, digest(gitConnectionsUpgradeSQL), digest(versionSixSQL))
	return err
}
func recordVersionEight(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(8,$1,$2)`, digest(genericWorkloadUpgradeSQL), digest(versionSevenSQL))
	return err
}
func recordVersionNine(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(9,$1,$2)`, digest(endpointReservationsUpgradeSQL), digest(versionEightSQL))
	return err
}
func recordVersionTen(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(10,$1,$2)`, digest(retirePublicRoutesUpgradeSQL), digest(versionNineSQL))
	return err
}
func recordVersionEleven(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(11,$1,$2)`, digest(oidcIdentityUpgradeSQL), digest(versionTenSQL))
	return err
}
func recordVersionTwelve(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(12,$1,$2)`, digest(webPurgeUpgradeSQL), digest(versionElevenSQL))
	return err
}
func recordVersionThirteen(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(13,$1,$2)`, digest(clusterSetupUpgradeSQL), digest(versionTwelveSQL))
	return err
}
func recordVersionFourteen(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_upgrade_history(version,migration_sha256,source_sha256) VALUES(14,$1,$2)`, digest(dropClusterSetupUpgradeSQL), digest(versionThirteenSQL))
	return err
}
func verifyUpgradeHistory(ctx context.Context, tx pgx.Tx) error {
	return verifyHistoryThrough(ctx, tx, 14)
}
func verifyHistoryThrough(ctx context.Context, tx pgx.Tx, want int) error {
	rows, err := tx.Query(ctx, `SELECT version,migration_sha256,source_sha256 FROM schema_upgrade_history ORDER BY version`)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42501" {
			return err
		}
		return resetRequired("upgrade history is missing or unreadable")
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var v int
		var checksum, source string
		if err := rows.Scan(&v, &checksum, &source); err != nil {
			return resetRequired("upgrade history is unreadable")
		}
		count++
		valid := v == count && v <= want
		switch v {
		case 1:
			valid = valid && checksum == migrationChecksum() && (source == digest(versionOneSQL) || supportedSource(source) != "")
		case 2:
			valid = valid && checksum == digest(gitSettingsUpgradeSQL) && source == digest(versionOneSQL)
		case 3:
			valid = valid && checksum == digest(reconciliationUpgradeSQL) && source == digest(versionTwoSQL)
		case 4:
			valid = valid && checksum == digest(catalogUpgradeSQL) && source == digest(versionThreeSQL)
		case 5:
			valid = valid && checksum == digest(managedDeliveryUpgradeSQL) && source == digest(versionFourSQL)
		case 6:
			valid = valid && checksum == digest(definitionVersionsUpgradeSQL) && source == digest(versionFiveSQL)
		case 14:
			valid = valid && checksum == digest(dropClusterSetupUpgradeSQL) && source == digest(versionThirteenSQL)
		case 13:
			valid = valid && checksum == digest(clusterSetupUpgradeSQL) && source == digest(versionTwelveSQL)
		case 12:
			valid = valid && checksum == digest(webPurgeUpgradeSQL) && source == digest(versionElevenSQL)
		case 11:
			valid = valid && checksum == digest(oidcIdentityUpgradeSQL) && source == digest(versionTenSQL)
		case 10:
			valid = valid && checksum == digest(retirePublicRoutesUpgradeSQL) && source == digest(versionNineSQL)
		case 9:
			valid = valid && checksum == digest(endpointReservationsUpgradeSQL) && source == digest(versionEightSQL)
		case 8:
			valid = valid && checksum == digest(genericWorkloadUpgradeSQL) && source == digest(versionSevenSQL)
		case 7:
			valid = valid && checksum == digest(gitConnectionsUpgradeSQL) && source == digest(versionSixSQL)
		default:
			valid = false
		}
		if !valid {
			return resetRequired("upgrade history does not match this release")
		}
	}
	if err := rows.Err(); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42501" {
			return err
		}
		return resetRequired("upgrade history does not match this release")
	}
	if count != want {
		return resetRequired("upgrade history does not match this release")
	}
	return nil
}

// compareSchemaSQL builds a private reference inside a savepoint of the same
// transaction; no data from the user's schema is copied. Only structural
// metadata is compared. Rolling the savepoint back removes the reference and
// releases its locks, so a long upgrade chain does not fill the lock table.
func compareSchemaSQL(ctx context.Context, tx pgx.Tx, schema, sql string) error {
	actual, err := catalogDump(ctx, tx, schema)
	if err != nil {
		return err
	}
	expected, err := referenceCatalog(ctx, tx, "orch_upgrade_reference", sql)
	if err != nil {
		return err
	}
	if err = useSchema(ctx, tx, schema); err != nil {
		return err
	}
	if diff := firstDifference(expected, actual); diff != "" {
		return resetRequired("schema differs at " + diff)
	}
	return nil
}

// referenceCatalog creates schema ref, runs sql in it and returns its catalog,
// then rolls the savepoint back. CREATE SCHEMA refuses any preexisting object:
// never touch an object we did not create.
func referenceCatalog(ctx context.Context, tx pgx.Tx, ref, sql string) ([]string, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: upgrade reference savepoint (%s)", sqlState(err))
	}
	defer sp.Rollback(ctx) //nolint:errcheck // a failed rollback fails the outer transaction
	if _, err = sp.Exec(ctx, `CREATE SCHEMA `+pgx.Identifier{ref}.Sanitize()); err != nil {
		return nil, fmt.Errorf("postgres: create upgrade reference (%s)", sqlState(err))
	}
	if err = useSchema(ctx, sp, ref); err != nil {
		return nil, err
	}
	if _, err = sp.Exec(ctx, sql); err != nil {
		return nil, fmt.Errorf("postgres: build upgrade reference (%s)", sqlState(err))
	}
	expected, err := catalogDump(ctx, sp, ref)
	if err != nil {
		return nil, err
	}
	if err = sp.Rollback(ctx); err != nil {
		return nil, fmt.Errorf("postgres: remove upgrade reference (%s)", sqlState(err))
	}
	return expected, nil
}

// upgradeDatabase runs only inside Setup's owner transaction and advisory lock.
func upgradeDatabase(ctx context.Context, tx pgx.Tx, schema string, roles Roles) (bool, error) {
	exists, err := relationExists(ctx, tx, schema, "schema_baseline")
	if err != nil {
		return false, err
	}
	if !exists {
		return false, resetRequired("existing schema has no baseline marker")
	}
	if err = useSchema(ctx, tx, schema); err != nil {
		return false, err
	}
	var identity, sum, catalog, name string
	// A malformed marker is rejected without exposing driver details or row values.
	err = tx.QueryRow(ctx, `SELECT baseline,baseline_sha256,catalog_sha256,schema_name FROM schema_baseline WHERE singleton`).Scan(&identity, &sum, &catalog, &name)
	if err != nil {
		return false, resetRequired("baseline marker is malformed")
	}
	if identity == baselineIdentity {
		return false, nil
	}
	source := supportedSource(sum)
	versionThirteen := identity == "orchestrator-schema-v13" && sum == digest(versionThirteenSQL)
	versionTwelve := identity == "orchestrator-schema-v12" && sum == digest(versionTwelveSQL)
	versionEleven := identity == "orchestrator-schema-v11" && sum == digest(versionElevenSQL)
	versionTen := identity == "orchestrator-schema-v10" && sum == digest(versionTenSQL)
	versionNine := identity == "orchestrator-schema-v9" && sum == digest(versionNineSQL)
	versionEight := identity == "orchestrator-schema-v8" && sum == digest(versionEightSQL)
	versionSeven := identity == "orchestrator-schema-v7" && sum == digest(versionSevenSQL)
	versionSix := identity == "orchestrator-schema-v6" && sum == digest(versionSixSQL)
	versionFive := identity == "orchestrator-schema-v5" && sum == digest(versionFiveSQL)
	versionFour := identity == "orchestrator-schema-v4" && sum == digest(versionFourSQL)
	versionThree := identity == "orchestrator-schema-v3" && sum == digest(versionThreeSQL)
	versionOne := identity == "orchestrator-schema-v1" && sum == digest(versionOneSQL)
	versionTwo := identity == "orchestrator-schema-v2" && sum == digest(versionTwoSQL)
	if versionThirteen {
		source = versionThirteenSQL
	}
	if versionTwelve {
		source = versionTwelveSQL
	}
	if versionEleven {
		source = versionElevenSQL
	}
	if versionTen {
		source = versionTenSQL
	}
	if versionNine {
		source = versionNineSQL
	}
	if versionEight {
		source = versionEightSQL
	}
	if versionSeven {
		source = versionSevenSQL
	}
	if versionSix {
		source = versionSixSQL
	}
	if versionFive {
		source = versionFiveSQL
	}
	if versionFour {
		source = versionFourSQL
	}
	if versionThree {
		source = versionThreeSQL
	}
	if versionOne {
		source = versionOneSQL
	}
	if versionTwo {
		source = versionTwoSQL
	}
	if (!versionOne && !versionTwo && !versionThree && !versionFour && !versionFive && !versionSix && !versionSeven && !versionEight && !versionNine && !versionTen && !versionEleven && !versionTwelve && !versionThirteen && (identity != "orchestrator-fresh-baseline-v02" || source == "")) || name != schema {
		return false, resetRequired("unsupported source version; a reviewed migration is required")
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM schema_baseline`).Scan(&count); err != nil || count != 1 {
		return false, resetRequired("baseline marker is malformed")
	}
	actual, err := catalogDump(ctx, tx, schema)
	if err != nil {
		return false, err
	}
	if digest(strings.Join(actual, "\n")) != catalog {
		return false, resetRequired("source catalog differs from its recorded identity")
	}
	if err = compareSchemaSQL(ctx, tx, schema, source); err != nil {
		return false, err
	}
	if versionThirteen {
		if err = verifyHistoryThrough(ctx, tx, 13); err != nil {
			return false, err
		}
		return finishDropClusterSetupUpgrade(ctx, tx, schema)
	}
	if versionTwelve {
		if err = verifyHistoryThrough(ctx, tx, 12); err != nil {
			return false, err
		}
		return finishClusterSetupUpgrade(ctx, tx, schema, roles)
	}
	if versionEleven {
		if err = verifyHistoryThrough(ctx, tx, 11); err != nil {
			return false, err
		}
		return finishWebPurgeUpgrade(ctx, tx, schema, roles)
	}
	if versionTen {
		if err = verifyHistoryThrough(ctx, tx, 10); err != nil {
			return false, err
		}
	} else if versionNine {
		if err = verifyHistoryThrough(ctx, tx, 9); err != nil {
			return false, err
		}
	} else if versionEight {
		if err = verifyHistoryThrough(ctx, tx, 8); err != nil {
			return false, err
		}
	} else if versionSeven {
		if err = verifyHistoryThrough(ctx, tx, 7); err != nil {
			return false, err
		}
	} else if versionSix {
		if err = verifyHistoryThrough(ctx, tx, 6); err != nil {
			return false, err
		}
	} else if versionFive {
		if err = verifyHistoryThrough(ctx, tx, 5); err != nil {
			return false, err
		}
	} else if versionFour {
		if err = verifyHistoryThrough(ctx, tx, 4); err != nil {
			return false, err
		}
	} else if versionThree {
		if err = verifyHistoryThrough(ctx, tx, 3); err != nil {
			return false, err
		}
	} else if versionTwo {
		if err = verifyHistoryThrough(ctx, tx, 2); err != nil {
			return false, err
		}
	} else if versionOne {
		if err = verifyHistoryThrough(ctx, tx, 1); err != nil {
			return false, err
		}
	} else {
		if sum == digest(sourceOldSQL) {
			if _, err = tx.Exec(ctx, productUpgradeSQL); err != nil {
				return false, fmt.Errorf("postgres: apply upgrade 1 (%s)", sqlState(err))
			}
		}
		if _, err = tx.Exec(ctx, historyUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: create upgrade history (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionOneSQL); err != nil {
			return false, err
		}
		if err = recordVersionOne(ctx, tx, sum); err != nil {
			return false, err
		}
	}
	if !versionTwo && !versionThree && !versionFour && !versionFive && !versionSix && !versionSeven && !versionEight && !versionNine && !versionTen {
		if _, err = tx.Exec(ctx, gitSettingsUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 2 (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionTwoSQL); err != nil {
			return false, err
		}
		if err = recordVersionTwo(ctx, tx); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `REVOKE ALL ON platform_git_settings FROM PUBLIC`); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `GRANT SELECT,INSERT,UPDATE,DELETE ON platform_git_settings TO `+pgx.Identifier{roles.Console}.Sanitize()); err != nil {
			return false, err
		}
	}
	if !versionThree && !versionFour && !versionFive && !versionSix && !versionSeven && !versionEight && !versionNine && !versionTen {
		if _, err = tx.Exec(ctx, reconciliationUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 3 (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionThreeSQL); err != nil {
			return false, err
		}
		if err = recordVersionThree(ctx, tx); err != nil {
			return false, err
		}
		// Newly introduced relations/functions start private. Grant only the new
		// tables and newly required column privileges; do not repair old grants.
		for _, table := range reconciliationTables {
			if _, err = tx.Exec(ctx, `REVOKE ALL ON `+pgx.Identifier{table}.Sanitize()+` FROM PUBLIC`); err != nil {
				return false, err
			}
		}
		for _, function := range reconciliationFunctions {
			if _, err = tx.Exec(ctx, `REVOKE ALL ON FUNCTION `+function+` FROM PUBLIC`); err != nil {
				return false, err
			}
		}
		for role, name := range map[RuntimeRole]string{ConsoleRuntime: roles.Console, StateRuntime: roles.State} {
			for _, g := range grantsOf(role) {
				if !reconciliationTable(g.table) {
					continue
				}
				statement := `GRANT ` + g.privilege
				if len(g.columns) > 0 {
					statement += ` (` + strings.Join(g.columns, ",") + `)`
				}
				statement += ` ON ` + pgx.Identifier{g.table}.Sanitize() + ` TO ` + pgx.Identifier{name}.Sanitize()
				if _, err = tx.Exec(ctx, statement); err != nil {
					return false, err
				}
			}
		}
		for _, statement := range []string{
			`GRANT SELECT(version) ON environments TO ` + pgx.Identifier{roles.State}.Sanitize(),
			`GRANT SELECT(kind) ON environment_operations TO ` + pgx.Identifier{roles.State}.Sanitize(),
		} {
			if _, err = tx.Exec(ctx, statement); err != nil {
				return false, err
			}
		}
	}
	if !versionFour && !versionFive && !versionSix && !versionSeven && !versionEight && !versionNine && !versionTen {
		if _, err = tx.Exec(ctx, catalogUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 4 (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionFourSQL); err != nil {
			return false, err
		}
		if err = recordVersionFour(ctx, tx); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `REVOKE ALL ON FUNCTION catalog_release_immutable_guard() FROM PUBLIC`); err != nil {
			return false, err
		}
		for _, g := range consoleGrants() {
			if !catalogTable(g.table) {
				continue
			}
			if _, err = tx.Exec(ctx, `GRANT `+g.privilege+` ON `+pgx.Identifier{g.table}.Sanitize()+` TO `+pgx.Identifier{roles.Console}.Sanitize()); err != nil {
				return false, err
			}
		}
	}

	if !versionFive && !versionSix && !versionSeven && !versionEight && !versionNine && !versionTen {

		if _, err = tx.Exec(ctx, managedDeliveryUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 5 (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionFiveSQL); err != nil {
			return false, err
		}
		if err = recordVersionFive(ctx, tx); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `REVOKE ALL ON FUNCTION application_delivery_repository_guard() FROM PUBLIC`); err != nil {
			return false, err
		}
		for _, table := range []string{"platform_delivery_defaults", "application_delivery_repositories"} {
			if _, err = tx.Exec(ctx, `REVOKE ALL ON `+pgx.Identifier{table}.Sanitize()+` FROM PUBLIC`); err != nil {
				return false, err
			}
			if _, err = tx.Exec(ctx, `GRANT SELECT,INSERT,UPDATE ON `+pgx.Identifier{table}.Sanitize()+` TO `+pgx.Identifier{roles.Console}.Sanitize()); err != nil {
				return false, err
			}
		}

	}

	if !versionSix && !versionSeven && !versionEight && !versionNine && !versionTen {
		if _, err = tx.Exec(ctx, definitionVersionsUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 6 (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionSixSQL); err != nil {
			return false, err
		}
		if err = recordVersionSix(ctx, tx); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `REVOKE ALL ON FUNCTION definition_revision_immutable_guard() FROM PUBLIC`); err != nil {
			return false, err
		}
		for _, table := range []string{"resource_definition_versions", "resource_definition_policies", "environment_definition_selections"} {
			if _, err = tx.Exec(ctx, `REVOKE ALL ON `+pgx.Identifier{table}.Sanitize()+` FROM PUBLIC`); err != nil {
				return false, err
			}
			if _, err = tx.Exec(ctx, `GRANT SELECT,INSERT,UPDATE ON `+pgx.Identifier{table}.Sanitize()+` TO `+pgx.Identifier{roles.Console}.Sanitize()); err != nil {
				return false, err
			}
		}
	}

	if !versionSeven && !versionEight && !versionNine && !versionTen {
		if _, err = tx.Exec(ctx, gitConnectionsUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 7 (%s)", sqlState(err))
		}
		if err = compareSchemaSQL(ctx, tx, schema, versionSevenSQL); err != nil {
			return false, err
		}
		if err = recordVersionSeven(ctx, tx); err != nil {
			return false, err
		}
	}
	if !versionEight && !versionNine && !versionTen {
		if _, err = tx.Exec(ctx, genericWorkloadUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 8 (%s)", sqlState(err))
		}
		// Version 9 is purely additive, so the final version-9 comparison below
		// also proves this step. One fewer reference build keeps long upgrade
		// chains within PostgreSQL's default per-transaction lock budget.
		if err = recordVersionEight(ctx, tx); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `REVOKE ALL ON FUNCTION template_source_immutable() FROM PUBLIC`); err != nil {
			return false, err
		}
	}
	if !versionNine && !versionTen {
		// Version 9 is replaced by version 10 below, whose final structural
		// comparison also proves this step; one reference build fewer keeps long
		// chains within the default per-transaction lock budget.
		if _, err = tx.Exec(ctx, endpointReservationsUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 9 (%s)", sqlState(err))
		}
		if err = recordVersionNine(ctx, tx); err != nil {
			return false, err
		}
	}
	if !versionTen {
		if _, err = tx.Exec(ctx, retirePublicRoutesUpgradeSQL); err != nil {
			return false, fmt.Errorf("postgres: apply upgrade 10 (%s)", sqlState(err))
		}
		if err = recordVersionTen(ctx, tx); err != nil {
			return false, err
		}
	}
	if _, err = tx.Exec(ctx, oidcIdentityUpgradeSQL); err != nil {
		return false, fmt.Errorf("postgres: apply upgrade 11 (%s)", sqlState(err))
	}
	if err = recordVersionEleven(ctx, tx); err != nil {
		return false, err
	}
	// New endpoint tables start private; grant only the Console reservation CRUD.
	for _, table := range []string{"endpoint_hosts", "endpoint_paths"} {
		if _, err = tx.Exec(ctx, `REVOKE ALL ON `+table+` FROM PUBLIC`); err != nil {
			return false, err
		}
		for _, g := range consoleGrants() {
			if g.table != table {
				continue
			}
			if _, err = tx.Exec(ctx, `GRANT `+g.privilege+` ON `+table+` TO `+pgx.Identifier{roles.Console}.Sanitize()); err != nil {
				return false, fmt.Errorf("postgres: grant upgrade 10 (%s)", sqlState(err))
			}
		}
	}

	for _, role := range []string{roles.Console, roles.State} {
		if _, err = tx.Exec(ctx, `GRANT SELECT ON schema_upgrade_history TO `+pgx.Identifier{role}.Sanitize()); err != nil {
			return false, fmt.Errorf("postgres: grant upgrade history (%s)", sqlState(err))
		}
	}
	return finishWebPurgeUpgrade(ctx, tx, schema, roles)
}

func finishWebPurgeUpgrade(ctx context.Context, tx pgx.Tx, schema string, roles Roles) (bool, error) {
	if _, err := tx.Exec(ctx, webPurgeUpgradeSQL); err != nil {
		return false, fmt.Errorf("postgres: apply upgrade 12 (%s)", sqlState(err))
	}
	if err := compareSchemaSQL(ctx, tx, schema, versionTwelveSQL); err != nil {
		return false, err
	}
	if err := recordVersionTwelve(ctx, tx); err != nil {
		return false, err
	}
	console := pgx.Identifier{roles.Console}.Sanitize()
	for _, query := range []string{`GRANT SELECT ON application_purge_policy TO ` + console, webPurgeGrant(console)} {
		if _, err := tx.Exec(ctx, query); err != nil {
			return false, fmt.Errorf("postgres: grant upgrade 12 (%s)", sqlState(err))
		}
	}
	return finishClusterSetupUpgrade(ctx, tx, schema, roles)
}

// finishClusterSetupUpgrade applies migration 13 (ADR-044), grants the
// Console CRUD on its tables and records the version marker.
func finishClusterSetupUpgrade(ctx context.Context, tx pgx.Tx, schema string, roles Roles) (bool, error) {
	if _, err := tx.Exec(ctx, clusterSetupUpgradeSQL); err != nil {
		return false, fmt.Errorf("postgres: apply upgrade 13 (%s)", sqlState(err))
	}
	if err := compareSchemaSQL(ctx, tx, schema, versionThirteenSQL); err != nil {
		return false, err
	}
	if err := recordVersionThirteen(ctx, tx); err != nil {
		return false, err
	}
	console := pgx.Identifier{roles.Console}.Sanitize()
	for _, table := range clusterSetupTables {
		if _, err := tx.Exec(ctx, `GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE `+pgx.Identifier{table}.Sanitize()+` TO `+console); err != nil {
			return false, fmt.Errorf("postgres: grant upgrade 13 (%s)", sqlState(err))
		}
	}
	return finishDropClusterSetupUpgrade(ctx, tx, schema)
}

// clusterSetupTables are the ADR-044 tables of migration 13, granted by that
// step and dropped by migration 14.
var clusterSetupTables = []string{"platform_registry_settings", "argocd_hubs", "argocd_spokes", "cluster_addons", "cluster_operations"}

// finishDropClusterSetupUpgrade applies migration 14 (ADR-045), which drops
// the ADR-044 tables, and records the version marker.
func finishDropClusterSetupUpgrade(ctx context.Context, tx pgx.Tx, schema string) (bool, error) {
	if _, err := tx.Exec(ctx, dropClusterSetupUpgradeSQL); err != nil {
		return false, fmt.Errorf("postgres: apply upgrade 14 (%s)", sqlState(err))
	}
	if err := compareSchemaSQL(ctx, tx, schema, versionSQL); err != nil {
		return false, err
	}
	if err := recordVersionFourteen(ctx, tx); err != nil {
		return false, err
	}
	actual, err := catalogDump(ctx, tx, schema)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE schema_baseline SET baseline=$1,baseline_sha256=$2,catalog_sha256=$3`,
		baselineIdentity, digest(versionSQL), digest(strings.Join(actual, "\n"))); err != nil {
		return false, fmt.Errorf("postgres: update version marker (%s)", sqlState(err))
	}
	return true, nil
}

var reconciliationTables = []string{"delivery_bindings", "reconciliation_private_artifacts", "delivery_units", "delivery_revisions", "delivery_intents", "git_publication_leases", "delivery_poll_leases", "delivery_observations", "terraform_execution_baselines", "drift_scans", "drift_repair_reviews"}
var reconciliationFunctions = []string{"delivery_binding_guard()", "delivery_immutable_guard()", "terraform_baseline_guard()", "drift_scan_guard()", "drift_repair_review_guard()", "drift_repair_artifact_expired(uuid)", "reconciliation_artifact_guard()"}

func reconciliationTable(name string) bool {
	for _, table := range reconciliationTables {
		if name == table {
			return true
		}
	}
	return false
}

func catalogTable(s string) bool {
	return s == "catalog_sources" || s == "catalog_releases" || s == "environment_catalog_bindings"
}
