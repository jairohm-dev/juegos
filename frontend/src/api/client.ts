import { useAuthStore } from '@/state/auth';
import type { ApiError } from './types';

const BASE = '/api/v1';

export class ApiException extends Error {
  code: string;
  status: number;
  fields?: Record<string, string>;
  redirect?: string;
  constructor(msg: string, code: string, status: number, extras?: Partial<ApiError>) {
    super(msg);
    this.code = code;
    this.status = status;
    this.fields = extras?.fields;
    this.redirect = extras?.redirect;
  }
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  auth?: boolean;        // adjunta Authorization si hay token (default: true)
  noRefresh?: boolean;   // no intentar refresh automático
  headers?: Record<string, string>;
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, auth = true, noRefresh = false, headers = {} } = opts;
  const finalHeaders: Record<string, string> = {
    'Content-Type': 'application/json',
    ...headers,
  };
  if (auth) {
    const token = useAuthStore.getState().accessToken;
    if (token) finalHeaders.Authorization = `Bearer ${token}`;
  }
  const res = await fetch(`${BASE}${path}`, {
    method,
    headers: finalHeaders,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  if (res.status === 204) return undefined as T;

  // Auto-refresh en 401 (excepto en login/register/refresh)
  if (res.status === 401 && auth && !noRefresh) {
    const ok = await tryRefresh();
    if (ok) return request<T>(path, { ...opts, noRefresh: true });
  }

  const isJSON = (res.headers.get('content-type') || '').includes('application/json');
  const payload = isJSON ? await res.json() : null;

  if (!res.ok) {
    const err = (payload as ApiError) || { code: 'unknown', message: res.statusText };
    throw new ApiException(err.message || 'request failed', err.code || 'unknown', res.status, err);
  }
  return payload as T;
}

let refreshInFlight: Promise<boolean> | null = null;
/**
 * Intenta renovar el access_token usando el refresh_token persistido.
 * Devuelve true si después de la llamada hay un access_token nuevo en el store.
 * Se usa tanto desde el cliente HTTP (auto-refresh ante 401) como desde la WS
 * (reconectarse con token fresco cuando el upgrade devolvió 401).
 */
export async function tryRefresh(): Promise<boolean> {
  if (refreshInFlight) return refreshInFlight;
  const rt = useAuthStore.getState().refreshToken;
  if (!rt) return false;
  refreshInFlight = (async () => {
    try {
      const res = await fetch(`${BASE}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: rt }),
      });
      if (!res.ok) {
        useAuthStore.getState().clear();
        return false;
      }
      const tokens = await res.json();
      useAuthStore.getState().setTokens(tokens);
      return true;
    } finally {
      refreshInFlight = null;
    }
  })();
  return refreshInFlight;
}

export const api = {
  get:    <T>(p: string, o?: RequestOptions) => request<T>(p, { ...o, method: 'GET' }),
  post:   <T>(p: string, body?: unknown, o?: RequestOptions) => request<T>(p, { ...o, method: 'POST', body }),
  patch:  <T>(p: string, body?: unknown, o?: RequestOptions) => request<T>(p, { ...o, method: 'PATCH', body }),
  delete: <T>(p: string, o?: RequestOptions) => request<T>(p, { ...o, method: 'DELETE' }),
};
