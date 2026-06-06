// Tipos espejo de los DTOs del backend (backend/internal/infrastructure/http/dto)

export interface UserResponse {
  id: string;
  name: string;
  email: string;
  birth_date: string;
  country_code: string;
  currency_code: string;
  avatar_url: string;
  avatar_char: string;
  avatar_bg: string;
  avatar_color: string;
  lang_code: string;
  balance: number;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface TokenResponse {
  access_token: string;
  refresh_token: string;
  access_expires_at: string;
  refresh_expires_at: string;
}

export interface CategoryResponse {
  id: string;
  slug: string;
  name: string;
  description: string;
  image_url: string;
  subcategories?: SubcategoryResponse[];
}

export interface SubcategoryResponse {
  id: string;
  slug: string;
  name: string;
  description: string;
  image_url: string;
}

export interface HintConfigDTO {
  show_category: boolean;
  show_first_letter: boolean;
  show_letter_count: boolean;
  show_word_hints: boolean;
}

export interface MemberDTO {
  user_id: string;
  name: string;
  avatar_char: string;
  avatar_bg: string;
  avatar_color: string;
  status: string; // 'pending' | 'approved' | 'playing' | 'spectator' | 'kicked' | 'left'
  joined_at: string;
  approved_at?: string;
}

export interface RoomResponse {
  id: string;
  code: string;
  owner_id: string;
  // Owner: datos denormalizados (nombre + avatar) para mostrar "creado por X"
  // sin tener que cruzar referencias.
  owner_name?: string;
  owner_avatar_char?: string;
  owner_avatar_bg?: string;
  owner_avatar_color?: string;
  name: string;
  status: string;
  max_players: number;
  impostors_count: number;
  discussion_rounds: number;
  hint: HintConfigDTO;
  visibility: 'public' | 'private';
  private_mode?: 'approval' | 'pin';
  is_betting: boolean;
  bet_amount: number;
  bet_currency: string;
  invite_link: string;
  join_url: string;
  category_ids: string[];
  // Nombres de categorías resueltos en backend ("Todas" si la sala las usa todas).
  category_names?: string[];
  // Conteo de miembros presentes (approved/playing/spectator) en vivo.
  members_count?: number;
  members?: MemberDTO[];
  created_at: string;
  updated_at?: string;
}

export interface UpdateRoomRequest {
  name?: string;
  max_players?: number;
  impostors_count?: number;
  discussion_rounds?: number;
  hint_show_category?: boolean;
  hint_show_first_letter?: boolean;
  hint_show_letter_count?: boolean;
  hint_show_word_hints?: boolean;
  visibility?: 'public' | 'private';
  private_mode?: 'approval' | 'pin';
  pin?: string;
  is_betting?: boolean;
  bet_amount?: number;
  bet_currency?: string;
  category_ids?: string[];
}

export interface CreateRoomRequest {
  name: string;
  max_players: number;
  impostors_count: number;
  discussion_rounds?: number;
  hint_show_category: boolean;
  hint_show_first_letter: boolean;
  hint_show_letter_count: boolean;
  hint_show_word_hints: boolean;
  visibility?: 'public' | 'private';
  private_mode?: 'approval' | 'pin';
  pin?: string;
  is_betting: boolean;
  bet_amount?: number;
  bet_currency?: string;
  category_ids: string[];
}

export interface RegisterRequest {
  name: string;
  email: string;
  password: string;
  birth_date: string;
  country_code: string;
  currency_code: string;
  avatar_url?: string;
  avatar_char?: string;
  avatar_bg?: string;
  avatar_color?: string;
  lang_code?: string;
}

export interface LoginRequest {
  email: string;
  password: string;
  platform: 'web' | 'ios' | 'android' | 'desktop' | 'other';
  device_name?: string;
  fingerprint?: string;
}

export interface ApiError {
  code: string;
  message: string;
  fields?: Record<string, string>;
  redirect?: string;
}

export interface RoundHistoryImpostor {
  user_id: string;
  name: string;
  avatar_char: string;
  avatar_bg: string;
  avatar_color: string;
}

export interface RoundHistoryEntry {
  round_id: string;
  round_number: number;
  finished_at: string;
  impostors_won: boolean;
  word: string;
  category_name: string;
  impostors: RoundHistoryImpostor[];
}

export interface RoomHistoryResponse {
  rounds: RoundHistoryEntry[];
  total_rounds: number;
  impostor_wins: number;
  crew_wins: number;
}

// ============ STATS DEL USUARIO ============

export type ImpostorLevel = 'novato' | 'aprendiz' | 'intermedio' | 'experto' | 'leyenda';

export interface ImpostorStats {
  rounds_played: number;
  times_impostor: number;
  impostor_wins: number;
  crew_wins: number;
  total_wins: number;
  win_rate: number;   // 0-1
  liar_rate: number;  // win-rate como impostor (0-1)
  level: ImpostorLevel;
  first_played_at?: string;
  last_played_at?: string;
}

export interface UserStatsResponse {
  /** Mapa por id-de-juego. Cada juego define su propia shape de stats. */
  games: {
    impostor?: ImpostorStats;
    // 'tutti-frutti'?: TuttiStats; ...
  };
}

// ============ TUTTI FRUTTI ============

export type TuttiStatus = 'lobby' | 'playing' | 'voting' | 'results' | 'finished' | 'cancelled';
export type TuttiLetterMode = 'random' | 'manual';
export type TuttiMemberStatus = 'approved' | 'playing' | 'left' | 'kicked' | 'spectator' | 'pending' | 'rejected';
export type TuttiPrivateMode = 'pin' | 'approval';

export interface TuttiMember {
  user_id: string;
  name: string;
  avatar_char: string;
  avatar_bg: string;
  avatar_color: string;
  status: TuttiMemberStatus;
  score: number;
}

export interface TuttiRoomResponse {
  id: string;
  code: string;
  owner_id: string;
  owner_name?: string;
  owner_avatar_char?: string;
  owner_avatar_bg?: string;
  owner_avatar_color?: string;
  name: string;
  status: TuttiStatus;
  max_players: number;
  total_rounds: number;
  current_round: number;
  letter_mode: TuttiLetterMode;
  current_letter?: string;
  categories: string[];
  visibility: 'public' | 'private';
  private_mode?: TuttiPrivateMode;
  invite_link: string;
  join_url: string;
  members?: TuttiMember[];
  members_count: number;
  created_at: string;
}

export interface TuttiAnswer {
  id: string;
  user_id: string;
  category: string;
  text: string;
  points: number;
}

export interface TuttiVote {
  answer_id: string;
  voter_id: string;
  approved: boolean;
}

export interface ChatMessage {
  id: string;
  user_id: string;
  name: string;
  avatar_char: string;
  avatar_bg: string;
  avatar_color: string;
  discussion_round: number;
  content: string;
  created_at: string;
}
