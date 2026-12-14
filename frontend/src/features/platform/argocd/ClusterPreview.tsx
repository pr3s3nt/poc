import { useEffect, useRef, useState } from 'react';
import { Button } from '../../../shared/ui/Button';
import { Status } from '../../../shared/ui/Status';
import { intlLocale, t } from '../../../shared/i18n';
import { checkText, getOperation, isFinished, reasonText, statusText, stepText, type ClusterOperation, type Preview } from './argocdApi';

/** Preview → confirm panel shared by hub, spoke and add-on changes (UC-19). */
export function ClusterPreview({ preview, busy, onConfirm, onBack }: { preview: Preview; busy: boolean; onConfirm(): void; onBack(): void }) {
  const ready = preview.status === 'READY' && !!preview.token;
  const counts = preview.objects.reduce<Record<string, number>>((acc, o) => { acc[o.action] = (acc[o.action] ?? 0) + 1; return acc; }, {});
  return <div className="preview-result" role="region" aria-label={t('argocd.preview.title')}>
    <h3>{t('argocd.preview.title')}</h3>
    {preview.checks.length ? <ul aria-label={t('argocd.preview.checks')}>{preview.checks.map((check) => <li key={check.key}>
      {checkText(check.key)}: <Status tone={check.status === 'PASS' ? 'good' : check.status === 'FAIL' ? 'draft' : 'neutral'}>{t(`argocd.check.status.${check.status}`)}</Status>
      {check.reasonCode ? ` — ${reasonText(check.reasonCode)}` : ''}</li>)}</ul> : null}
    {preview.blockers.length ? <div className="form-error" role="alert"><strong>{t('argocd.preview.blocked')}</strong><ul>{preview.blockers.map((blocker, i) => <li key={`${blocker.code}-${i}`}>{reasonText(blocker.code)}{blocker.subject ? ` (${blocker.subject})` : ''}</li>)}</ul></div> : null}
    {preview.missingArtifacts.length ? <details open><summary>{t('argocd.preview.missingArtifacts', { count: preview.missingArtifacts.length })}</summary><ul>{preview.missingArtifacts.map((item) => <li key={item}><code>{item}</code></li>)}</ul></details> : null}
    {preview.objects.length ? <details><summary>{t('argocd.preview.objects', { apply: counts.APPLY ?? 0, remove: counts.DELETE ?? 0, label: (counts.LABEL ?? 0) + (counts.UNLABEL ?? 0) })}</summary>
      <table className="plain-table"><thead><tr><th>{t('argocd.preview.cluster')}</th><th>{t('argocd.preview.action')}</th><th>Kind</th><th>Namespace</th><th>{t('argocd.preview.name')}</th></tr></thead>
        <tbody>{preview.objects.map((o, i) => <tr key={`${o.cluster}-${o.kind}-${o.namespace}-${o.name}-${i}`}><td>{t(`argocd.cluster.${o.cluster}`)}</td><td>{t(`argocd.objectAction.${o.action}`)}</td><td>{o.kind}</td><td>{o.namespace || '—'}</td><td>{o.name}</td></tr>)}</tbody></table></details> : null}
    <div className="form-actions">
      <Button type="button" onClick={onBack} disabled={busy}>{t('argocd.preview.back')}</Button>
      <Button type="button" tone="primary" onClick={onConfirm} disabled={!ready || busy}>{t(busy ? 'argocd.preview.confirming' : 'argocd.preview.confirm')}</Button>
    </div>
  </div>;
}

/** Polls one cluster operation until it finishes, then reports the result. */
export function OperationProgress({ id, onFinished }: { id: string; onFinished(op: ClusterOperation): void }) {
  const [op, setOp] = useState<ClusterOperation | null>(null);
  const [error, setError] = useState(false);
  const done = useRef(onFinished);
  done.current = onFinished;
  useEffect(() => {
    let alive = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const tick = async () => {
      try {
        const next = await getOperation(id);
        if (!alive) return;
        setOp(next); setError(false);
        if (isFinished(next.status)) { done.current(next); return; }
      } catch {
        if (alive) setError(true);
      }
      if (alive) timer = setTimeout(() => void tick(), 2000);
    };
    void tick();
    return () => { alive = false; if (timer) clearTimeout(timer); };
  }, [id]);
  const time = (value?: string) => value ? new Date(value).toLocaleTimeString(intlLocale()) : '';
  return <div role="status" aria-label={t('argocd.operation.title')}>
    <h3>{t('argocd.operation.title')} {op ? <Status tone={op.status === 'SUCCEEDED' ? 'good' : op.status === 'RUNNING' ? 'neutral' : 'draft'}>{statusText(op.status)}</Status> : null}</h3>
    {error ? <p className="form-error">{t('argocd.operation.loadFailed')}</p> : null}
    {op ? <ol className="execution-timeline">{op.steps.map((step) => <li key={step.key} className={`execution-step execution-${step.status.toLowerCase()}`}>
      <div className="execution-step-row"><strong>{stepText(step.key)}</strong> <Status tone={step.status === 'SUCCEEDED' ? 'good' : step.status === 'FAILED' ? 'draft' : 'neutral'}>{statusText(step.status)}</Status>
        <span className="execution-time">{time(step.finishedAt ?? step.startedAt)}</span>
        {step.reasonCode ? <div className="field-error">{reasonText(step.reasonCode)}</div> : null}</div>
    </li>)}</ol> : <p>{t('argocd.operation.loading')}</p>}
    {op?.reasonCode && !op.steps.some((step) => step.reasonCode === op.reasonCode) ? <p className="form-error">{reasonText(op.reasonCode)}</p> : null}
  </div>;
}
