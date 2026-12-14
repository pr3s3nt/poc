package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"orchestrator/internal/ports/persistence"
)

// ADR-044 / UC-19 cluster setup repository (migration 13). Organization and
// Connection keys are resolved inside each statement so a foreign key never
// selects another Organization's record.

var _ persistence.ClusterSetupRepository = (*Store)(nil)

type receiptJSON struct {
	Objects []persistence.ClusterObject `json:"objects"`
}

func encodeReceipt(objects []persistence.ClusterObject) ([]byte, error) {
	if objects == nil {
		objects = []persistence.ClusterObject{}
	}
	return marshalJSON(receiptJSON{Objects: objects})
}

func decodeReceipt(raw []byte) ([]persistence.ClusterObject, error) {
	var r receiptJSON
	if err := unmarshalJSON(raw, &r); err != nil {
		return nil, fmt.Errorf("postgres: decode cluster receipt")
	}
	return r.Objects, nil
}

func casResult(tag pgconn.CommandTag, err error, what string) error {
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return persistence.ErrVersionConflict
		}
		return fmt.Errorf("postgres: save %s (%s)", what, sqlState(err))
	}
	if tag.RowsAffected() != 1 {
		return persistence.ErrVersionConflict
	}
	return nil
}

func (s *Store) GetRegistrySettings(ctx context.Context, org string) (persistence.RegistrySettings, error) {
	var v persistence.RegistrySettings
	err := s.q(ctx).QueryRow(ctx, `SELECT o.organization_key,r.host,r.project,r.ca_pem,r.robot_username,r.robot_credential_ref,r.version,r.updated_at,r.updated_by
 FROM platform_registry_settings r JOIN organizations o ON o.id=r.organization_id WHERE o.organization_key=$1`, org).
		Scan(&v.OrganizationKey, &v.Host, &v.Project, &v.CAPEM, &v.RobotUsername, &v.RobotCredentialRef, &v.Version, &v.UpdatedAt, &v.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, persistence.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("postgres: read registry settings (%s)", sqlState(err))
	}
	return v, nil
}

func (s *Store) SaveRegistrySettings(ctx context.Context, expected int64, v persistence.RegistrySettings) error {
	if expected < 0 || v.Version != expected+1 {
		return persistence.ErrVersionConflict
	}
	tag, err := s.q(ctx).Exec(ctx, `INSERT INTO platform_registry_settings(organization_id,host,project,ca_pem,robot_username,robot_credential_ref,version,updated_at,updated_by)
 SELECT o.id,$2,$3,$4,$5,$6,$7,$8,$9 FROM organizations o WHERE o.organization_key=$1 AND ($10::bigint=0 OR EXISTS(SELECT 1 FROM platform_registry_settings WHERE organization_id=o.id))
 ON CONFLICT(organization_id) DO UPDATE SET host=EXCLUDED.host,project=EXCLUDED.project,ca_pem=EXCLUDED.ca_pem,robot_username=EXCLUDED.robot_username,
 robot_credential_ref=EXCLUDED.robot_credential_ref,version=EXCLUDED.version,updated_at=EXCLUDED.updated_at,updated_by=EXCLUDED.updated_by
 WHERE platform_registry_settings.version=$10`,
		v.OrganizationKey, v.Host, v.Project, v.CAPEM, v.RobotUsername, v.RobotCredentialRef, v.Version, v.UpdatedAt, v.UpdatedBy, expected)
	return casResult(tag, err, "registry settings")
}

func (s *Store) GetArgoHub(ctx context.Context, org string) (persistence.ArgoHub, error) {
	var v persistence.ArgoHub
	var receipt []byte
	err := s.q(ctx).QueryRow(ctx, `SELECT o.organization_key,c.connection_key,h.connection_version,h.status,h.ownership,h.catalog_version,h.installed_version,h.receipt,h.reason_code,h.version,h.created_at,h.updated_at
 FROM argocd_hubs h JOIN organizations o ON o.id=h.organization_id JOIN connections c ON c.id=h.connection_id AND c.organization_id=h.organization_id
 WHERE o.organization_key=$1`, org).
		Scan(&v.OrganizationKey, &v.ConnectionKey, &v.ConnectionVersion, &v.Status, &v.Ownership, &v.CatalogVersion, &v.InstalledVersion, &receipt, &v.ReasonCode, &v.Version, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, persistence.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("postgres: read Argo CD hub (%s)", sqlState(err))
	}
	v.Receipt, err = decodeReceipt(receipt)
	return v, err
}

