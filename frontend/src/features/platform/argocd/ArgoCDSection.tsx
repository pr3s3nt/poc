import { useEffect, useRef, useState } from 'react';
import { describeError } from '../../../shared/api/client';
import { Button } from '../../../shared/ui/Button';
import { Status } from '../../../shared/ui/Status';
import { intlLocale, t } from '../../../shared/i18n';
import { ClusterPreview, OperationProgress } from './ClusterPreview';
import {
  applyHub, applySpoke, isBusyStatus, previewHub, previewSpoke, reasonText, statusText,
  type ArgoSummary, type ClusterOperation, type HubAction, type Preview, type SpokeAction,
} from './argocdApi';

type Pending = { target: 'hub'; action: HubAction } | { target: 'spoke'; action: SpokeAction };
const tone = (status: string) => status === 'READY' ? 'good' : isBusyStatus(status) ? 'neutral' : 'draft';

/**
 * Argo CD role of one Kubernetes account (UC-19): make it the hub, connect it
 * as a spoke, upgrade or remove. Every change goes Preview → Xác nhận; the
 * server re-plans at apply time, so a stale token is rejected, never replayed.
 */
export function ArgoCDSection({ accountKey, summary, onChanged }: { accountKey: string; summary: ArgoSummary; onChanged(): Promise<void> | void }) {
  const hub = summary.hub;
  const isHub = hub?.accountKey === accountKey;
  const spoke = summary.spokes.find((item) => item.accountKey === accountKey);
  const hubReady = hub?.status === 'READY';
  const [pending, setPending] = useState<Pending | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [address, setAddress] = useState(spoke?.address ?? '');
  const [askAddress, setAskAddress] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [operation, setOperation] = useState('');
  const [operationDone, setOperationDone] = useState(false);
  const alive = useRef(true);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);

  // While a change started elsewhere is running, refresh the summary.
  const running = isBusyStatus(isHub ? hub?.status : undefined) || isBusyStatus(spoke?.status);
  useEffect(() => {
    if (!running || (operation && !operationDone)) return;
    const timer = setInterval(() => void onChanged(), 5000);
    return () => clearInterval(timer);
  }, [running, operation, operationDone, onChanged]);

  async function plan(next: Pending) {
    setBusy(true); setError(''); setNotice(''); setPreview(null); setPending(next); setOperation(''); setOperationDone(false);
    try {
      const result = next.target === 'hub' ? await previewHub(accountKey, next.action)
        : await previewSpoke(accountKey, next.action, next.action === 'CONNECT' && !isHub ? address.trim() : '');
      if (alive.current) setPreview(result);
    } catch (reason) {
      if (alive.current) { setError(describeError(reason, t('argocd.error.preview'))); setPending(null); }
    } finally {
      if (alive.current) setBusy(false);
    }
  }

  async function confirm() {
    if (!preview?.token || !pending) return;
    setBusy(true); setError('');
    try {
      const { operationId } = pending.target === 'hub' ? await applyHub(accountKey, preview.token) : await applySpoke(accountKey, preview.token);
      if (!alive.current) return;
      setOperation(operationId); setOperationDone(false); setPreview(null); setAskAddress(false);
    } catch (reason) {
      if (alive.current) { setError(describeError(reason, t('argocd.error.apply'))); setPreview(null); setPending(null); }
    } finally {
      if (alive.current) setBusy(false);
    }
  }

  function finished(op: ClusterOperation) {
    setNotice(op.status === 'SUCCEEDED' ? t('argocd.operation.succeeded') : '');
    setPending(null);
    setOperationDone(true);
    void onChanged();
  }

  const inFlight = !!operation && !operationDone;
  const blocked = busy || inFlight || running;
  const when = (value?: string) => value ? new Date(value).toLocaleString(intlLocale()) : '—';
  const connectedSpokes = summary.spokes.filter((item) => item.accountKey !== accountKey || isHub);

  return <section className="content-panel" aria-labelledby={`argocd-${accountKey}`}>
    <div className="section-header"><div><h2 id={`argocd-${accountKey}`}>Argo CD</h2></div></div>
    <dl className="argocd-facts">
      {isHub && hub ? <>
        <dt>{t('argocd.role')}</dt><dd>{t('argocd.role.hub')} <Status tone={tone(hub.status)}>{statusText(hub.status)}</Status>{hub.reasonCode ? <span className="field-error"> {reasonText(hub.reasonCode)}</span> : null}</dd>
        <dt>{t('argocd.version')}</dt><dd>{hub.version || '—'}{hub.ownership === 'ADOPTED' ? ` · ${t('argocd.adopted')}` : ''}</dd>
        <dt>{t('argocd.spokes')}</dt><dd>{connectedSpokes.length ? connectedSpokes.map((item) => `${item.accountKey}${item.inCluster ? ` (${t('argocd.inCluster')})` : ''} · ${statusText(item.status)}`).join(', ') : t('argocd.noSpokes')}</dd>
      </> : null}
      {spoke ? <>
        <dt>{isHub ? t('argocd.spokeRole') : t('argocd.role')}</dt><dd>{t('argocd.role.spoke')} <Status tone={tone(spoke.status)}>{statusText(spoke.status)}</Status>{spoke.reasonCode ? <span className="field-error"> {reasonText(spoke.reasonCode)}</span> : null}</dd>
        <dt>{t('argocd.address')}</dt><dd>{spoke.inCluster ? t('argocd.inCluster') : <code>{spoke.address}</code>}</dd>
        <dt>{t('argocd.checkedAt')}</dt><dd>{when(spoke.checkedAt)}</dd>
      </> : null}
      {!isHub && !spoke ? <><dt>{t('argocd.role')}</dt><dd>{t('argocd.role.none')}</dd></> : null}
    </dl>

    {!preview && !inFlight ? <div className="form-actions argocd-actions">
      {!hub ? <Button type="button" tone="primary" disabled={blocked} onClick={() => void plan({ target: 'hub', action: 'INSTALL' })}>{t('argocd.action.install')}</Button> : null}
      {isHub && hub && ['FAILED', 'OUTCOME_UNKNOWN'].includes(hub.status) ? <Button type="button" disabled={blocked} onClick={() => void plan({ target: 'hub', action: 'INSTALL' })}>{t('argocd.action.retry')}</Button> : null}
      {isHub && hub?.upgradeAvailable ? <Button type="button" disabled={blocked} onClick={() => void plan({ target: 'hub', action: 'UPGRADE' })}>{t('argocd.action.upgrade')}</Button> : null}
      {!spoke || spoke.status === 'REJECTED' ? <Button type="button" disabled={blocked || !hubReady} aria-describedby={!hubReady ? `argocd-hint-${accountKey}` : undefined}
        onClick={() => isHub ? void plan({ target: 'spoke', action: 'CONNECT' }) : setAskAddress(true)}>{spoke?.status === 'REJECTED' ? t('argocd.action.retryConnect') : t('argocd.action.connect')}</Button> : null}
      {spoke && spoke.status !== 'REJECTED' ? <Button type="button" disabled={blocked} onClick={() => void plan({ target: 'spoke', action: 'DISCONNECT' })}>{t('argocd.action.disconnect')}</Button> : null}
      {spoke?.status === 'REJECTED' ? <Button type="button" disabled={blocked} onClick={() => void plan({ target: 'spoke', action: 'DISCONNECT' })}>{t('argocd.action.forget')}</Button> : null}
      {isHub ? <Button type="button" tone="danger" disabled={blocked} onClick={() => void plan({ target: 'hub', action: 'REMOVE' })}>{t('argocd.action.remove')}</Button> : null}
    </div> : null}
    {!hubReady && !isHub && !spoke ? <p className="feature-note" id={`argocd-hint-${accountKey}`}>{t('argocd.hint.hubNotReady')}</p> : null}

    {askAddress && !preview && !inFlight ? <form className="preview-form" onSubmit={(event) => { event.preventDefault(); void plan({ target: 'spoke', action: 'CONNECT' }); }}>
      <div className="field"><label htmlFor={`argocd-address-${accountKey}`}>{t('argocd.address')}</label>
        <input id={`argocd-address-${accountKey}`} type="url" required maxLength={512} placeholder="https://cluster-api.example:6443" value={address} onChange={(event) => setAddress(event.target.value)} aria-describedby={`argocd-address-help-${accountKey}`} />
        <small id={`argocd-address-help-${accountKey}`}>{t('argocd.addressHelp')}</small></div>
      <div className="form-actions"><Button type="button" onClick={() => setAskAddress(false)} disabled={busy}>{t('argocd.preview.back')}</Button><Button type="submit" tone="primary" disabled={busy || !address.trim()}>{t(busy ? 'argocd.previewing' : 'argocd.preview')}</Button></div>
    </form> : null}

    {busy && !preview && !askAddress ? <p role="status" aria-busy="true">{t('argocd.previewing')}</p> : null}
    {preview ? <ClusterPreview preview={preview} busy={busy} onConfirm={() => void confirm()} onBack={() => { setPreview(null); setPending(null); }} /> : null}
    {operation ? <OperationProgress id={operation} onFinished={finished} /> : null}
    {error ? <p className="form-error" role="alert">{error}</p> : null}
    {notice ? <p className="form-success" role="status">{notice}</p> : null}
  </section>;
}
