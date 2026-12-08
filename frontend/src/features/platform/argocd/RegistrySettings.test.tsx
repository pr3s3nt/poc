import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';
import { RegistrySettings } from './RegistrySettings';

const saved = { host: '172.19.0.50:8443', project: 'platform', caConfigured: true, robotUsername: 'robot$platform', robotConfigured: true, version: 3, configured: true };
function response(status: number, value: unknown) { return new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } }); }
afterEach(() => vi.unstubAllGlobals());

it('keeps saved secrets write-only and sends the loaded version', async () => {
  let body: Record<string, unknown> = {};
  vi.stubGlobal('fetch', vi.fn(async (_input: unknown, init?: RequestInit) => {
    if (init?.method === 'PUT') { body = JSON.parse(String(init.body)) as Record<string, unknown>; return response(200, { ...saved, version: 4 }); }
    return response(200, saved);
  }));
  const user = userEvent.setup(); render(<RegistrySettings />);
  const password = await screen.findByLabelText('Mật khẩu robot');
  expect(password).toHaveValue('');
  expect(screen.getByText('Đã lưu. Để trống để giữ nguyên.')).toBeInTheDocument();
  await user.clear(screen.getByLabelText('Project'));
  await user.type(screen.getByLabelText('Project'), 'mirror');
  await user.click(screen.getByRole('button', { name: 'Lưu' }));
  await screen.findByText('Đã lưu registry nội bộ.');
  expect(body).toEqual({ host: saved.host, project: 'mirror', robotUsername: saved.robotUsername, version: 3 });
});

it('replaces password and CA only when entered', async () => {
  let body: Record<string, unknown> = {};
  vi.stubGlobal('fetch', vi.fn(async (_input: unknown, init?: RequestInit) => {
    if (init?.method === 'PUT') { body = JSON.parse(String(init.body)) as Record<string, unknown>; return response(200, saved); }
    return response(200, saved);
  }));
  const user = userEvent.setup(); render(<RegistrySettings />);
  await user.type(await screen.findByLabelText('Mật khẩu robot'), 'new-secret');
  await user.click(screen.getByRole('button', { name: 'Thay CA' }));
  await user.type(screen.getByLabelText('CA của registry'), 'PEM');
  await user.click(screen.getByRole('button', { name: 'Lưu' }));
  await screen.findByText('Đã lưu registry nội bộ.');
  expect(body.robotPassword).toBe('new-secret');
  expect(body.caBundle).toBe('PEM');
  expect(screen.getByLabelText('Mật khẩu robot')).toHaveValue('');
});

it('blocks stale saves until reloaded', async () => {
  vi.stubGlobal('fetch', vi.fn(async (_input: unknown, init?: RequestInit) => init?.method === 'PUT' ? response(409, { code: 'STALE_VERSION' }) : response(200, saved)));
  const user = userEvent.setup(); render(<RegistrySettings />);
  await screen.findByLabelText('Mật khẩu robot');
  await user.click(screen.getByRole('button', { name: 'Lưu' }));
  await screen.findByText('Cấu hình đã được thay đổi ở nơi khác. Tải lại rồi lưu lại.');
  expect(screen.getByRole('button', { name: 'Lưu' })).toBeDisabled();
  await user.click(screen.getByRole('button', { name: 'Tải lại' }));
  expect(await screen.findByRole('button', { name: 'Lưu' })).toBeEnabled();
});