func (s *Store) SaveArgoHub(ctx context.Context, expected int64, v persistence.ArgoHub) error {
	if expected < 0 || v.Version != expected+1 {
		return persistence.ErrVersionConflict
	}
	receipt, err := encodeReceipt(v.Receipt)
	if err != nil {
		return err
	}
	if expected == 0 {
		tag, err := s.q(ctx).Exec(ctx, `INSERT INTO argocd_hubs(organization_id,connection_id,connection_version,status,ownership,catalog_version,installed_version,receipt,reason_code,version,created_at,updated_at)
 SELECT o.id,c.id,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12 FROM organizations o JOIN connections c ON c.organization_id=o.id AND c.connection_key=$2 AND c.kind='KUBERNETES'
 WHERE o.organization_key=$1 ON CONFLICT(organization_id) DO NOTHING`,
			v.OrganizationKey, v.ConnectionKey, v.ConnectionVersion, v.Status, v.Ownership, v.CatalogVersion, v.InstalledVersion, receipt, v.ReasonCode, v.Version, v.CreatedAt, v.UpdatedAt)
		return casResult(tag, err, "Argo CD hub")
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE argocd_hubs h SET connection_version=$3,status=$4,ownership=$5,catalog_version=$6,installed_version=$7,receipt=$8,reason_code=$9,version=$10,updated_at=$11
 FROM organizations o, connections c WHERE h.organization_id=o.id AND o.organization_key=$1 AND c.id=h.connection_id AND c.organization_id=o.id AND c.connection_key=$2 AND h.version=$12`,
		v.OrganizationKey, v.ConnectionKey, v.ConnectionVersion, v.Status, v.Ownership, v.CatalogVersion, v.InstalledVersion, receipt, v.ReasonCode, v.Version, v.UpdatedAt, expected)
	return casResult(tag, err, "Argo CD hub")
}

func (s *Store) DeleteArgoHub(ctx context.Context, org string, expected int64) error {
	tag, err := s.q(ctx).Exec(ctx, `DELETE FROM argocd_hubs h USING organizations o WHERE h.organization_id=o.id AND o.organization_key=$1 AND h.version=$2`, org, expected)
	return casResult(tag, err, "Argo CD hub")
}

func (s *Store) ListArgoSpokes(ctx context.Context, org string) ([]persistence.ArgoSpoke, error) {
	rows, err := s.q(ctx).Query(ctx, `SELECT s.id::text,o.organization_key,c.connection_key,s.in_cluster,s.address,s.cluster_uid,s.status,s.receipt,s.reason_code,s.checked_at,s.version,s.created_at,s.updated_at
 FROM argocd_spokes s JOIN organizations o ON o.id=s.organization_id JOIN connections c ON c.id=s.connection_id AND c.organization_id=s.organization_id
 WHERE o.organization_key=$1 ORDER BY c.connection_key`, org)
	if err != nil {
		return nil, fmt.Errorf("postgres: list Argo CD spokes (%s)", sqlState(err))
	}
	defer rows.Close()
	var out []persistence.ArgoSpoke
	for rows.Next() {
		var v persistence.ArgoSpoke
		var receipt []byte
		if err := rows.Scan(&v.ID, &v.OrganizationKey, &v.ConnectionKey, &v.InCluster, &v.Address, &v.ClusterUID, &v.Status, &receipt, &v.ReasonCode, &v.CheckedAt, &v.Version, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, fmt.Errorf("postgres: read Argo CD spoke (%s)", sqlState(err))
		}
		if v.Receipt, err = decodeReceipt(receipt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: list Argo CD spokes (%s)", sqlState(err))
	}
	return out, nil
}

func (s *Store) SaveArgoSpoke(ctx context.Context, expected int64, v persistence.ArgoSpoke) error {
	if expected < 0 || v.Version != expected+1 {
		return persistence.ErrVersionConflict
	}
	receipt, err := encodeReceipt(v.Receipt)
	if err != nil {
		return err
	}
	if expected == 0 {
		tag, err := s.q(ctx).Exec(ctx, `INSERT INTO argocd_spokes(id,organization_id,connection_id,in_cluster,address,cluster_uid,status,receipt,reason_code,checked_at,version,created_at,updated_at)
 SELECT $1::uuid,o.id,c.id,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13 FROM organizations o JOIN connections c ON c.organization_id=o.id AND c.connection_key=$3 AND c.kind='KUBERNETES'
 WHERE o.organization_key=$2 ON CONFLICT DO NOTHING`,
			v.ID, v.OrganizationKey, v.ConnectionKey, v.InCluster, v.Address, v.ClusterUID, v.Status, receipt, v.ReasonCode, v.CheckedAt, v.Version, v.CreatedAt, v.UpdatedAt)
		return casResult(tag, err, "Argo CD spoke")
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE argocd_spokes s SET in_cluster=$3,address=$4,cluster_uid=$5,status=$6,receipt=$7,reason_code=$8,checked_at=$9,version=$10,updated_at=$11
 FROM organizations o, connections c WHERE s.organization_id=o.id AND o.organization_key=$1 AND c.id=s.connection_id AND c.organization_id=o.id AND c.connection_key=$2 AND s.version=$12`,
		v.OrganizationKey, v.ConnectionKey, v.InCluster, v.Address, v.ClusterUID, v.Status, receipt, v.ReasonCode, v.CheckedAt, v.Version, v.UpdatedAt, expected)
	return casResult(tag, err, "Argo CD spoke")
}

