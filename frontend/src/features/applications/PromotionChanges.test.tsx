import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { PromotionChanges } from './PromotionChanges';
import type { PendingPreview } from '../workloads/api';

it('shows short image digests and resource changes before the collapsed technical review', () => {
  const before = 'repo/frontend@sha256:' + 'b'.repeat(64);
  const after = 'repo/frontend@sha256:' + 'a'.repeat(64);
  const preview: PendingPreview = {
    applicationKey: 'test', environmentKey: 'production', token: 'test', baseDeploymentSetId: 'base', baseVersion: 1, draftVersion: 1,
    changes: [{ workloadId: 'frontend', action: 'UPDATE', planHash: '', delta: {}, resources: { new: ['postgres.orders'], existing: [], unreferenced: [] },
      promotionImages: [{container: 'main', before, after}] }],
  };
  render(<PromotionChanges preview={preview} />);
  expect(screen.getByRole('row', { name: 'frontend bbbbbbbb aaaaaaaa' })).toBeVisible();
  expect(screen.getByText(/postgres.orders/)).toBeVisible();
  expect(screen.getByText('Chi tiết triển khai').closest('details')).not.toHaveAttribute('open');
});
