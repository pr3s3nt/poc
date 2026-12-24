import { render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { t } from '../../shared/i18n';
import { ProbeFields } from './ProbeFields';

it('names each probe in its title and switch, whatever the probe type', () => {
  render(<>{(['readinessProbe', 'livenessProbe', 'startupProbe'] as const).map((probe) => <ProbeFields key={probe} label={t(`workloads.templates.${probe}`)} value={{ type: 'tcp', port: 80 }} onChange={vi.fn()} />)}</>);
  for (const name of ['Readiness probe', 'Liveness probe', 'Startup probe']) {
    expect(screen.getByRole('group', { name })).toBeInTheDocument();
    expect(screen.getByText(`Bật ${name}`)).toBeInTheDocument();
  }
});
