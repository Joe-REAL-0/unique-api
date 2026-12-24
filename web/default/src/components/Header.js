import React, { useContext, useState } from 'react';
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Dropdown, Icon } from 'semantic-ui-react';
import { AuthContext } from '../context/Auth';
import { StatusContext } from '../context/Status';
import { getLogo, getSystemName } from '../helpers';

const publicLinks = [
  ['dashboard', '/', 'chart bar'],
  ['about', '/about', 'info circle'],
];
const adminLinks = [
  ['channel', '/channel', 'sitemap'],
  ['log', '/log', 'book'],
  ['setting', '/setting', 'setting'],
];
const languages = [
  { key: 'zh', text: '中文', value: 'zh' },
  { key: 'en', text: 'English', value: 'en' },
];

const Header = () => {
  const { t, i18n } = useTranslation();
  const { isAuthenticated, logout } = useContext(AuthContext);
  const [{ status }] = useContext(StatusContext);
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const [open, setOpen] = useState(false);
  const logo = status?.logo || getLogo();
  const links = isAuthenticated ? [...publicLinks, ...adminLinks] : publicLinks;

  const handleLogout = () => {
    logout();
    navigate('/');
  };

  return (
    <header className='app-header' onKeyDown={(e) => e.key === 'Escape' && setOpen(false)}>
      <div className='header-inner'>
        <Link className='brand' to='/' onClick={() => setOpen(false)}>
          {logo === '/logo.png' ? (
            <svg viewBox='0 0 36 32' width='36' height='32' fill='currentColor' aria-hidden='true'>
              <path d='M6 2h8L8 21l3 3h9l7-22h8l-8 25-6 5H7l-7-8z' />
              <path d='M18 2h5l-5 16h-5z' />
            </svg>
          ) : <img src={logo} alt='' />}
          <span>{status?.system_name || getSystemName()}</span>
        </Link>
        <nav id='navigation' className={open ? 'is-open' : ''}>
          {links.map(([name, to, icon]) => (
            <NavLink key={name} to={to} onClick={() => setOpen(false)}
              className={({ isActive }) => isActive || (to === '/' && pathname === '/dashboard') ? 'active' : ''}>
              <Icon name={icon} />{t(`header.${name}`)}
            </NavLink>
          ))}
        </nav>
        <div className='header-actions'>
          <Dropdown
            className='language'
            aria-label={t('header.language')}
            trigger={<span><Icon name='globe' />{i18n.resolvedLanguage === 'zh' ? '中文' : 'EN'}</span>}
            options={languages}
            value={i18n.resolvedLanguage}
            onOpen={() => setOpen(false)}
            onChange={(_, { value }) => i18n.changeLanguage(value)}
          />
          {isAuthenticated ? (
            <button className='access logout' onClick={() => { setOpen(false); handleLogout(); }}>
              <Icon name='sign out' />{t('header.logout')}
            </button>
          ) : (
            <Link className='access' to='/login' onClick={() => setOpen(false)}>
              <Icon name='sign in' />{t('header.login')}
            </Link>
          )}
          <button className='nav-toggle' aria-controls='navigation' aria-expanded={open}
            aria-label={t('header.menu')} onClick={() => setOpen(!open)}>
            <Icon name={open ? 'close' : 'sidebar'} />
          </button>
        </div>
      </div>
    </header>
  );
};

export default Header;
