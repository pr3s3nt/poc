import { useCallback, useEffect, useRef, useState } from 'react';
import { describeError } from '../../../shared/api/client';
import { Button } from '../../../shared/ui/Button';
import { Status } from '../../../shared/ui/Status';
import { t } from '../../../shared/i18n';
import { ClusterPreview, OperationProgress } from './ClusterPreview';
import {
  applyAddon, getAddons, isBusyStatus, previewAddon, reasonText, statusText,
  type AddonView, type AddonsView, type ClusterOperation, type HubAction, type Preview,
} from './argocdApi';

type Pending = { addon: AddonView; action: HubAction };
const tone = (status: string) => status === 'READY' ? 'good' : isBusyStatus(status) ? 'neutral' : 'draft';

/** Actions allowed for one add-on status (UC-19 states). */
export function addonActions(addon: AddonView): HubAction[] {
  switch (addon.status) {
    case 'NOT_INSTALLED': return ['INSTALL'];
    case 'EXTERNAL': return ['ADOPT'];
    case 'READY': return addon.installedVersion !== addon.version ? ['UPGRADE', 'REMOVE'] : ['REMOVE'];
    case 'DRIFT': return ['UPGRADE', 'REMOVE'];
    case 'FAILED': case 'OUTCOME_UNKNOWN': return ['INSTALL', 'REMOVE'];
    default: return [];
  }
}

/**
 * Thành phần cụm (UC-19 ADD-01..03): the catalog add-ons of one spoke, each
 * delivered by an Argo CD Application on the hub. Every change is
 * Preview → Xác nhận, like the Argo CD section.
 */
export function AddonsTab({ accountKey }: { accountKey: string }) {
  const [view, setView] = useState<AddonsView | null>(null);
  const [loadError, setLoadError] = useState('');
  const [pending, setPending] = useState<Pending | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [operation, setOperation] = useState('');
  const [operationDone, setOperationDone] = useState(false);
  const alive = useRef(true);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);

  const load = useCallback(async () => {
    try {
      const next = await getAddons(accountKey);
      if (alive.current) { setView(next); setLoadError(''); }
    } catch (reason) {
      if (alive.current) setLoadError(describeError(reason, t('argocd.addons.loadFailed')));
    }
  }, [accountKey]);
  useEffect(() => { void load(); }, [load]);

  // A change started elsewhere: refresh until it settles.
  const running = !!view?.addons.some((addon) => isBusyStatus(addon.status));
  const inFlight = !!operation && !operationDone;
  useEffect(() => {
    if (!running || inFlight) return;
    const timer = setInterval(() => void load(), 5000);
    return () => clearInterval(timer);
  }, [running, inFlight, load]);

  async function plan(next: Pending) {
    setBusy(true); setError(''); setNotice(''); setPreview(null); setPending(next); setOperation(''); setOperationDone(false);
    try {
      const result = await previewAddon(accountKey, next.addon.key, next.action);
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
      const { operationId } = await applyAddon(accountKey, pending.addon.key, preview.token);
      if (!alive.current) return;
      setOperation(operationId); setOperationDone(false); setPreview(null);
      void load();
    } catch (reason) {
      if (alive.current) { setError(describeError(reason, t('argocd.error.apply'))); setPreview(null); setPending(null); }
    } finally {
      if (alive.current) setBusy(false);
    }
  }

  function finished(op: ClusterOperation) {
    setNotice(op.status === 'SUCCEEDED' ? t('argocd.operation.succeeded') : '');
    setOperationDone(true);
    void load();
  }

  const blocked = busy || inFlight || running || !view?.spoke;
  const names = new Map((view?.addons ?? []).map((addon) => [addon.key, addon.name]));
  const version = (addon: AddonView) => addon.installedVersion && addon.installedVersion !== addon.version
    ? `${addon.installedVersion} → ${addon.version}` : addon.version;

  return <section className="content-panel" aria-labelledby={`addons-${accountKey}`}>
    <div className="section-header"><div><h2 id={`addons-${accountKey}`}>{t('argocd.addons.title')}</h2></div>
      <Button type="button" onClick={() => void load()} disabled={busy}>{t('argocd.addons.reload')}</Button></div>
    {loadError ? <div className="form-error" role="alert">{loadError}</div> : null}
    {!view && !loadError ? <p role="status" aria-busy="true">{t('argocd.addons.loading')}</p> : null}
    {view && !view.spoke ? <p className="feature-note">{t('argocd.addons.notSpoke')}</p> : null}
    {view ? <table className="connection-table" aria-label={t('argocd.addons.title')}>
      <thead><tr><th scope="col">{t('argocd.addons.addon')}</th><th scope="col">{t('argocd.version')}</th><th scope="col">{t('argocd.addons.status')}</th><th scope="col">{t('argocd.addons.actions')}</th></tr></thead>
      <tbody>{view.addons.map((addon) => <tr key={addon.key} className={pending?.addon.key === addon.key ? 'row-selected' : undefined}>
        <td data-label={t('argocd.addons.addon')}><strong>{addon.name}</strong>
          {addon.requires.length ? <small className="connection-key">{t('argocd.addons.requires', { value: addon.requires.map((key) => names.get(key) ?? key).join(', ') })}</small> : null}</td>
        <td data-label={t('argocd.version')}>{version(addon)}</td>
        <td data-label={t('argocd.addons.status')}><Status tone={tone(addon.status)}>{statusText(addon.status)}</Status>
          {addon.reasonCode ? <span className="field-error"> {reasonText(addon.reasonCode)}</span> : null}</td>
        <td data-label={t('argocd.addons.actions')}><div className="argocd-actions">{addonActions(addon).map((action) =>
          <Button key={action} type="button" tone={action === 'REMOVE' ? 'danger' : undefined} disabled={blocked}
            aria-label={`${t(`argocd.addons.action.${action}`)} ${addon.name}`}
            onClick={() => void plan({ addon, action })}>{t(addon.status === 'FAILED' && action === 'INSTALL' ? 'argocd.action.retry' : `argocd.addons.action.${action}`)}</Button>)}</div></td>
      </tr>)}</tbody>
    </table> : null}

    {busy && !preview ? <p role="status" aria-busy="true">{t('argocd.previewing')}</p> : null}
    {preview && pending ? <>
      <p><strong>{t(`argocd.addons.action.${pending.action}`)} · {pending.addon.name}</strong></p>
      <ClusterPreview preview={preview} busy={busy} onConfirm={() => void confirm()} onBack={() => { setPreview(null); setPending(null); }} />
    </> : null}
    {operation ? <OperationProgress id={operation} onFinished={finished} /> : null}
    {error ? <p className="form-error" role="alert">{error}</p> : null}
    {notice ? <p className="form-success" role="status">{notice}</p> : null}
  </section>;
}
