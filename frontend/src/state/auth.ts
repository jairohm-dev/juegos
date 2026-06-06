import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { TokenResponse, UserResponse } from '@/api/types';

interface AuthState {
  accessToken: string | null;
  refreshToken: string | null;
  accessExpiresAt: string | null;
  refreshExpiresAt: string | null;
  user: UserResponse | null;
  setTokens: (t: TokenResponse) => void;
  setUser: (u: UserResponse | null) => void;
  clear: () => void;
  isAuthenticated: () => boolean;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      accessToken: null,
      refreshToken: null,
      accessExpiresAt: null,
      refreshExpiresAt: null,
      user: null,
      setTokens: (t) => set({
        accessToken: t.access_token,
        refreshToken: t.refresh_token,
        accessExpiresAt: t.access_expires_at,
        refreshExpiresAt: t.refresh_expires_at,
      }),
      setUser: (user) => set({ user }),
      clear: () => set({
        accessToken: null,
        refreshToken: null,
        accessExpiresAt: null,
        refreshExpiresAt: null,
        user: null,
      }),
      isAuthenticated: () => {
        const s = get();
        // El refresh token es la verdad: si está vigente, podemos refrescar el
        // access cuando haga falta (lo hace el cliente HTTP automáticamente
        // ante un 401). Antes esto miraba accessExpiresAt → al recargar la
        // página tras 15 min, la sesión se "perdía" aunque el refresh siguiera
        // vivo durante 30 días.
        if (!s.refreshToken) return false;
        if (s.refreshExpiresAt &&
            new Date(s.refreshExpiresAt).getTime() <= Date.now()) {
          return false;
        }
        return true;
      },
    }),
    { name: 'impostor-auth' },
  ),
);