func (s *Store) DeleteArgoSpoke(ctx context.Context, org, connectionKey string, expected int64) error {
	tag, err := s.q(ctx).Exec(ctx, `DELETE FROM argocd_spokes s USING organizations o, connections c
 WHERE s.organization_id=o.id AND o.organization_key=$1 AND c.id=s.connection_id AND c.organization_id=o.id AND c.connection_key=$2 AND s.version=$3`, org, connectionKey, expected)
	return casResult(tag, err, "Argo CD spoke")
}

func (s *Store) ListClusterAddons(ctx context.Context, org, connectionKey string) ([]persistence.ClusterAddon, error) {
	rows, err := s.q(ctx).Query(ctx, `SELECT a.id::text,o.organization_key,c.connection_key,a.addon_key,a.catalog_version,a.installed_version,a.ownership,a.status,a.application_uid,a.receipt,a.reason_code,a.version,a.created_at,a.updated_at
 FROM cluster_addons a JOIN organizations o ON o.id=a.organization_id JOIN connections c ON c.id=a.connection_id AND c.organization_id=a.organization_id
 WHERE o.organization_key=$1 AND ($2='' OR c.connection_key=$2) ORDER BY c.connection_key,a.addon_key`, org, connectionKey)
	if err != nil {
		return nil, fmt.Errorf("postgres: list cluster add-ons (%s)", sqlState(err))
	}
	defer rows.Close()
	var out []persistence.ClusterAddon
	for rows.Next() {
		var v persistence.ClusterAddon
		var receipt []byte
		if err := rows.Scan(&v.ID, &v.OrganizationKey, &v.ConnectionKey, &v.AddonKey, &v.CatalogVersion, &v.InstalledVersion, &v.Ownership, &v.Status, &v.ApplicationUID, &receipt, &v.ReasonCode, &v.Version, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, fmt.Errorf("postgres: read cluster add-on (%s)", sqlState(err))
		}
		if v.Receipt, err = decodeReceipt(receipt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: list cluster add-ons (%s)", sqlState(err))
	}
	return out, nil
}

func (s *Store) SaveClusterAddon(ctx context.Context, expected int64, v persistence.ClusterAddon) error {
	if expected < 0 || v.Version != expected+1 {
		return persistence.ErrVersionConflict
	}
	receipt, err := encodeReceipt(v.Receipt)
	if err != nil {
		return err
	}
	if expected == 0 {
		tag, err := s.q(ctx).Exec(ctx, `INSERT INTO cluster_addons(id,organization_id,connection_id,addon_key,catalog_version,installed_version,ownership,status,application_uid,receipt,reason_code,version,created_at,updated_at)
 SELECT $1::uuid,o.id,c.id,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14 FROM organizations o JOIN connections c ON c.organization_id=o.id AND c.connection_key=$3 AND c.kind='KUBERNETES'
 WHERE o.organization_key=$2 ON CONFLICT DO NOTHING`,
			v.ID, v.OrganizationKey, v.ConnectionKey, v.AddonKey, v.CatalogVersion, v.InstalledVersion, v.Ownership, v.Status, v.ApplicationUID, receipt, v.ReasonCode, v.Version, v.CreatedAt, v.UpdatedAt)
		return casResult(tag, err, "cluster add-on")
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE cluster_addons a SET catalog_version=$4,installed_version=$5,ownership=$6,status=$7,application_uid=$8,receipt=$9,reason_code=$10,version=$11,updated_at=$12
 FROM organizations o, connections c WHERE a.organization_id=o.id AND o.organization_key=$1 AND c.id=a.connection_id AND c.organization_id=o.id AND c.connection_key=$2 AND a.addon_key=$3 AND a.version=$13`,
		v.OrganizationKey, v.ConnectionKey, v.AddonKey, v.CatalogVersion, v.InstalledVersion, v.Ownership, v.Status, v.ApplicationUID, receipt, v.ReasonCode, v.Version, v.UpdatedAt, expected)
	return casResult(tag, err, "cluster add-on")
}

func (s *Store) DeleteClusterAddon(ctx context.Context, org, connectionKey, addonKey string, expected int64) error {
	tag, err := s.q(ctx).Exec(ctx, `DELETE FROM cluster_addons a USING organizations o, connections c
 WHERE a.organization_id=o.id AND o.organization_key=$1 AND c.id=a.connection_id AND c.organization_id=o.id AND c.connection_key=$2 AND a.addon_key=$3 AND a.version=$4`, org, connectionKey, addonKey, expected)
	return casResult(tag, err, "cluster add-on")
}

const clusterOperationColumns = `op.id::text,o.organization_key,c.connection_key,op.kind,op.subject,op.request_digest,op.actor,op.status,op.owner,op.fence,op.lease_until,op.steps,op.checkpoint,op.reason_code,op.created_at,op.updated_at,op.finished_at`

const clusterOperationFrom = ` FROM cluster_operations op JOIN organizations o ON o.id=op.organization_id JOIN connections c ON c.id=op.connection_id AND c.organization_id=op.organization_id`

func scanClusterOperation(row pgx.Row) (persistence.ClusterOperation, error) {
	var v persistence.ClusterOperation
	var steps, checkpoint []byte
	if err := row.Scan(&v.ID, &v.OrganizationKey, &v.ConnectionKey, &v.Kind, &v.Subject, &v.RequestDigest, &v.Actor, &v.Status, &v.Owner, &v.Fence, &v.LeaseUntil, &steps, &checkpoint, &v.ReasonCode, &v.CreatedAt, &v.UpdatedAt, &v.FinishedAt); err != nil {
		return v, err
	}
	if err := unmarshalJSON(steps, &v.Steps); err != nil {
		return v, fmt.Errorf("postgres: decode cluster operation steps")
	}
	if err := unmarshalJSON(checkpoint, &v.Checkpoint); err != nil {
		return v, fmt.Errorf("postgres: decode cluster operation checkpoint")
	}
	return v, nil
}

func operationJSON(op persistence.ClusterOperation) ([]byte, []byte, error) {
	steps := op.Steps
	if steps == nil {
		steps = []persistence.ClusterOperationStep{}
	}
	checkpoint := op.Checkpoint
	if checkpoint == nil {
		checkpoint = map[string]string{}
	}
	a, err := marshalJSON(steps)
	if err != nil {
		return nil, nil, err
	}
	b, err := marshalJSON(checkpoint)
	return a, b, err
}

func (s *Store) CreateClusterOperation(ctx context.Context, op persistence.ClusterOperation) error {
	steps, checkpoint, err := operationJSON(op)
	if err != nil {
		return err
	}
	tag, err := s.q(ctx).Exec(ctx, `INSERT INTO cluster_operations(id,organization_id,connection_id,kind,subject,request_digest,actor,status,owner,fence,lease_until,steps,checkpoint,reason_code,created_at,updated_at)
 SELECT $1::uuid,o.id,c.id,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16 FROM organizations o JOIN connections c ON c.organization_id=o.id AND c.connection_key=$3
 WHERE o.organization_key=$2`,
		op.ID, op.OrganizationKey, op.ConnectionKey, op.Kind, op.Subject, op.RequestDigest, op.Actor, op.Status, op.Owner, op.Fence, op.LeaseUntil, steps, checkpoint, op.ReasonCode, op.CreatedAt, op.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "cluster_operations_one_running" {
				return persistence.ErrClusterBusy
			}
			return persistence.ErrDuplicate
		}
		return fmt.Errorf("postgres: create cluster operation (%s)", sqlState(err))
	}
	if tag.RowsAffected() != 1 {
		return persistence.ErrNotFound
	}
	return nil
}

func (s *Store) GetClusterOperation(ctx context.Context, org, id string) (persistence.ClusterOperation, error) {
	v, err := scanClusterOperation(s.q(ctx).QueryRow(ctx, `SELECT `+clusterOperationColumns+clusterOperationFrom+` WHERE o.organization_key=$1 AND op.id::text=$2`, org, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, persistence.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("postgres: read cluster operation (%s)", sqlState(err))
	}
	return v, nil
}

func (s *Store) GetClusterOperationByDigest(ctx context.Context, org, digest string) (persistence.ClusterOperation, error) {
	v, err := scanClusterOperation(s.q(ctx).QueryRow(ctx, `SELECT `+clusterOperationColumns+clusterOperationFrom+` WHERE o.organization_key=$1 AND op.request_digest=$2`, org, digest))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, persistence.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("postgres: read cluster operation (%s)", sqlState(err))
	}
	return v, nil
}

func (s *Store) UpdateClusterOperation(ctx context.Context, op persistence.ClusterOperation) error {
	steps, checkpoint, err := operationJSON(op)
	if err != nil {
		return err
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE cluster_operations op SET status=$4,lease_until=$5,steps=$6,checkpoint=$7,reason_code=$8,updated_at=$9,finished_at=$10
 FROM organizations o WHERE op.organization_id=o.id AND o.organization_key=$1 AND op.id::text=$2 AND op.owner=$3 AND op.fence=$11 AND op.status='RUNNING'`,
		op.OrganizationKey, op.ID, op.Owner, op.Status, op.LeaseUntil, steps, checkpoint, op.ReasonCode, op.UpdatedAt, op.FinishedAt, op.Fence)
	if err != nil {
		return fmt.Errorf("postgres: update cluster operation (%s)", sqlState(err))
	}
	if tag.RowsAffected() != 1 {
		return persistence.ErrOperationLost
	}
	return nil
}

func (s *Store) ExpireClusterOperations(ctx context.Context, now time.Time) ([]persistence.ClusterOperation, error) {
	rows, err := s.q(ctx).Query(ctx, `WITH expired AS (
 UPDATE cluster_operations SET status='OUTCOME_UNKNOWN',reason_code='LEASE_EXPIRED',updated_at=$1,finished_at=$1
 WHERE status='RUNNING' AND lease_until < $1 RETURNING *)
 SELECT `+clusterOperationColumns+` FROM expired op JOIN organizations o ON o.id=op.organization_id JOIN connections c ON c.id=op.connection_id AND c.organization_id=op.organization_id`, now)
	if err != nil {
		return nil, fmt.Errorf("postgres: expire cluster operations (%s)", sqlState(err))
	}
	defer rows.Close()
	var out []persistence.ClusterOperation
	for rows.Next() {
		v, err := scanClusterOperation(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: read cluster operation (%s)", sqlState(err))
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: expire cluster operations (%s)", sqlState(err))
	}
	return out, nil
}
