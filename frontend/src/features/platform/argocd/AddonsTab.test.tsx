import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';
import { AddonsTab, addonActions } from './AddonsTab';
import type { AddonView, AddonsView, Preview } from './argocdApi';

function response(status: number, value: unknown) { return new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } }); }
afterEach(() => vi.unstubAllGlobals());

const addon = (key: string, name: string, status: string, extra: Partial<AddonView> = {}): AddonView =>
  ({ key, name, version: 'v1', catalogVersion: '2026.12.0', status, owner: 'NONE', requires: [], ...extra });
const view = (spoke: boolean, traefik = 'NOT_INSTALLED'): AddonsView => ({ catalogVersion: '2026.12.0', spoke, addons: [
  addon('gateway-api', 'Gateway API CRDs', 'READY', { installedVersion: 'v1', owner: 'SELF' }),
  addon('traefik', 'Traefik (Gateway API)', traefik, { requires: ['gateway-api'] }),
  addon('metrics-server', 'metrics-server', 'FOREIGN', { owner: 'FOREIGN' }),
] });

it('maps each add-on status to its allowed actions', () => {
  expect(addonActions(addon('a', 'A', 'NOT_INSTALLED'))).toEqual(['INSTALL']);
  expect(addonActions(addon('a', 'A', 'EXTERNAL'))).toEqual(['ADOPT']);
  expect(addonActions(addon('a', 'A', 'READY', { installedVersion: 'v1' }))).toEqual(['REMOVE']);
  expect(addonActions(addon('a', 'A', 'READY'))).toEqual(['UPGRADE', 'REMOVE']);
  expect(addonActions(addon('a', 'A', 'DRIFT', { installedVersion: 'v0' }))).toEqual(['UPGRADE', 'REMOVE']);
  expect(addonActions(addon('a', 'A', 'FOREIGN'))).toEqual([]);
  expect(addonActions(addon('a', 'A', 'INSTALLING'))).toEqual([]);
});

it('installs an add-on through preview, confirm and progress', async () => {
  const ready: Preview = { status: 'READY', action: 'INSTALL', token: 'cs1.tok', checks: [{ key: 'registry', status: 'PASS' }],
    objects: [{ cluster: 'hub', action: 'APPLY', kind: 'Application', namespace: 'argocd', name: 'orch-addon-traefik-x' }], missingArtifacts: [], blockers: [] };
  let installed = false;
  vi.stubGlobal('fetch', vi.fn(async (input: unknown, init?: RequestInit) => {
    const url = String(input);
    if (url.endsWith('/driver-accounts/prd/addons')) return response(200, view(true, installed ? 'READY' : 'NOT_INSTALLED'));
    if (url.endsWith('/addons/traefik/preview')) { expect(JSON.parse(String(init?.body))).toEqual({ action: 'INSTALL' }); return response(200, ready); }
    if (url.endsWith('/addons/traefik/apply')) { expect(JSON.parse(String(init?.body))).toEqual({ token: 'cs1.tok' }); return response(202, { operationId: 'op1' }); }
    if (url.endsWith('/cluster-operations/op1')) {
      installed = true;
      return response(200, { id: 'op1', kind: 'ADDON_INSTALL', accountKey: 'prd', status: 'SUCCEEDED', createdAt: '2026-12-08T10:00:00Z',
        steps: [{ key: 'prepare', status: 'SUCCEEDED' }, { key: 'application', status: 'SUCCEEDED' }, { key: 'sync', status: 'SUCCEEDED' }, { key: 'record', status: 'SUCCEEDED' }] });
    }
    return response(404, {});
  }));
  const user = userEvent.setup(); render(<AddonsTab accountKey="prd" />);
  const table = await screen.findByRole('table', { name: 'Thành phần cụm' });
  expect(within(table).getByText('Cần: Gateway API CRDs')).toBeInTheDocument();
  expect(within(table).getByText('Console khác quản lý')).toBeInTheDocument();
  expect(within(table).queryByRole('button', { name: /metrics-server/ })).toBeNull();
  await user.click(within(table).getByRole('button', { name: 'Cài Traefik (Gateway API)' }));
  await user.click(await screen.findByRole('button', { name: 'Xác nhận' }));
  expect(await screen.findByText('Chờ Argo CD đồng bộ')).toBeInTheDocument();
  await waitFor(() => expect(within(table).getAllByText('Sẵn sàng')).toHaveLength(2));
});

it('disables actions until the cluster is a spoke', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => response(200, view(false))));
  render(<AddonsTab accountKey="prd" />);
  expect(await screen.findByText(/Kết nối cụm này làm cụm đích/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Cài Traefik (Gateway API)' })).toBeDisabled();
});

it('shows in-use blockers and keeps confirm disabled', async () => {
  const blocked: Preview = { status: 'BLOCKED', action: 'REMOVE', checks: [], objects: [], missingArtifacts: [], blockers: [{ code: 'ADDON_IN_USE', subject: 'traefik' }] };
  vi.stubGlobal('fetch', vi.fn(async (input: unknown) => String(input).endsWith('/preview') ? response(200, blocked) : response(200, view(true))));
  const user = userEvent.setup(); render(<AddonsTab accountKey="prd" />);
  await user.click(await screen.findByRole('button', { name: 'Gỡ Gateway API CRDs' }));
  expect(await screen.findByText(/Đang được sử dụng \(traefik\)/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Xác nhận' })).toBeDisabled();
});
