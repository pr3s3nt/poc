import appScreen from './images/acceptance-app.png';
import jobScreenshot from './images/job-pending.png';
import screenshot from './images/service-workloads.png';
import { href } from '../../app/routes';
import { t } from '../../shared/i18n';

export function CreateApplicationGuide() {
  return <>
    <section className="content-panel">
      <h2>{t('guide.app.title')}</h2>
      <p>{t('guide.app.description')}</p>
      <figure><img src={appScreen} alt={t('guide.app.screenAlt')} /><figcaption>{t('guide.app.screenCaption')}</figcaption></figure>
      <h2>{t('guide.model.title')}</h2>
      <p>{t('guide.app.workload')}</p>
      <figure className="guide-flow">
        <figcaption>{t('guide.app.flow')}</figcaption>
        <svg viewBox="0 0 540 150" className="guide-topology" role="img" aria-labelledby="guide-topology-title">
          <title id="guide-topology-title">{t('guide.app.topology')}</title>
          <defs>
            <marker id="guide-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
              <path d="M0 0 L10 5 L0 10 Z" fill="currentColor" />
            </marker>
          </defs>
          <g fill="none" stroke="currentColor" strokeWidth="1.6" markerEnd="url(#guide-arrow)">
            <path d="M102 70 H142" />
            <path d="M237 63 L293 37" markerStart="url(#guide-arrow)" />
            <path d="M237 77 L293 109" markerStart="url(#guide-arrow)" />
            <path d="M445 62 L407 36" markerStart="url(#guide-arrow)" />
            <path d="M445 78 L407 108" />
          </g>
          <g>{[
            { name: 'frontend', x: 8, y: 51 }, { name: 'backend', x: 143, y: 51 },
            { name: 'PostgreSQL', x: 299, y: 10 }, { name: 'Redis', x: 299, y: 97 },
            { name: 'worker', x: 445, y: 51 },
          ].map(({ name, x, y }) => <g key={name} transform={`translate(${x}, ${y})`}>
            <rect width="94" height="38" rx="6" fill="var(--canvas)" stroke="currentColor" />
            <text x="47" y="24" textAnchor="middle" fill="currentColor" fontSize="15">{name}</text>
          </g>)}</g>
        </svg>
        <ol>{['frontend', 'backend', 'worker'].map(name => <li key={name}>
          <strong>{name}</strong><span>{t('guide.app.flow.' + name)}</span>
        </li>)}</ol>
        <p>{t('guide.app.cache')}</p>
      </figure>
      <p>{t('guide.model.body')}</p>

      <figure><img src={screenshot} alt={t('guide.service-workloads.alt')} /><figcaption>{t('guide.service-workloads.caption')}</figcaption></figure>
    </section>
    <section className="content-panel" aria-labelledby="guide-create-steps">
      <div className="section-header"><h2 id="guide-create-steps">{t('documentation.createApplication.steps')}</h2></div>
      <p>{t('documentation.createApplication.platformPrerequisite')}</p>
      <p>{t('guide.staging.prepare')}</p>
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
        <li>{t('guide.staging.backend')} <a href={href({ name: 'documentation', article: 'connect-database' })}>{t('guide.connect-database.title')}</a></li>
        <li>{t('guide.staging.frontend')}</li>
        <li>{t('documentation.createApplication.reviewAndDeploy')}</li>
        <li>{t('guide.staging.check')}</li>
      </ol>
      <figure>
        <img src={jobScreenshot} alt={t('guide.job-pending.alt')} />
        <figcaption>{t('guide.job-pending.caption')}</figcaption>
      </figure>
      <a href={href({ name: 'documentation', article: 'create-workload' })}>{t('guide.staging.nextWorker')}</a>
    </section>
  </>;
}
