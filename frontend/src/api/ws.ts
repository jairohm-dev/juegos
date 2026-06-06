import { useAuthStore } from '@/state/auth';
import { tryRefresh } from '@/api/client';

export type WSEventType =
  | 'player_joined'
  | 'player_left'
  | 'player_disconnected'
  | 'player_reconnected'
  | 'approval_pending'
  | 'approved'
  | 'rejected'
  | 'round_started'
  | 'role_assigned'
  | 'turn_changed'
  | 'clue_submitted'
  | 'typing'
  | 'voting_started'
  | 'vote_cast'
  | 'voting_countdown_started'
  | 'voting_countdown_cancelled'
  | 'extension_poll_started'
  | 'extension_poll_vote'
  | 'extension_poll_resolved'
  | 'tutti_round_started'
  | 'tutti_answer_updated'
  | 'tutti_stop'
  | 'tutti_vote_updated'
  | 'tutti_round_finished'
  | 'tutti_game_finished'
  | 'tutti_room_updated'
  | 'tutti_player_joined'
  | 'tutti_player_left'
  | 'tutti_player_disconnected'
  | 'tutti_player_reconnected'
  | 'tutti_admin_changed'
  | 'tutti_room_cancelled'
  | 'tutti_approval_pending'
  | 'tutti_approved'
  | 'tutti_rejected'
  | 'lobby_tutti_room_added'
  | 'lobby_tutti_room_updated'
  | 'lobby_tutti_room_removed'
  | 'round_finished'
  | 'admin_changed'
  | 'room_cancelled'
  | 'room_updated'
  | 'voting_requested'
  | 'voting_request_vote'
  | 'voting_request_cancelled'
  | 'user_updated'
  | 'lobby_room_added'
  | 'lobby_room_updated'
  | 'lobby_room_removed'
  | 'error'
  | 'ping' | 'pong';

export interface WSEvent {
  type: WSEventType;
  room_id: string;
  from?: string;
  to?: string;
  payload?: any;
  ts: string;
}

export type WSListener = (e: WSEvent) => void;

export class RoomSocket {
  private ws: WebSocket | null = null;
  private listeners = new Set<WSListener>();
  private retry = 0;
  private closed = false;
  private connectedOnce = false;
  private openedAt = 0;

  constructor(private roomId: string) {}

  async connect(): Promise<void> {
    if (this.closed) return;
    const token = useAuthStore.getState().accessToken;
    if (!token) {
      console.warn('[WS] no token — intentando refrescar');
      const ok = await tryRefresh();
      if (!ok) return;
      return this.connect();
    }
    const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
    const url = `${scheme}://${location.host}/api/v1/ws/rooms/${this.roomId}?access_token=${encodeURIComponent(token)}`;

    this.ws = new WebSocket(url);
    this.openedAt = 0;
    this.ws.onmessage = (ev) => {
      try {
        const data = JSON.parse(ev.data) as WSEvent;
        this.listeners.forEach((l) => l(data));
      } catch (err) {
        console.error('[WS] bad message', err);
      }
    };
    this.ws.onclose = async (ev) => {
      if (this.closed) return;
      // Heurística: si nunca abrió o cerró en menos de 2s sin haber abierto antes,
      // probablemente el upgrade falló (401, 403). Intentamos refrescar el token
      // ANTES de reintentar para no spamear con un token muerto.
      const lifetime = this.openedAt ? Date.now() - this.openedAt : 0;
      const looksLikeUpgradeFail = !this.openedAt || lifetime < 2000;
      console.warn('[WS] close', { code: ev.code, reason: ev.reason, lifetime, looksLikeUpgradeFail });
      if (looksLikeUpgradeFail && !this.connectedOnce) {
        const refreshed = await tryRefresh();
        if (!refreshed) {
          // sin refresh válido: dejamos de reintentar — sesión perdida
          this.closed = true;
          return;
        }
      }
      this.retry++;
      const delay = Math.min(8000, 500 * 2 ** this.retry);
      setTimeout(() => this.connect(), delay);
    };
    this.ws.onerror = (err) => console.warn('[WS] error', err);
    this.ws.onopen = () => {
      this.retry = 0;
      this.connectedOnce = true;
      this.openedAt = Date.now();
    };
  }

  on(l: WSListener)  { this.listeners.add(l); return () => this.listeners.delete(l); }
  close()            { this.closed = true; this.ws?.close(); this.listeners.clear(); }
}

/**
 * LobbySocket — canal en tiempo real con eventos `lobby_room_*` para mantener
 * actualizada la lista de salas públicas de la HomePage sin polling.
 *
 * Se conecta a /api/v1/ws/lobby. Hereda el mismo patrón de reconexión con
 * backoff exponencial que RoomSocket.
 */
export class LobbySocket {
  private ws: WebSocket | null = null;
  private listeners = new Set<WSListener>();
  private retry = 0;
  private closed = false;
  private connectedOnce = false;
  private openedAt = 0;

  async connect(): Promise<void> {
    if (this.closed) return;
    const token = useAuthStore.getState().accessToken;
    if (!token) {
      const ok = await tryRefresh();
      if (!ok) return;
      return this.connect();
    }
    const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
    const url = `${scheme}://${location.host}/api/v1/ws/lobby?access_token=${encodeURIComponent(token)}`;
    this.ws = new WebSocket(url);
    this.openedAt = 0;
    this.ws.onmessage = (ev) => {
      try {
        const data = JSON.parse(ev.data) as WSEvent;
        this.listeners.forEach((l) => l(data));
      } catch (err) {
        console.error('[lobby WS] bad message', err);
      }
    };
    this.ws.onclose = async (ev) => {
      if (this.closed) return;
      const lifetime = this.openedAt ? Date.now() - this.openedAt : 0;
      const looksLikeUpgradeFail = !this.openedAt || lifetime < 2000;
      console.warn('[lobby WS] close', { code: ev.code, reason: ev.reason, lifetime, looksLikeUpgradeFail });
      if (looksLikeUpgradeFail && !this.connectedOnce) {
        const refreshed = await tryRefresh();
        if (!refreshed) {
          this.closed = true;
          return;
        }
      }
      this.retry++;
      const delay = Math.min(8000, 500 * 2 ** this.retry);
      setTimeout(() => this.connect(), delay);
    };
    this.ws.onerror = (err) => console.warn('[lobby WS] error', err);
    this.ws.onopen  = () => {
      this.retry = 0;
      this.connectedOnce = true;
      this.openedAt = Date.now();
    };
  }

  on(l: WSListener) { this.listeners.add(l); return () => this.listeners.delete(l); }
  close() { this.closed = true; this.ws?.close(); this.listeners.clear(); }
}
