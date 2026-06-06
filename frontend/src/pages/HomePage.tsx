import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { roomsApi, auth as authApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { LobbySocket } from '@/api/ws';
import { GameHomeShell, type GameRoomCardData } from '@/components/GameHomeShell';
import type { RoomResponse } from '@/api/types';

/**
 * HomePage (Impostor) — wrapper sobre GameHomeShell. La UI común vive en el
 * shell; aquí sólo:
 *   - fetcheo + suscribo el lobby socket
 *   - normalizo RoomResponse → GameRoomCardData con los pills del Impostor
 *     (impostores, categoría, apuesta)
 *   - paso `onEnter` que llama a roomsApi.join (con PIN opcional)
 */
export function HomePage() {
  const user = useAuthStore((s) => s.user);
  const clear = useAuthStore((s) => s.clear);
  const refreshTok = useAuthStore((s) => s.refreshToken);
  const nav = useNavigate();
  const [rooms, setRooms] = useState<RoomResponse[]>([]);

  useEffect(() => {
    let cancelled = false;
    roomsApi.listPublic()
      .then((list) => { if (!cancelled) setRooms(list); })
      .catch(() => {});

    const sock = new LobbySocket();
    sock.connect();
    const off = sock.on((e) => {
      if (e.type === 'lobby_room_added') {
        const r = e.payload as RoomResponse;
        setRooms((prev) => prev.some((x) => x.id === r.id) ? prev : [r, ...prev]);
      } else if (e.type === 'lobby_room_updated') {
        const r = e.payload as RoomResponse;
        setRooms((prev) => prev.some((x) => x.id === r.id)
          ? prev.map((x) => x.id === r.id ? r : x)
          : [r, ...prev]);
      } else if (e.type === 'lobby_room_removed') {
        const id = e.payload?.id as string;
        setRooms((prev) => prev.filter((x) => x.id !== id));
      }
    });

    return () => { cancelled = true; off(); sock.close(); };
  }, []);

  const doRefresh = async () => {
    try { setRooms(await roomsApi.listPublic()); } catch {}
  };

  const doLogout = async () => {
    if (refreshTok) await authApi.logout(refreshTok).catch(() => {});
    clear();
    nav('/welcome');
  };

  // RoomResponse → GameRoomCardData con los pills propios del Impostor.
  const cards: GameRoomCardData[] = rooms.map((r) => {
    const count = r.members_count ?? r.members?.length ?? 0;
    const catLabel = r.category_names && r.category_names.length > 0
      ? (r.category_names.length === 1
          ? r.category_names[0]
          : `${r.category_names[0]} +${r.category_names.length - 1}`)
      : null;
    const pills: GameRoomCardData['pills'] = [
      { icon: 'users', text: `${count}/${r.max_players}` },
      { icon: 'eye', text: `${r.impostors_count} impostor${r.impostors_count > 1 ? 'es' : ''}` },
    ];
    if (catLabel) {
      pills.push({ icon: 'bulb', text: catLabel, tone: 'cat', title: r.category_names?.join(', ') });
    }
    if (r.is_betting) {
      pills.push({ icon: 'crown', text: `${r.bet_amount} ${r.bet_currency}`, tone: 'bet' });
    }
    return {
      id: r.id,
      code: r.code,
      name: r.name,
      visibility: r.visibility,
      private_mode: r.private_mode ?? null,
      isLive: r.status !== 'lobby',
      owner: r.owner_name ? {
        id: r.owner_id,
        name: r.owner_name,
        avatar_char: r.owner_avatar_char || 'blob',
        avatar_color: r.owner_avatar_color || '#a78bfa',
        avatar_bg: r.owner_avatar_bg || '#1d1b2e',
      } : undefined,
      pills,
    };
  });

  if (!user) return null;

  return (
    <GameHomeShell
      gameName="Impostor"
      accent="var(--accent)"
      catalogHref="/"
      createHref="/games/impostor/rooms/new"
      joinHref="/join"
      user={user}
      rooms={cards}
      showBalance
      createSub="Configura categorías, impostores y reglas"
      joinSub="Entra con un código de invitación"
      onRefresh={doRefresh}
      onLogout={doLogout}
      onEnter={async (r, opts) => {
        // PIN viene desde el modal cuando es privada modo pin. Para públicas y
        // privadas modo approval, opts.pin es undefined.
        try {
          const res = await roomsApi.join({ code: r.code, pin: opts.pin });
          if (res.pending) {
            nav(`/r/${r.code}`);
            return;
          }
          nav(`/rooms/${res.room.id}`);
        } catch (e) {
          // Si el modal nos invocó (opts.pin), dejamos que la excepción burbujee
          // para que se muestre "PIN incorrecto". Si fue click directo (sin pin),
          // mandamos a JoinPage para que vea el motivo.
          if (opts.pin) throw e;
          nav(`/r/${r.code}`);
        }
      }}
    />
  );
}
