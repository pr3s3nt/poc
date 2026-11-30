import { useEffect, useState } from 'react';
import { href, navigate } from '../../app/routes';
import { intlLocale, t } from '../../shared/i18n';
import type { EnvironmentKey } from '../../shared/types/application';
import { Button } from '../../shared/ui/Button';
import { getReleaseOperation, listReviewOperations, type ReviewOperation } from './api';

export function ReleaseHistory({ applicationId, environment, refreshKey }: {
  applicationId: string;
  environment: EnvironmentKey;
  refreshKey?: number;
}) {
  const linkedRelease = /^#[0-9a-f-]{36}$/i.test(window.location.hash) ? window.location.hash.slice(1) : undefined;
  const [open, setOpen] = useState(Boolean(linkedRelease));
  const [loading, setLoading] = useState(false);
  const [operations, setOperations] = useState<ReviewOperation[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!open) return;
    let active = true;
    setLoading(true);
    setFailed(false);
    setOperations([]);
    const load = linkedRelease ? getReleaseOperation(applicationId, environment, linkedRelease) : listReviewOperations(applicationId, environment);
    load.then(({ operations }) => {
      if (active) setOperations(operations ?? []);
    }).catch(() => { if (active) setFailed(true); }).finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [applicationId, environment, refreshKey, open, linkedRelease]);
  const releases = operations.filter((op) => environment === 'staging' ? op.successfulRelease : op.promotionSourceOperationId);
  return <details className="content-panel" open={open} onToggle={({ currentTarget }) => setOpen(currentTarget.open)}>
    <summary>{t('promotion.history')}</summary>
    {open ? loading ? <p role="status">{t('deployments.deploymentHistory.loadingDeploymentHistory')}</p>
      : failed ? <p role="alert">{t('promotion.historyUnavailable')}</p>
      : releases.length === 0 ? <p>{t('promotion.historyEmpty')}</p> : <ul>
      {releases.map((op) => <li key={op.id} id={op.id}>
        <code title={op.id}>{op.id.slice(0, 8)}</code>
        {op.startedAt ? <> · {new Date(op.startedAt).toLocaleString(intlLocale())}</> : null}
        {' · '}{t(`promotion.status.${op.status}`)}
        {environment === 'staging' ?
          <> <Button onClick={() => navigate({ name: 'application', applicationId, environment: 'production', promotionSource: op.id })}>{t('promotion.open')}</Button></> :
          <> · <a href={`${href({ name: 'deployments', applicationId, environment: 'staging' })}#${op.promotionSourceOperationId}`}>{t('promotion.source', { id: op.promotionSourceOperationId?.slice(0, 8) })}</a></>}
      </li>)}
    </ul> : null}
  </details>;
}
