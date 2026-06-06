import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { tuttiApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { LobbySocket } from '@/api/ws';
import { GameHomeShell, type GameRoomCardData } from '@/components/GameHomeShell';
import type { TuttiRoomResponse } from '@/api/types';

/**
 * TuttiHomePage — wrapper sobre GameHomeShell con la config del juego Tutti
 * Frutti. Toda la UI viene del shell — acá sólo:
 *   - fetcheo salas + suscribo lobby socket (`lobby_tutti_*`)
 *   - normalizo TuttiRoomResponse → GameRoomCardData
 *   - paso un `onEnter` que sabe llamar tuttiApi.join (con PIN opcional)
 */
const TUTTI_ACCENT = '#ffb020';

export function TuttiHomePage() {
  const user = useAuthStore((s) => s.user);
  const nav = useNavigate();
  const [rooms, setRooms] = useState<TuttiRoomResponse[]>([]);

  useEffect(() => {
    let cancelled = false;
    tuttiApi.listPublic()
      .then((list) => { if (!cancelled) setRooms(list); })
      .catch(() => {});

    const sock = new LobbySocket();
    sock.connect();
    const off = sock.on((e) => {
      if (e.type === 'lobby_tutti_room_added') {
        const r = e.payload as TuttiRoomResponse;
        setRooms((prev) => prev.some((x) => x.id === r.id) ? prev : [r, ...prev]);
      } else if (e.type === 'lobby_tutti_room_updated') {
        const r = e.payload as TuttiRoomResponse;
        // Si la sala no estaba en prev (recién pasó de privada a pública, p.e.)
        // la AGREGAMOS — de lo contrario nadie la vería en vivo.
        setRooms((prev) => prev.some((x) => x.id === r.id)
          ? prev.map((x) => x.id === r.id ? r : x)
          : [r, ...prev]);
      } else if (e.type === 'lobby_tutti_room_removed') {
        const id = e.payload?.id as string;
        setRooms((prev) => prev.filter((x) => x.id !== id));
      }
    });

    return () => { cancelled = true; off(); sock.close(); };
  }, []);

  const refresh = async () => {
    try { setRooms(await tuttiApi.listPublic()); } catch {}
  };

  // Normalizo TuttiRoomResponse → GameRoomCardData
  const cards: GameRoomCardData[] = rooms.map((r) => ({
    id: r.id,
    code: r.code,
    name: r.name,
    visibility: r.visibility,
    private_mode: r.private_mode ?? null,
    isLive: r.status !== 'lobby',
    pills: [
      { icon: 'users', text: `${r.members_count}/${r.max_players}` },
      { icon: 'bulb',  text: `${r.total_rounds} ronda${r.total_rounds === 1 ? '' : 's'}` },
    ],
  }));

  if (!user) return null;

  return (
    <GameHomeShell
      gameName="Tutti Frutti"
      accent={TUTTI_ACCENT}
      catalogHref="/"
      createHref="/games/tutti-frutti/rooms/new"
      joinHref="/join"
      user={user}
      rooms={cards}
      createSub="Categorías, modo de letra y rondas"
      joinSub="Si alguien te compartió un enlace"
      onRefresh={refresh}
      onEnter={async (r, opts) => {
        // PIN viene cuando el modal de PIN llama de vuelta — si falla, tira para
        // que el modal lo muestre como "PIN incorrecto".
        await tuttiApi.join(r.code, opts.pin);
        nav(`/games/tutti-frutti/rooms/${r.id}`);
      }}
    />
  );
}
