import confirmScreenshot from './images/confirm-promotion.png';
import promoteScreenshot from './images/promote.png';
import type { ComponentType } from 'react';
import { documentationGroups, href, type DocumentationArticle } from '../../app/routes';
import { t } from '../../shared/i18n';
import { CreateApplicationGuide } from './CreateApplicationGuide';
import { CreateWorkloadGuide } from './CreateWorkloadGuide';
import { EnvFileGuide } from './EnvFileGuide';
import { ResourceGuide } from './ResourceGuide';
import { KeycloakGuide } from './KeycloakGuide';
import { PassboltGuide } from './PassboltGuide';
import './documentation.css';

const articles: Record<DocumentationArticle, { titleKey: string; Content?: ComponentType }> = {
  'create-application': {
    titleKey: 'guide.staging.title',
    Content: CreateApplicationGuide,
  },
  'promote-production': { titleKey: 'guide.promote-production.title' },
  'update-image': { titleKey: 'guide.update-image.title' },
  'connect-database': { titleKey: 'guide.connect-database.title', Content: ResourceGuide },
  'preview-error': { titleKey: 'guide.preview-error.title' },
  'deploy-pending': { titleKey: 'guide.deploy-pending.title' },
  'service-unreachable': { titleKey: 'guide.service-unreachable.title' },
  'promotion-blocked': { titleKey: 'guide.promotion-blocked.title' },
  'create-workload': {
    titleKey: 'documentation.createWorkload.title',
    Content: CreateWorkloadGuide,
  },
  'write-env-file': {
    titleKey: 'documentation.envFile.title',
    Content: EnvFileGuide,
  },
  'deploy-passbolt': {
    titleKey: 'documentation.passbolt.title',
    Content: PassboltGuide,
  },
  'deploy-keycloak': {
    titleKey: 'documentation.keycloak.title',
    Content: KeycloakGuide,
  },
};

export function DocumentationPage({ article }: { article: DocumentationArticle }) {
  const { titleKey, Content } = articles[article];
  return <div className="page documentation-layout">
    <nav className="content-panel documentation-menu" aria-labelledby="documentation-articles">
      <h2 id="documentation-articles">{t('documentation.articles')}</h2>
      {documentationGroups.map(group => <section key={group.key}>
        <h3>{t('guide.group.' + group.key)}</h3>
        <ul>{group.articles.map(slug => <li key={slug}>
          <a href={href({ name: 'documentation', article: slug })} aria-current={article === slug ? 'page' : undefined}>
            {t(articles[slug].titleKey)}
          </a>
        </li>)}</ul>
      </section>)}
    </nav>
    <article aria-labelledby="documentation-title">
      <header className="page-header">
        <div>
          <p className="eyebrow">{t('app.appShell.documentation')}</p>
          <h1 id="documentation-title">{t(titleKey)}</h1>
        </div>
      </header>
      {Content ? <Content /> : <section className="content-panel">
        <p>{t('guide.' + article + '.start')}</p>
        <ol>{['first', 'second', 'third'].map(step =>
          <li key={step}>{t('guide.' + article + '.' + step)}</li>)}</ol>
        {article === 'promote-production' && <>
          <figure>
            <img src={promoteScreenshot} alt={t('guide.promote.alt')} />
            <figcaption>{t('guide.promote.caption')}</figcaption>
          </figure>
          <figure>
            <img src={confirmScreenshot} alt={t('guide.confirm.alt')} />
            <figcaption>{t('guide.confirm.caption')}</figcaption>
          </figure>
        </>}
      </section>}
    </article>
  </div>;
}
