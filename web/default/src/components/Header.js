import React, { useContext, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  Container,
  Dropdown,
  Icon,
  Menu,
  Segment,
} from 'semantic-ui-react';
import { AuthContext } from '../context/Auth';
import {
  getLogo,
  getSystemName,
  isMobile,
} from '../helpers';
import '../index.css';

let publicButtons = [
  {
    name: 'header.dashboard',
    to: '/',
    icon: 'chart bar',
  },
  {
    name: 'header.about',
    to: '/about',
    icon: 'info circle',
  },
];

let adminButtons = [
  {
    name: 'header.channel',
    to: '/channel',
    icon: 'sitemap',
  },
  {
    name: 'header.log',
    to: '/log',
    icon: 'book',
  },
  {
    name: 'header.setting',
    to: '/setting',
    icon: 'setting',
  },
];

const Header = () => {
  const { t, i18n } = useTranslation();
  const { isAuthenticated, logout } = useContext(AuthContext);
  let navigate = useNavigate();

  const [showSidebar, setShowSidebar] = useState(false);
  const systemName = getSystemName();
  const logo = getLogo();

  const toggleSidebar = () => {
    setShowSidebar(!showSidebar);
  };

  const handleLogout = () => {
    logout();
    navigate('/');
    setShowSidebar(false);
  };

  const allButtons = [...publicButtons, ...(isAuthenticated ? adminButtons : [])];

  const renderButtons = (isMobileView) => {
    return allButtons.map((button) => {
      if (isMobileView) {
        return (
          <Menu.Item
            key={button.name}
            onClick={() => {
              navigate(button.to);
              setShowSidebar(false);
            }}
            style={{ fontSize: '15px' }}
          >
            {t(button.name)}
          </Menu.Item>
        );
      }
      return (
        <Menu.Item
          key={button.name}
          as={Link}
          to={button.to}
          style={{
            fontSize: '14px',
            fontWeight: '500',
            color: '#64748b',
            letterSpacing: '0.01em',
          }}
        >
          <Icon name={button.icon} style={{ marginRight: '6px' }} />
          {t(button.name)}
        </Menu.Item>
      );
    });
  };

  const languageOptions = [
    { key: 'zh', text: '中文', value: 'zh' },
    { key: 'en', text: 'English', value: 'en' },
  ];

  const changeLanguage = (language) => {
    i18n.changeLanguage(language);
  };

  if (isMobile()) {
    return (
      <>
        <Menu
          borderless
          size='large'
          style={
            showSidebar
              ? {
                  borderBottom: 'none',
                  marginBottom: '0',
                  borderTop: 'none',
                  height: '51px',
                  boxShadow: '0 1px 3px rgba(0,0,0,0.06)',
                }
              : {
                  borderTop: 'none',
                  height: '52px',
                  boxShadow: '0 1px 3px rgba(0,0,0,0.06)',
                }
          }
        >
          <Container
            style={{
              width: '100%',
              maxWidth: isMobile() ? '100%' : '1200px',
              padding: isMobile() ? '0 10px' : '0 20px',
            }}
          >
            <Menu.Item as={Link} to='/'>
              <img src={logo} alt='logo' style={{ marginRight: '0.75em', height: '28px' }} />
              <div style={{ fontSize: '18px', fontWeight: '600', color: '#1e293b' }}>
                {systemName}
              </div>
            </Menu.Item>
            <Menu.Menu position='right'>
              <Menu.Item onClick={toggleSidebar}>
                <Icon name={showSidebar ? 'close' : 'sidebar'} />
              </Menu.Item>
            </Menu.Menu>
          </Container>
        </Menu>
        {showSidebar ? (
          <Segment style={{ marginTop: 0, borderTop: '0' }}>
            <Menu secondary vertical style={{ width: '100%', margin: 0 }}>
              {renderButtons(true)}
              {isAuthenticated && (
                <Menu.Item onClick={handleLogout} style={{ fontSize: '15px', color: '#ef4444' }}>
                  {t('header.logout') || '登出'}
                </Menu.Item>
              )}
              <Menu.Item>
                <Dropdown
                  selection
                  trigger={
                    <Icon
                      name='language'
                      style={{ margin: 0, fontSize: '18px' }}
                    />
                  }
                  options={languageOptions}
                  value={i18n.language}
                  onChange={(_, { value }) => changeLanguage(value)}
                />
              </Menu.Item>
            </Menu>
          </Segment>
        ) : (
          <></>
        )}
      </>
    );
  }

  return (
    <Menu
      borderless
      fixed='top'
      style={{
        borderTop: 'none',
        borderBottom: 'none',
        boxShadow: '0 1px 3px 0 rgba(0,0,0,0.06), 0 1px 2px -1px rgba(0,0,0,0.06)',
        background: 'rgba(255,255,255,0.95)',
        backdropFilter: 'blur(12px)',
        WebkitBackdropFilter: 'blur(12px)',
        height: '60px',
        zIndex: 1000,
      }}
    >
      <Container
        style={{
          width: '100%',
          maxWidth: isMobile() ? '100%' : '1200px',
          padding: isMobile() ? '0 10px' : '0 20px',
        }}
      >
        <Menu.Item as={Link} to='/' className={'hide-on-mobile'} style={{ padding: '0 8px' }}>
          <img src={logo} alt='logo' style={{ marginRight: '10px', height: '30px' }} />
          <div style={{ fontSize: '17px', fontWeight: '600', color: '#1e293b' }}>
            {systemName}
          </div>
        </Menu.Item>
        {renderButtons(false)}
        <Menu.Menu position='right'>
          {isAuthenticated ? (
            <Menu.Item onClick={handleLogout} style={{ fontSize: '13px', fontWeight: '500', color: '#ef4444' }}>
              <Icon name='sign out' style={{ marginRight: '4px' }} />
              {t('header.logout') || '登出'}
            </Menu.Item>
          ) : (
            <Menu.Item as={Link} to='/login' style={{ fontSize: '13px', fontWeight: '500', color: '#6366f1' }}>
              <Icon name='lock' style={{ marginRight: '4px' }} />
              {t('header.login') || '登录'}
            </Menu.Item>
          )}
          <Dropdown
            item
            trigger={
              <Icon name='language' style={{ margin: 0, fontSize: '18px' }} />
            }
            options={languageOptions}
            value={i18n.language}
            onChange={(_, { value }) => changeLanguage(value)}
            style={{
              fontSize: '14px',
              fontWeight: '400',
              color: '#94a3b8',
              padding: '0 10px',
            }}
          />
        </Menu.Menu>
      </Container>
    </Menu>
  );
};

export default Header;
