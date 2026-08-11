import { createContext, useContext, useState, type ReactNode } from 'react';
import { clearToken, getToken, getUsername, setToken } from '../api/client';

// ============================================================
// 认证状态管理 — 使用 React Context (轻量级, 不引入 zustand)
// ============================================================

interface AuthState {
  token: string | null;
  username: string | null;
  isAuthenticated: boolean;
  login: (token: string, username: string) => void;
  logout: () => void;
}

const AuthContext = createContext<AuthState>({
  token: null,
  username: null,
  isAuthenticated: false,
  login: () => {},
  logout: () => {},
});

/** 认证 Provider — 包裹整个应用 */
export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setTok] = useState<string | null>(getToken());
  const [username, setUn] = useState<string | null>(getUsername());

  const login = (newToken: string, name: string) => {
    setToken(newToken, name);
    setTok(newToken);
    setUn(name);
  };

  const logout = () => {
    clearToken();
    setTok(null);
    setUn(null);
  };

  return (
    <AuthContext.Provider
      value={{
        token,
        username,
        isAuthenticated: !!token,
        login,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

/** useAuth Hook — 消费认证状态 */
export function useAuth(): AuthState {
  return useContext(AuthContext);
}
