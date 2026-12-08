import { parse } from 'yaml';
import { t } from '../../shared/i18n';
import { DeploymentReview, type ReviewSide } from '../preview/DeploymentReview';
import { Placements } from '../preview/Placements';
import { ResourceIntents } from '../preview/ResourceIntents';
import { PreviewEndpoints } from '../preview/PreviewEndpoints';
import type { PendingPreview } from '../workloads/api';

function shortImage(image?: string) {
  return image?.match(/@sha256:([a-f0-9]{8})[a-f0-9]{56}$/)?.[1] ?? image ?? '—';
}

function replicas(side: ReviewSide) {
  if (!side.text) return;
  try {
    const value: unknown = parse(side.text)?.spec?.replicas;
    if (typeof value === 'number') return value;
  } catch { /* Partial manifest previews may be unavailable. */ }
}

export function PromotionChanges({ preview }: { preview: PendingPreview }) {
  // Production already runs the selected release: the server sends no plan.
  if (!preview.changes.length) return <p role="status">{t('promotion.upToDate')}</p>;
  return <>
    <div style={{ overflowX: 'auto' }}><table className="plain-table">
      <thead><tr><th>Workload</th><th>{t('promotion.currentImage')}</th><th>{t('promotion.nextImage')}</th></tr></thead>
      <tbody>{preview.changes.flatMap(change => {
        const images = change.promotionImages ?? [];
        const changed = images.filter(image => image.before !== image.after);
        const rows = changed.length ? changed : [{ container: '', before: undefined, after: undefined }];
        return rows.map(image => <tr key={change.workloadId + '/' + image.container}>
          <th scope="row">{change.workloadId}{images.length > 1 && image.container ? ' / ' + image.container : ''}
            {change.action === 'REMOVE' ? ' · ' + t('applications.applicationHome.remove') : null}
            {change.action === 'DEPLOY' ? ' · ' + t('applications.applicationHome.deploy') : null}</th>
          {image.container ? <><td><code>{shortImage(image.before)}</code></td><td><code>{shortImage(image.after)}</code></td></> :
            <td colSpan={2}>{t('promotion.configChange')}</td>}
        </tr>);
      })}</tbody>
    </table></div>
    {preview.changes.map(change => <div key={change.workloadId}>
      {change.resources.new.length > 0 && <p>{t('promotion.newResources')} · {change.resources.new.join(', ')}</p>}
      {change.resources.unreferenced.length > 0 && <p>{t('promotion.unreferenced')} · {change.resources.unreferenced.join(', ')}</p>}
    </div>)}
    {(preview.review?.artifacts ?? []).map(artifact => {
      if (artifact.kind !== 'kubernetes-manifest' || !/^(Deployment|StatefulSet)\//.test(artifact.path)) return null;
      const before = replicas(artifact.before), after = replicas(artifact.after);
      return before !== undefined && after !== undefined && before !== after ?
        <p key={artifact.id}>{artifact.path} · Replicas {before} → {after}</p> : null;
    })}
    <details className="review-plan-details"><summary>{t('promotion.details')}</summary>
      {preview.changes.map(change => <div key={change.workloadId}>
        <strong>{change.workloadId}</strong>
        {change.promotionImages?.map(image => <p key={image.container} style={{ overflowWrap: 'anywhere' }}>{image.container} · <code>{image.before ?? '—'}</code> → <code>{image.after ?? '—'}</code></p>)}
        <Placements placements={change.placements} label={t('promotion.target')} />
        <ResourceIntents intents={change.resourceIntents} label={t('applications.applicationHome.resourcesOfWorkloadId', { id: change.workloadId })} />
      </div>)}
      <DeploymentReview review={preview.review} /><PreviewEndpoints changes={preview.changes} />
    </details>
  </>;
}
