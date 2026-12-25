import { useState } from 'react';
import { act, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { OperationBanner } from './OperationBanner';
import { emptyEnvironment, type Application, type EnvironmentTarget } from '../../shared/types/application';
import { configuredTarget } from '../../test/targets';

afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers(); });

const app = (staging: EnvironmentTarget): Application => ({ id: 'catalog', name: 'Catalog', environments: { staging, production: emptyEnvironment }, workloads: { staging: [], production: [] } });
const envJson = (t: EnvironmentTarget) => ({ key: 'staging', version: t.version, secretStoreKey: t.secretStoreKey, targetGeneration: t.targetGeneration, activeOperation: t.activeOperation });

type Handler = (url: string, init?: RequestInit) => Response | Promise<Response> | undefined;
function stub(handler: Handler) {
  vi.stubGlobal('fetch', vi.fn(async (input: string | URL | Request, init?: RequestInit) => {
    const url = String(input);
    return (await handler(url, init)) ?? Response.json({});
  }));
}

it('polls an active operation and clears the banner when it ends', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let done = false;
  const active = configuredTarget( { activeOperation: { id: 'op1', kind: 'DEPLOY', status: 'ACTIVE', stage: 'DEPLOY web', startedAt: '', updatedAt: '', heartbeatAt: '', recoverable: false } });
  stub((url) => url.endsWith('/applications/catalog') ? Response.json({ application: { environments: [envJson(done ? configuredTarget() : active)] } }) : undefined);
  function Host() {
    const [application, setApplication] = useState(app(active));
    return <OperationBanner application={application} environment="staging" pollMs={100} onTargetChange={(_i, env, t) => setApplication((c) => ({ ...c, environments: { ...c.environments, [env]: t } }))} />;
  }
  render(<Host />);
  expect(screen.getByRole('heading', { name: 'Thao tác đang chạy' })).toBeInTheDocument();
  done = true;
  await act(async () => { await vi.advanceTimersByTimeAsync(300); });
  await waitFor(() => expect(screen.queryByRole('region', { name: 'Thao tác trên môi trường' })).not.toBeInTheDocument());
});

it('refreshes stale recovery ownership before showing the Settings recovery action', async () => {
  let interrupted = false;
  const operation = { id: 'op1', kind: 'DEPLOY', status: 'RECOVERING', stage: 'DELIVERY_POLICY', startedAt: '', updatedAt: '', heartbeatAt: '', recoverable: false };
  const active = configuredTarget({ activeOperation: operation });
  stub((url) => {
    if (url.endsWith('/environments/staging/operations')) { interrupted = true; return Response.json({ operations: [] }); }
    if (url.endsWith('/applications/catalog')) return Response.json({ application: { environments: [envJson(configuredTarget({ activeOperation: { ...operation, status: interrupted ? 'INTERRUPTED' : 'RECOVERING', recoverable: interrupted } }))] } });
  });
  function Host() {
    const [application, setApplication] = useState(app(active));
    return <OperationBanner application={application} environment="staging" pollMs={20} onTargetChange={(_i, env, target) => setApplication((current) => ({ ...current, environments: { ...current.environments, [env]: target } }))} />;
  }
  render(<Host />);
  expect(await screen.findByRole('checkbox', { name: 'Tôi xác nhận thao tác bị gián đoạn đã dừng hẳn' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Khôi phục môi trường' })).toBeDisabled();
  expect(vi.mocked(fetch).mock.calls.every(([, init]) => !init?.method || init.method === 'GET')).toBe(true);
});



it('learns about a started and a released operation by polling when the page was opened earlier', async () => {
  const { useEnvironmentBusy } = await import('./useEnvironmentBusy');
  let latest = configuredTarget();
  stub((url) => url.endsWith('/applications/catalog') ? Response.json({ application: { environments: [envJson(latest)] } }) : undefined);
  function Probe() {
    const busy = useEnvironmentBusy(app(configuredTarget()), 'staging', undefined, 20);
    return <span>{busy ? 'busy' : 'idle'}</span>;
  }
  render(<Probe />);
  expect(screen.getByText('idle')).toBeInTheDocument();
  latest = configuredTarget( { activeOperation: { id: 'op1', kind: 'DEPLOY', status: 'ACTIVE', stage: 'x', startedAt: '', updatedAt: '', heartbeatAt: '', recoverable: false } });
  expect(await screen.findByText('busy')).toBeInTheDocument();
  latest = configuredTarget();
  expect(await screen.findByText('idle')).toBeInTheDocument();
});
