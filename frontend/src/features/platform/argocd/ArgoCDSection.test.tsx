import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';
import { ArgoCDSection } from './ArgoCDSection';
import type { ArgoSummary, Preview } from './argocdApi';

function response(status: number, value: unknown) { return new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } }); }
afterEach(() => vi.unstubAllGlobals());

const empty: ArgoSummary = { catalogVersion: '2026.12.0', argocdVersion: 'v3.6.4', hub: null, spokes: [] };
const ready: Preview = { status: 'READY', action: 'INSTALL', token: 'cs1.tok', checks: [{ key: 'cluster', status: 'PASS' }, { key: 'registry', status: 'PASS' }],
  objects: [{ cluster: 'hub', action: 'APPLY', kind: 'Namespace', name: 'argocd' }], missingArtifacts: [], blockers: [] };

it('installs a hub through preview, confirm and progress', async () => {
  const calls: string[] = [];
  let polls = 0;
  vi.stubGlobal('fetch', vi.fn(async (input: unknown, init?: RequestInit) => {
    const url = String(input); calls.push(`${init?.method ?? 'GET'} ${url}`);
    if (url.endsWith('/argocd-hub/preview')) { expect(JSON.parse(String(init?.body))).toEqual({ action: 'INSTALL' }); return response(200, ready); }
    if (url.endsWith('/argocd-hub/apply')) { expect(JSON.parse(String(init?.body))).toEqual({ token: 'cs1.tok' }); return response(202, { operationId: 'op1' }); }
    if (url.endsWith('/cluster-operations/op1')) {
      polls += 1;
      return response(200, { id: 'op1', kind: 'HUB_INSTALL', accountKey: 'stg', status: 'SUCCEEDED', createdAt: '2026-12-08T10:00:00Z',
        steps: [{ key: 'apply', status: 'SUCCEEDED' }, { key: 'rollout', status: 'SUCCEEDED' }, { key: 'record', status: 'SUCCEEDED' }] });
    }
    return response(404, {});
  }));
  const changed = vi.fn();
  const user = userEvent.setup(); render(<ArgoCDSection accountKey="stg" summary={empty} onChanged={changed} />);
  expect(screen.getByRole('button', { name: 'Kết nối làm cụm đích' })).toBeDisabled();
  await user.click(screen.getByRole('button', { name: 'Đặt làm cụm quản trị' }));
  expect(await screen.findByText(/^Registry nội bộ:/)).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Xác nhận' }));
  expect(await screen.findByText('Chờ Argo CD sẵn sàng')).toBeInTheDocument();
  await waitFor(() => expect(changed).toHaveBeenCalled());
  expect(polls).toBe(1);
  expect(calls[0]).toBe('POST /api/v1/driver-accounts/stg/argocd-hub/preview');
});

it('shows blockers and never confirms a blocked preview', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => response(200, { ...ready, status: 'BLOCKED', token: undefined, checks: [{ key: 'registry', status: 'FAIL', reasonCode: 'ARTIFACT_MISSING' }],
    blockers: [{ code: 'ARTIFACT_MISSING' }], missingArtifacts: ['quay.io/argoproj/argocd@sha256:abc'] })));
  const user = userEvent.setup(); render(<ArgoCDSection accountKey="stg" summary={empty} onChanged={vi.fn()} />);
  await user.click(screen.getByRole('button', { name: 'Đặt làm cụm quản trị' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Registry nội bộ thiếu artifact cần dùng');
  expect(screen.getByText('quay.io/argoproj/argocd@sha256:abc')).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Xác nhận' })).toBeDisabled();
  await user.click(screen.getByRole('button', { name: 'Quay lại' }));
  expect(screen.getByRole('button', { name: 'Đặt làm cụm quản trị' })).toBeEnabled();
});

it('connects a spoke with an address once the hub is ready', async () => {
  let body: unknown;
  vi.stubGlobal('fetch', vi.fn(async (input: unknown, init?: RequestInit) => {
    if (String(input).endsWith('/argocd-spoke/preview')) { body = JSON.parse(String(init?.body)); return response(200, { ...ready, action: 'CONNECT', checks: [{ key: 'certificate', status: 'PASS' }] }); }
    return response(404, {});
  }));
  const summary: ArgoSummary = { ...empty, hub: { accountKey: 'stg', status: 'READY', ownership: 'INSTALLED', version: 'v3.6.4', catalogVersion: '2026.12.0', upgradeAvailable: false }, spokes: [] };
  const user = userEvent.setup(); render(<ArgoCDSection accountKey="prd" summary={summary} onChanged={vi.fn()} />);
  await user.click(screen.getByRole('button', { name: 'Kết nối làm cụm đích' }));
  await user.type(screen.getByLabelText('Địa chỉ API mà cụm quản trị gọi tới'), 'https://prd-control-plane:6443');
  await user.click(screen.getByRole('button', { name: 'Xem trước' }));
  expect(await screen.findByText(/^Chứng chỉ API server:/)).toBeInTheDocument();
  expect(body).toEqual({ action: 'CONNECT', address: 'https://prd-control-plane:6443' });
});

it('shows a rejected spoke reason with retry and the hub actions', () => {
  const summary: ArgoSummary = { ...empty, hub: { accountKey: 'stg', status: 'READY', ownership: 'INSTALLED', version: 'v3.6.4', catalogVersion: '2026.12.0', upgradeAvailable: true },
    spokes: [{ accountKey: 'prd', status: 'REJECTED', inCluster: false, address: 'https://x:6443', reasonCode: 'ADDRESS_NOT_IN_CERTIFICATE' }] };
  const { unmount } = render(<ArgoCDSection accountKey="prd" summary={summary} onChanged={vi.fn()} />);
  expect(screen.getByText(/Địa chỉ không có trong chứng chỉ API server/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Kết nối lại' })).toBeEnabled();
  unmount();
  render(<ArgoCDSection accountKey="stg" summary={summary} onChanged={vi.fn()} />);
  expect(screen.getByRole('button', { name: 'Nâng cấp' })).toBeEnabled();
  expect(screen.getByRole('button', { name: 'Bỏ vai trò' })).toBeEnabled();
  expect(screen.getByRole('button', { name: 'Kết nối làm cụm đích' })).toBeEnabled();
});
