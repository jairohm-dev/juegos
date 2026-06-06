import { api } from './client';
import type {
  CategoryResponse, CreateRoomRequest, LoginRequest, RegisterRequest,
  RoomResponse, RoomHistoryResponse, TokenResponse, UpdateRoomRequest, UserResponse,
  UserStatsResponse, TuttiRoomResponse, TuttiLetterMode,
} from './types';

export const auth = {
  register: (data: RegisterRequest) =>
    api.post<UserResponse>('/auth/register', data, { auth: false }),
  login: (data: LoginRequest) =>
    api.post<TokenResponse>('/auth/login', data, { auth: false }),
  refresh: (refresh_token: string) =>
    api.post<TokenResponse>('/auth/refresh', { refresh_token }, { auth: false }),
  logout: (refresh_token: string) =>
    api.post<void>('/auth/logout', { refresh_token }, { auth: false }),
};

export const me = {
  get:        ()                       => api.get<UserResponse>('/me'),
  update:     (patch: Partial<UserResponse>) => api.patch<UserResponse>('/me', patch),
  devices:    ()                       => api.get<any[]>('/me/devices'),
  revokeDev:  (id: string)             => api.delete<void>(`/me/devices/${id}`),
  stats:      ()                       => api.get<UserStatsResponse>('/me/stats'),
};

export const categoriesApi = {
  list: () => api.get<CategoryResponse[]>('/categories'),
};

export const roomsApi = {
  listPublic: () => api.get<RoomResponse[]>('/rooms'),
  get:        (id: string) => api.get<RoomResponse>(`/rooms/${id}`),
  create:     (data: CreateRoomRequest) => api.post<RoomResponse>('/rooms', data),
  update:     (id: string, data: UpdateRoomRequest) => api.patch<RoomResponse>(`/rooms/${id}`, data),
  join:       (body: { code?: string; token?: string; pin?: string }) =>
    api.post<{ room: RoomResponse; pending: boolean }>('/rooms/join', body),
  approve:    (roomId: string, userId: string, approve: boolean) =>
    api.post<void>(`/rooms/${roomId}/approve`, { user_id: userId, approve }),
  memberAction: (roomId: string, userId: string, action: 'kick' | 'spectator' | 'player') =>
    api.post<void>(`/rooms/${roomId}/members/${userId}/action`, { action }),
  leave: (roomId: string) => api.post<void>(`/rooms/${roomId}/leave`),

  start:       (roomId: string) => api.post<{ round_id: string }>(`/rooms/${roomId}/start`),
  startVoting: (roomId: string, roundId: string) =>
    api.post<void>(`/rooms/${roomId}/rounds/${roundId}/voting`),
  requestVoting: (roomId: string, roundId: string) =>
    api.post<{ direct_open: boolean }>(`/rooms/${roomId}/rounds/${roundId}/request-voting`),
  answerVoting:  (roomId: string, roundId: string, accept: boolean) =>
    api.post<{ accepts: number; rejects: number; total: number; threshold: number; did_start: boolean; did_cancel: boolean }>(
      `/rooms/${roomId}/rounds/${roundId}/request-voting/answer`,
      { accept },
    ),
  // Extension poll: voto del jugador entre "otra ronda" (true) o "ir a votar" (false).
  voteExtension: (roomId: string, roundId: string, extend: boolean) =>
    api.post<void>(`/rooms/${roomId}/rounds/${roundId}/extension`, { extend }),
  vote:        (roomId: string, roundId: string, targetId: string) =>
    api.post<void>(`/rooms/${roomId}/vote`, { round_id: roundId, target_id: targetId }),
  // Desmarcar mi voto. Usado cuando el usuario clickea el candidato que ya
  // tenía elegido. Idempotente.
  unvote:      (roomId: string, roundId: string) =>
    api.delete<void>(`/rooms/${roomId}/vote?round_id=${encodeURIComponent(roundId)}`),
  finish:      (roomId: string, roundId: string) =>
    api.post<any>(`/rooms/${roomId}/rounds/${roundId}/finish`),
  clue:        (roomId: string, roundId: string, content: string) =>
    api.post<void>(`/rooms/${roomId}/rounds/${roundId}/clue`, { content }),
  typing:      (roomId: string, isTyping: boolean) =>
    api.post<void>(`/rooms/${roomId}/typing`, { is_typing: isTyping }),
  messages:    (roomId: string, roundId: string) =>
    api.get<any[]>(`/rooms/${roomId}/rounds/${roundId}/messages`),
  history:     (roomId: string) => api.get<RoomHistoryResponse>(`/rooms/${roomId}/history`),
};

// ============ Tutti Frutti ============

// ============ Dispatcher multi-juego ============
//
// `gamesApi.joinByCode` mira un code en todos los juegos disponibles, hace el
// join al que coincida y devuelve qué juego es. La JoinPage lo usa cuando el
// usuario entra por un invite link `/r/CODE` sin saber a qué juego pertenece.
export const gamesApi = {
  joinByCode: (code: string) =>
    api.post<{
      game: 'impostor' | 'tutti';
      room_id: string;
      room_code: string;
      spectator: boolean;
      pending: boolean;
    }>('/games/join', { code }),
};

export const tuttiApi = {
  listPublic: () => api.get<TuttiRoomResponse[]>('/games/tutti/rooms'),
  get:    (id: string) => api.get<TuttiRoomResponse>(`/games/tutti/rooms/${id}`),
  create: (data: {
    name: string;
    max_players: number;
    total_rounds: number;
    letter_mode: TuttiLetterMode;
    categories: string[];
    visibility?: 'public' | 'private';
    private_mode?: 'pin' | 'approval';
    pin?: string;
  }) => api.post<TuttiRoomResponse>('/games/tutti/rooms', data),
  update: (id: string, patch: {
    name?: string;
    max_players?: number;
    total_rounds?: number;
    letter_mode?: TuttiLetterMode;
    categories?: string[];
    visibility?: 'public' | 'private';
    private_mode?: 'pin' | 'approval';
    pin?: string;
  }) => api.patch<TuttiRoomResponse>(`/games/tutti/rooms/${id}`, patch),
  join:   (code: string, pin?: string) =>
    api.post<{ room: TuttiRoomResponse; spectator: boolean; pending: boolean }>(
      '/games/tutti/rooms/join', { code, pin }),
  approve: (roomId: string, userId: string, approve: boolean) =>
    api.post<void>(`/games/tutti/rooms/${roomId}/approve`, { user_id: userId, approve }),
  start:  (id: string, letter?: string) =>
    api.post<{ round_id: string; letter: string }>(`/games/tutti/rooms/${id}/start`, { letter: letter ?? '' }),
  answer: (id: string, roundId: string, category: string, text: string) =>
    api.post<void>(`/games/tutti/rooms/${id}/answer`, { round_id: roundId, category, text }),
  stop:   (id: string, roundId: string) =>
    api.post<void>(`/games/tutti/rooms/${id}/stop`, { round_id: roundId }),
  vote:   (id: string, answerId: string, approved: boolean) =>
    api.post<void>(`/games/tutti/rooms/${id}/vote`, { answer_id: answerId, approved }),
  finish: (id: string, roundId: string) =>
    api.post<{ game_over: boolean }>(`/games/tutti/rooms/${id}/rounds/${roundId}/finish`),
  reset:  (id: string) => api.post<void>(`/games/tutti/rooms/${id}/reset`),
  leave:  (id: string) => api.post<void>(`/games/tutti/rooms/${id}/leave`),
};
