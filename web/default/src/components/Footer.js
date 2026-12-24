import React, { useContext } from 'react';
import { StatusContext } from '../context/Status';
import { getFooterHTML, getSystemName } from '../helpers';

const Footer = () => {
  const [{ status }] = useContext(StatusContext);
  const systemName = status?.system_name || getSystemName();
  const footer = status?.footer_html ?? getFooterHTML();

  return (
    <footer className='app-footer'>
      {footer ? (
        <div className='custom-footer' dangerouslySetInnerHTML={{ __html: footer }} />
      ) : (
        <div className='custom-footer'>
          {systemName !== 'Unique API' && <span>{systemName} · </span>}
          <a href='https://github.com/Joe-REAL-0/unique-api' target='_blank' rel='noopener noreferrer'>
            Unique API
          </a>
          {process.env.REACT_APP_VERSION && ` ${process.env.REACT_APP_VERSION}`}
        </div>
      )}
    </footer>
  );
};

export default Footer;
