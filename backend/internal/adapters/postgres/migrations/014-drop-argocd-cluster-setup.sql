-- Issue #118, ADR-045: the Console no longer installs Argo CD, connects
-- spokes, installs cluster add-ons or stores registry settings. Drop the
-- ADR-044 tables of migration 13; their rows describe Argo CD state the
-- platform team now owns.
DROP TABLE cluster_operations;
DROP TABLE cluster_addons;
DROP TABLE argocd_spokes;
DROP TABLE argocd_hubs;
DROP TABLE platform_registry_settings;
