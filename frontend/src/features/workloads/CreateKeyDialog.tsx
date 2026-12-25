import { useEffect, useRef, useState } from 'react';
import { ApiError, isBusy, isStaleConflict } from '../../shared/api/client';
import type { Application, EnvironmentKey } from '../../shared/types/application';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { createKey, getConfiguration, type Configuration, type KeyKind } from '../configuration/api';
import { t } from '../../shared/i18n';
import type { KeyCatalog } from './bindings';

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
type Ready = Extract<KeyCatalog, { status: 'ready' }>;

// Creates one Application variable or secret without leaving the workload editor
// (UC-16 BR-21, UC-12 BR-24..28). The key is committed by the create-only API, on its
// own: cancelling or failing the workload Save later keeps it. The secret exists only
// in this masked input and the request. Nothing here retries a create on its own.
export function CreateKeyDialog({ application, environment, kind, suggestedName, catalog, onConfiguration, onCreated, onClose }: {
  application: Application; environment: EnvironmentKey; kind: KeyKind; suggestedName: string; catalog: Ready;
  onConfiguration(configuration: Configuration): void;
  onCreated(name: string): void;
  onClose(): void;
}) {
  const secret = kind === 'SECRET';
  const [name, setName] = useState(NAME.test(suggestedName) ? suggestedName : '');
  const [value, setValue] = useState('');
  const [busy, setBusy] = useState(false);
  const [fileReading, setFileReading] = useState(false);
  const fileReadVersion = useRef(0);
  const [error, setError] = useState('');
  // reviewed: a GET after a duplicate / unknown outcome has shown the current keys.
  const [reviewed, setReviewed] = useState(false);
  const [unknown, setUnknown] = useState(false);
  const alive = useRef(true);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);

  const trimmedProblem = !NAME.test(name) ? t('workloads.createKey.nameInvalid') : !value ? t('workloads.createKey.valueRequired') : value.includes('\u0000') ? t('workloads.createKey.valueNul') : '';
  const existing = catalog.keys.find((key) => key.name === name);

  async function review(): Promise<boolean> {
    try {
      const latest = await getConfiguration(application.id, environment);
      if (!alive.current) return false;
      onConfiguration(latest);
      if (alive.current) setReviewed(true);
      return true;
    } catch {
      if (alive.current) setError(t('workloads.createKey.reviewFailed'));
      return false;
    }
  }

  async function submit() {
    if (fileReading || busy || trimmedProblem) return;
    setBusy(true); setError(''); setUnknown(false); setReviewed(false);
    try {
      const result = await createKey(application.id, environment, name, kind, value, catalog.version);
      if (!alive.current) return;
      onConfiguration(result);
      onCreated(name);
    } catch (err) {
      if (!alive.current) return;
      if (err instanceof ApiError && err.code === 'DUPLICATE') { setError(err.message); await review(); }
      else if (isStaleConflict(err)) { setError(`${(err as ApiError).message} ${t('workloads.createKey.reloadedNotice')}`); await review(); }
      else if (isBusy(err)) setError((err as ApiError).message);
      else if (err instanceof ApiError && err.status < 500 && err.code !== 'COMMIT_UNCERTAIN') setError(err.message);
      else { setUnknown(true); setError(t('workloads.createKey.unknownOutcome')); }
    } finally {
      if (alive.current) setBusy(false);
    }
  }

  async function readSecretFile(file?: File) {
    if (!file) return;
    const at = ++fileReadVersion.current;
    if (file.size > 65536) { setError(t('workloads.volumes.fileReadError')); return; }
    setFileReading(true); setError('');
    try {
      const content = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => { try { resolve(new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(reader.result as ArrayBuffer)); } catch { reject(new Error('invalid text file')); } };
        reader.onerror = () => reject(new Error('file read failed'));
        reader.readAsArrayBuffer(file);
      });
      if (alive.current && at === fileReadVersion.current) setValue(content);
    } catch {
      if (alive.current && at === fileReadVersion.current) setError(t('workloads.volumes.fileReadError'));
    } finally {
      if (alive.current && at === fileReadVersion.current) setFileReading(false);
    }
  }

  const title = secret ? t('workloads.createKey.titleSecret') : t('workloads.createKey.titleVariable');
  const canUseExisting = reviewed && existing?.kind === kind;
  return <Dialog label={title} busy={busy || fileReading} onClose={onClose}>
    <h2>{title}</h2>
    <p className="muted">{t('workloads.createKey.scope', { application: application.name, environment })}</p>
    <label className="field">{t('workloads.createKey.nameLabel')}<input value={name} disabled={busy || fileReading} autoComplete="off" spellCheck={false} onChange={(event) => { setName(event.target.value); setReviewed(false); }} /></label>
    <label className="field">{secret ? t('workloads.createKey.secretValueLabel') : t('workloads.createKey.valueLabel')}<input type={secret ? 'password' : 'text'} value={value} disabled={busy || fileReading} autoComplete={secret ? 'new-password' : 'off'} spellCheck={false} onChange={(event) => { fileReadVersion.current += 1; setValue(event.target.value); }} /></label>
    {secret ? <label className="field">{t('workloads.volumes.readFile')}<input type="file" disabled={busy || fileReading} onChange={event => void readSecretFile(event.target.files?.[0])} /></label> : null}
    <p className="muted">{t('workloads.createKey.boundary', { environment })}</p>
    {error ? <div className="form-error" role="alert">{error}</div> : null}
    {unknown ? <div className="form-actions"><Button type="button" disabled={busy || fileReading} onClick={() => void review()}>{t('workloads.createKey.reviewConfig')}</Button></div> : null}
    {reviewed && existing && existing.kind !== kind ? <div className="form-info" role="status">{t('workloads.createKey.otherKind', { name })}</div> : null}
    <div className="form-actions">
      <Button type="button" disabled={busy || fileReading} onClick={onClose}>{t('workloads.createKey.cancel')}</Button>
      {canUseExisting ? <Button type="button" disabled={busy || fileReading} onClick={() => onCreated(name)}>{t('workloads.createKey.useExisting')}</Button> : null}
      <Button tone="primary" type="button" disabled={busy || fileReading || Boolean(trimmedProblem) || unknown && !reviewed} aria-describedby={trimmedProblem ? 'create-key-problem' : undefined} onClick={() => void submit()}>{busy ? t('workloads.createKey.creating') : t('workloads.createKey.submit')}</Button>
    </div>
    {trimmedProblem && (name || value) ? <small id="create-key-problem" className="muted">{trimmedProblem}</small> : null}
  </Dialog>;
}
