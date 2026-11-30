import jobScreenshot from './images/job-pending.png';
import screenshot from './images/service-workloads.png';
import { href } from '../../app/routes';
import { t } from '../../shared/i18n';

export function CreateApplicationGuide() {
  return <>
    <section className="content-panel">
      <h2>{t('guide.model.title')}</h2><p>{t('guide.model.body')}</p>
      <p>{t('guide.staging.prepare')}</p>
      <figure><img src={screenshot} alt={t('guide.service-workloads.alt')} /><figcaption>{t('guide.service-workloads.caption')}</figcaption></figure>
    </section>
    <section className="content-panel" aria-labelledby="guide-create-steps">
      <div className="section-header"><h2 id="guide-create-steps">{t('documentation.createApplication.steps')}</h2></div>
      <p>{t('documentation.createApplication.platformPrerequisite')}</p>
      <ol>
        <li>{t('documentation.createApplication.openForm')}</li>
        <li>{t('documentation.createApplication.enterName')}</li>
        <li>{t('documentation.createApplication.submit')}</li>
      </ol>
      <p>{t('documentation.createApplication.duplicateName')}</p>
      <a href={href({ name: 'create-application' })}>{t('documentation.createApplication.formLink')}</a>
    </section>
    <section className="content-panel" aria-labelledby="guide-next-steps">
      <div className="section-header"><h2 id="guide-next-steps">{t('documentation.createApplication.nextSteps')}</h2></div>
      <p>{t('documentation.createApplication.environments')}</p>
      <ol>
        <li>{t('documentation.createApplication.checkSettings')}</li>
        <li>{t('guide.staging.backend')}</li>
        <li>{t('guide.staging.frontend')}</li>
        <li>{t('documentation.createApplication.reviewAndDeploy')}</li>
        <li>{t('guide.staging.check')}</li>
      </ol>
      <figure>
        <img src={jobScreenshot} alt={t('guide.job-pending.alt')} />
        <figcaption>{t('guide.job-pending.caption')}</figcaption>
      </figure>
      <a href={href({ name: 'documentation', article: 'connect-database' })}>{t('guide.connect-database.title')}</a>
    </section>
  </>;
}
