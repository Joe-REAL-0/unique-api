import React from 'react';

export const AuthContext = React.createContext({
  isAuthenticated: false,
  token: null,
  login: () => {},
  logout: () => {},
});

const AUTH_TOKEN_KEY = 'auth_token';

export function getStoredToken() {
  return localStorage.getItem(AUTH_TOKEN_KEY);
}

export function setStoredToken(token) {
  if (token) {
    localStorage.setItem(AUTH_TOKEN_KEY, token);
  } else {
    localStorage.removeItem(AUTH_TOKEN_KEY);
  }
}

export const AuthProvider = ({ children }) => {
  const [isAuthenticated, setIsAuthenticated] = React.useState(
    () => !!getStoredToken()
  );

  const login = (token) => {
    setStoredToken(token);
    setIsAuthenticated(true);
  };

  const logout = () => {
    setStoredToken(null);
    setIsAuthenticated(false);
  };

  return (
    <AuthContext.Provider
      value={{
        isAuthenticated,
        token: getStoredToken(),
        login,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
};
