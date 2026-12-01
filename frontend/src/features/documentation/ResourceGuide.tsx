import { t } from '../../shared/i18n';
import { ArticleSection } from './ArticleSection';
import createPostgres from './images/create-postgres.png';
import reusePostgres from './images/reuse-postgres.png';

const bindings = [
  ['PGHOST', 'db.host'], ['PGPORT', 'db.port'], ['PGDATABASE', 'db.database'],
  ['PGUSER', 'db.username'], ['PGPASSWORD', 'db.password'],
  ['REDIS_HOST', 'cache.host'], ['REDIS_PORT', 'cache.port'], ['REDIS_USERNAME', 'cache.username'],
  ['REDIS_PASSWORD', 'cache.password'], ['REDIS_TLS', 'cache.tls'],
];

export function ResourceGuide() {
  return <>
    <ArticleSection id="declare-resources" title={t('guide.db.createTitle')}>
      <p>{t('guide.db.alias')}</p>
      <ol>
        <li>{t('guide.db.open')}</li>
        <li>{t('guide.db.postgres')}</li>
        <li>{t('guide.db.redis')}</li>
      </ol>
      <figure><img src={createPostgres} alt={t('guide.db.newAlt')} /><figcaption>{t('guide.db.newCaption')}</figcaption></figure>
    </ArticleSection>
    <ArticleSection id="connect-container" title={t('guide.db.bindTitle')}>
      <table className="guide-bindings">
        <caption>{t('guide.db.byWorkload')}</caption>
        <thead><tr><th scope="col">Workload</th><th scope="col">{t('guide.db.connection')}</th></tr></thead>
        <tbody>
          <tr><th scope="row">frontend</th><td>{t('guide.db.webConnection')}</td></tr>
          <tr><th scope="row">backend</th><td>{t('guide.db.apiConnection')}</td></tr>
          <tr><th scope="row">worker</th><td>{t('guide.db.workerConnection')}</td></tr>
        </tbody>
      </table>
      <p>{t('guide.db.bind')}</p>
      <table className="guide-bindings">
        <caption>{t('guide.db.caption')}</caption>
        <thead><tr><th scope="col">{t('guide.db.var')}</th><th scope="col">{t('guide.db.source')}</th></tr></thead>
        <tbody>{bindings.map(([variable, source]) => <tr key={variable}><th scope="row"><code>{variable}</code></th><td><code>{source}</code></td></tr>)}</tbody>
      </table>
      <p>{t('guide.db.cacheScope')}</p>
    </ArticleSection>
    <ArticleSection id="reuse-resources" title={t('guide.db.reuseTitle')}>
      <ol><li>{t('guide.db.reuse')}</li><li>{t('guide.db.verify')}</li></ol>
      <figure><img src={reusePostgres} alt={t('guide.db.reuseAlt')} /><figcaption>{t('guide.db.reuseCaption')}</figcaption></figure>
    </ArticleSection>
  </>;
}
