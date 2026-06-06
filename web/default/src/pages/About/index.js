import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, Header, Icon } from 'semantic-ui-react';
import { API, showError } from '../../helpers';
import { marked } from 'marked';

const About = () => {
  const { t } = useTranslation();
  const [about, setAbout] = useState('');
  const [aboutLoaded, setAboutLoaded] = useState(false);

  const displayAbout = async () => {
    setAbout(localStorage.getItem('about') || '');
    const res = await API.get('/api/about');
    const { success, message, data } = res.data;
    if (success) {
      let aboutContent = data;
      if (!data.startsWith('https://')) {
        aboutContent = marked.parse(data);
      }
      setAbout(aboutContent);
      localStorage.setItem('about', aboutContent);
    } else {
      showError(message);
      setAbout(t('about.loading_failed'));
    }
    setAboutLoaded(true);
  };

  useEffect(() => {
    displayAbout().then();
  }, []);

  if (aboutLoaded && about !== '') {
    if (about.startsWith('https://')) {
      return (
        <iframe
          src={about}
          style={{ width: '100%', height: '100vh', border: 'none' }}
        />
      );
    }
    return (
      <div className="about-container">
        <div
          style={{ fontSize: 'larger' }}
          dangerouslySetInnerHTML={{ __html: about }}
        ></div>
      </div>
    );
  }

  return (
    <div className='about-container'>
      <div className='about-hero'>
        <h1>{t('about.title')}</h1>
        <p>{t('about.description')}</p>
      </div>

      <div className='about-features'>
        <div className='feature-card'>
          <div className='feature-icon'>
            <Icon name='key' />
          </div>
          <div className='feature-title'>{t('about.features.token.title')}</div>
          <div className='feature-desc'>{t('about.features.token.desc')}</div>
        </div>

        <div className='feature-card'>
          <div className='feature-icon'>
            <Icon name='random' />
          </div>
          <div className='feature-title'>{t('about.features.relay.title')}</div>
          <div className='feature-desc'>{t('about.features.relay.desc')}</div>
        </div>

        <div className='feature-card'>
          <div className='feature-icon'>
            <Icon name='terminal' />
          </div>
          <div className='feature-title'>{t('about.features.prompt.title')}</div>
          <div className='feature-desc'>{t('about.features.prompt.desc')}</div>
        </div>

        <div className='feature-card'>
          <div className='feature-icon'>
            <Icon name='sitemap' />
          </div>
          <div className='feature-title'>{t('about.features.channel.title')}</div>
          <div className='feature-desc'>{t('about.features.channel.desc')}</div>
        </div>
      </div>

      <Card fluid className='tech-section'>
        <Card.Content>
          <Header as='h3'>{t('about.tech_title')}</Header>
          <div style={{ lineHeight: '1.8', color: '#475569', marginTop: '16px', fontSize: '1.1em' }}>
            {t('about.tech_desc')}
          </div>
          <div style={{ marginTop: '24px', paddingTop: '24px', borderTop: '1px solid #e2e8f0', display: 'flex', alignItems: 'center', gap: '8px' }}>
            <Icon name='github' size='large' />
            <span style={{ fontWeight: 600 }}>{t('about.repository')}</span>
            <a href='https://github.com/Joe-REAL-0/unique-api' target='_blank' rel='noopener noreferrer' style={{ color: '#6366f1' }}>
              Joe-REAL-0/unique-api
            </a>
          </div>
        </Card.Content>
      </Card>
    </div>
  );
};

export default About;
