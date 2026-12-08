-- Issue #74, ADR-044/UC-19: Argo CD hub-and-spoke, cluster add-ons and the
-- internal registry. Organization-scoped; secrets are opaque references only.
CREATE TABLE platform_registry_settings (
  organization_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
  host text NOT NULL CHECK (host <> ''),
  project text NOT NULL CHECK (project <> ''),
  ca_pem text NOT NULL DEFAULT '',
  robot_username text NOT NULL DEFAULT '',
  robot_credential_ref text NOT NULL DEFAULT '',
  version bigint NOT NULL CHECK (version >= 1),
  updated_at timestamptz NOT NULL,
  updated_by text NOT NULL,
  CHECK ((robot_username = '') = (robot_credential_ref = ''))
);

CREATE TABLE argocd_hubs (
  organization_id uuid PRIMARY KEY REFERENCES organizations(id),
  connection_id uuid NOT NULL,
  connection_version bigint NOT NULL CHECK (connection_version >= 1),
  status text NOT NULL CHECK (status IN ('INSTALLING','READY','FAILED','OUTCOME_UNKNOWN','REMOVING')),
  ownership text NOT NULL CHECK (ownership IN ('INSTALLED','ADOPTED')),
  catalog_version text NOT NULL,
  installed_version text NOT NULL DEFAULT '',
  receipt jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(receipt)='object'),
  reason_code text NOT NULL DEFAULT '',
  version bigint NOT NULL CHECK (version >= 1),
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  FOREIGN KEY (connection_id, organization_id) REFERENCES connections(id, organization_id)
);

CREATE TABLE argocd_spokes (
  id uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organizations(id),
  connection_id uuid NOT NULL,
  in_cluster boolean NOT NULL,
  address text NOT NULL DEFAULT '',
  cluster_uid text NOT NULL DEFAULT '',
  status text NOT NULL CHECK (status IN ('CONNECTING','READY','REJECTED','OUTCOME_UNKNOWN','DISCONNECTING')),
  receipt jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(receipt)='object'),
  reason_code text NOT NULL DEFAULT '',
  checked_at timestamptz,
  version bigint NOT NULL CHECK (version >= 1),
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  UNIQUE (organization_id, connection_id),
  CHECK (in_cluster = (address = '')),
  FOREIGN KEY (connection_id, organization_id) REFERENCES connections(id, organization_id)
);

CREATE TABLE cluster_addons (
  id uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organizations(id),
  connection_id uuid NOT NULL,
  addon_key text NOT NULL,
  catalog_version text NOT NULL,
  installed_version text NOT NULL DEFAULT '',
  ownership text NOT NULL CHECK (ownership IN ('PLATFORM','ADOPTED')),
  status text NOT NULL CHECK (status IN ('INSTALLING','READY','DRIFT','FAILED','OUTCOME_UNKNOWN','REMOVING')),
  application_uid text NOT NULL DEFAULT '',
  receipt jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(receipt)='object'),
  reason_code text NOT NULL DEFAULT '',
  version bigint NOT NULL CHECK (version >= 1),
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  UNIQUE (organization_id, connection_id, addon_key),
  FOREIGN KEY (connection_id, organization_id) REFERENCES connections(id, organization_id)
);

CREATE TABLE cluster_operations (
  id uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organizations(id),
  connection_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('HUB_INSTALL','HUB_ADOPT','HUB_UPGRADE','HUB_REMOVE','SPOKE_CONNECT','SPOKE_DISCONNECT','ADDON_INSTALL','ADDON_UPGRADE','ADDON_ADOPT','ADDON_REMOVE')),
  subject text NOT NULL DEFAULT '',
  request_digest text NOT NULL,
  actor text NOT NULL,
  status text NOT NULL CHECK (status IN ('RUNNING','SUCCEEDED','FAILED','OUTCOME_UNKNOWN')),
  owner text NOT NULL,
  fence bigint NOT NULL CHECK (fence >= 1),
  lease_until timestamptz NOT NULL,
  steps jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(steps)='array'),
  checkpoint jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(checkpoint)='object'),
  reason_code text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  finished_at timestamptz,
  UNIQUE (organization_id, request_digest),
  FOREIGN KEY (connection_id, organization_id) REFERENCES connections(id, organization_id)
);
CREATE UNIQUE INDEX cluster_operations_one_running ON cluster_operations(organization_id, connection_id) WHERE status = 'RUNNING';
