import React, { useContext, useState } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { Button, Card, Form, Icon, Message } from 'semantic-ui-react';
import { API } from '../../helpers';
import { AuthContext } from '../../context/Auth';

const Login = () => {
  const { login } = useContext(AuthContext);
  const navigate = useNavigate();
  const location = useLocation();

  const [token, setToken] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const from = location.state?.from?.pathname || '/';

  const handleSubmit = async () => {
    if (!token.trim()) {
      setError('请输入 Token');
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
        setError(message || 'Token 无效');
      }
    } catch (err) {
      setError('验证失败，请检查网络连接');
    }
    setLoading(false);
  };

  const handleKeyDown = (e) => {
    if (e.key === 'Enter') {
      handleSubmit();
    }
  };

  return (
    <div
      style={{
        display: 'flex',
        justifyContent: 'center',
        alignItems: 'center',
        minHeight: '70vh',
        padding: '24px',
      }}
    >
      <Card
        fluid
        style={{
          maxWidth: '440px',
          borderRadius: '16px',
          border: '1px solid #e2e8f0',
          boxShadow: '0 4px 24px rgba(0,0,0,0.06)',
        }}
      >
        <Card.Content style={{ padding: '36px 32px' }}>
          <div style={{ textAlign: 'center', marginBottom: '28px' }}>
            <div
              style={{
                width: '56px',
                height: '56px',
                borderRadius: '14px',
                backgroundColor: 'rgba(99,102,241,0.1)',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                margin: '0 auto 16px',
              }}
            >
              <Icon
                name='lock'
                size='large'
                style={{ color: '#6366f1', fontSize: '24px' }}
              />
            </div>
            <h2
              style={{
                margin: '0 0 4px',
                fontSize: '1.4em',
                fontWeight: 700,
                color: '#1e293b',
              }}
            >
              管理员认证
            </h2>
            <p style={{ color: '#64748b', fontSize: '0.9em', margin: 0 }}>
              请输入 API Token 以访问管理功能
            </p>
          </div>

          {error && (
            <Message negative size='small'>
              {error}
            </Message>
          )}

          <Form onSubmit={handleSubmit}>
            <Form.Field>
              <label style={{ fontWeight: 500, color: '#475569', marginBottom: '6px' }}>
                API Token
              </label>
              <Form.Input
                type='password'
                placeholder='sk-xxxxxxxxxxxxxxxx'
                value={token}
                onChange={(e, { value }) => setToken(value)}
                onKeyDown={handleKeyDown}
                icon='key'
                iconPosition='left'
                style={{ borderRadius: '8px' }}
                autoFocus
              />
            </Form.Field>
            <Button
              fluid
              loading={loading}
              onClick={handleSubmit}
              style={{
                backgroundColor: '#6366f1',
                color: 'white',
                borderRadius: '8px',
                fontWeight: 600,
                fontSize: '15px',
                padding: '12px 0',
                marginTop: '8px',
              }}
            >
              验证并登录
            </Button>
          </Form>
        </Card.Content>
      </Card>
    </div>
  );
};

export default Login;
