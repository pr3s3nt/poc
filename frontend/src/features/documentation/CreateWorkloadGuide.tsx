import jobScreenshot from './images/job-done.png';
import screenshot from './images/add-workload.png';
import { href } from '../../app/routes';
import { t } from '../../shared/i18n';
import { ArticleSection } from './ArticleSection';

export function CreateWorkloadGuide() {
  return <>
    <ArticleSection id="workload-add" title={t('workloads.workloadEditor.addWorkload')}>
      <ol>
        <li>{t('documentation.createWorkload.open')}</li>
        <li>{t('documentation.createWorkload.choose')}</li>
        <li>{t('documentation.createWorkload.container')}</li>
      </ol>
      <p>{t('guide.worker.bindings')} <a href={href({ name: 'documentation', article: 'connect-database' }) + '#reuse-resources'}>{t('guide.db.reuseTitle')}</a></p>
      <figure><img src={screenshot} alt={t('guide.add-workload.alt')} /><figcaption>{t('guide.add-workload.caption')}</figcaption></figure>
      <p>{t('documentation.createWorkload.naming')}</p>
    </ArticleSection>
    <ArticleSection id="workload-configure" title={t('documentation.createWorkload.configure')}>
      <p>{t('documentation.createWorkload.runtime')}</p>
      <ul>
        <li><code>Deployment</code> {t('documentation.createWorkload.deployment')}</li>
        <li><code>StatefulSet</code> {t('documentation.createWorkload.statefulSet')}</li>
        <li><code>CronJob</code> {t('documentation.createWorkload.cronJob')}</li>
      </ul>
      <p>{t('documentation.createWorkload.dependencies')}</p>
      <p>{t('documentation.createWorkload.network')}</p>
      <p>{t('documentation.createWorkload.advanced')}</p>
      <a href={href({ name: 'documentation', article: 'write-env-file' })}>{t('documentation.envFile.title')}</a>
    </ArticleSection>
    <ArticleSection id="workload-deploy" title={t('documentation.createWorkload.deploy')}>
      <ol>
        <li>{t('documentation.createWorkload.saveDraft')}</li>
        <li>{t('documentation.createWorkload.preview')}</li>
        <li>{t('documentation.createWorkload.confirmDeploy')}</li>
      </ol>
      <p>{t('guide.worker.check')}</p>
      <figure>
        <img src={jobScreenshot} alt={t('guide.job-done.alt')} />
        <figcaption>{t('guide.job-done.caption')}</figcaption>
      </figure>
      <a href={href({ name: 'documentation', article: 'promote-production' })}>{t('guide.promote-production.title')}</a>
    </ArticleSection>
  </>;
}
