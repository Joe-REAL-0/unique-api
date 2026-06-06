import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Container, Segment } from 'semantic-ui-react';
import { getFooterHTML, getSystemName } from '../helpers';

const Footer = () => {
  const { t } = useTranslation();
  const systemName = getSystemName();
  const [footer, setFooter] = useState(getFooterHTML());
  let remainCheckTimes = 5;

  const loadFooter = () => {
    let footer_html = localStorage.getItem('footer_html');
    if (footer_html) {
      setFooter(footer_html);
    }
  };

  useEffect(() => {
    const timer = setInterval(() => {
      if (remainCheckTimes <= 0) {
        clearInterval(timer);
        return;
      }
      remainCheckTimes--;
      loadFooter();
    }, 200);
    return () => clearTimeout(timer);
  }, []);

  return (
    <Segment
      vertical
      style={{
        border: 'none',
        boxShadow: 'none',
        background: 'transparent',
        padding: '20px 0',
        margin: 0,
      }}
    >
      <Container textAlign='center' style={{ color: '#94a3b8' }}>
        {footer ? (
          <div
            className='custom-footer'
            dangerouslySetInnerHTML={{ __html: footer }}
          />
        ) : (
          <div className='custom-footer'>
            <span>
              {systemName} {process.env.REACT_APP_VERSION}
            </span>
            <span style={{ margin: '0 8px', opacity: 0.5 }}>|</span>
            <a
              href='https://github.com/Joe-REAL-0/unique-api'
              target='_blank'
              rel='noopener noreferrer'
              style={{ fontWeight: 600, color: '#6366f1' }}
            >
              Unique API
            </a>
          </div>
        )}
      </Container>
    </Segment>
  );
};

export default Footer;
