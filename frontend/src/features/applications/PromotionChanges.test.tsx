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

it('reports an up-to-date Production instead of crashing on a preview without a plan', () => {
  const preview = {
    applicationKey: 'test', environmentKey: 'production', token: 'test', baseDeploymentSetId: 'base', baseVersion: 1, draftVersion: 1, changes: [],
    review: { version: 0, planHash: '', nodes: null, edges: null, batches: null, artifacts: null },
  } as unknown as PendingPreview;
  render(<PromotionChanges preview={preview} />);
  expect(screen.getByRole('status')).toHaveTextContent('Production đã chạy bản Staging này. Không có thay đổi để triển khai.');
  expect(screen.queryByRole('table')).toBeNull();
});
