import React, { useContext, useState } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Button, Card, Form, Icon, Message } from 'semantic-ui-react';
import { API } from '../../helpers';
import { AuthContext } from '../../context/Auth';

const Login = () => {
  const { t } = useTranslation();
  const { login } = useContext(AuthContext);
  const navigate = useNavigate();
  const location = useLocation();

  const [token, setToken] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const from = location.state?.from?.pathname || '/';

  const handleSubmit = async () => {
    if (!token.trim()) {
      setError(t('auth.login.required'));
      return;
    }
    setLoading(true);
    setError('');
    try {
      const res = await API.post('/api/auth/verify', { token: token.trim() });
      const { success, message } = res.data;
      if (success) {
        login(token.trim());
        navigate(from, { replace: true });
      } else {
        setError(message || t('auth.login.invalid'));
      }
    } catch (err) {
      setError(t('auth.login.failed'));
    }
    setLoading(false);
  };

  return (
    <div className='login-page'>
      <Card fluid className='login-panel'>
        <Card.Content>
          <Icon name='lock' size='large' />
          <h1>{t('auth.login.title')}</h1>
          <p>{t('auth.login.hint')}</p>

          {error && (
            <Message negative size='small'>
              {error}
            </Message>
          )}

          <Form onSubmit={handleSubmit}>
            <Form.Input
                label={{ children: 'API Token', htmlFor: 'api-token' }}
                id='api-token'
                type='password'
                placeholder='sk-xxxxxxxxxxxxxxxx'
                value={token}
                onChange={(e, { value }) => setToken(value)}
                icon='key'
                iconPosition='left'
                autoFocus
              />
            <Button fluid primary type='submit' loading={loading}>
              {t('auth.login.button')} <Icon name='arrow right' />
            </Button>
          </Form>
        </Card.Content>
      </Card>
    </div>
  );
};

export default Login;
