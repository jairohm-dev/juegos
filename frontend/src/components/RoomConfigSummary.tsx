import { useEffect, useState } from 'react';
import { categoriesApi } from '@/api/endpoints';
import type { CategoryResponse, RoomResponse } from '@/api/types';
import { Icon } from './Avatar';

interface Props {
  room: RoomResponse;
}

/**
 * Resumen compacto, sólo lectura, de la configuración de una sala.
 * Diseñado para no-admins: ven lo importante sin todo el ruido del editor.
 */
export function RoomConfigSummary({ room }: Props) {
  const [cats, setCats] = useState<CategoryResponse[]>([]);
  useEffect(() => { categoriesApi.list().then(setCats).catch(() => {}); }, []);

  const all = cats.length > 0 && cats.every((c) => room.category_ids.includes(c.id));
  const selectedNames = cats
    .filter((c) => room.category_ids.includes(c.id))
    .map((c) => c.name);

  const hints: string[] = [];
  if (room.hint.show_word_hints)    hints.push('Pista de la palabra');
  if (room.hint.show_category)      hints.push('Categoría');
  if (room.hint.show_first_letter)  hints.push('Letra inicial');
  if (room.hint.show_letter_count)  hints.push('N° de letras');

  return (
    <div className="card" style={{ padding: 14 }}>
      <Row icon="dice" label="Categorías"
        value={all
          ? 'Todas (palabra de cualquier tema)'
          : selectedNames.length
            ? selectedNames.join(', ')
            : '—'}
      />
      <Row icon="users" label="Jugadores máximos" value={`${room.max_players}`} />
      <Row icon="eye"   label="Impostores" value={`${room.impostors_count}`} />
      <Row icon="chat"  label="Rondas de discusión" value={`${room.discussion_rounds}`} />
      <Row icon="bulb"  label="Pistas del impostor"
        value={hints.length ? hints.join(' · ') : 'Sin pistas'} />
      <Row icon="lock"  label="Privacidad"
        value={room.visibility === 'public'
          ? 'Pública'
          : room.private_mode === 'pin' ? 'Privada · PIN' : 'Privada · Aprobación'} />
      <Row icon="flag"  label="Apuestas"
        value={room.is_betting ? `${room.bet_amount} ${room.bet_currency}` : 'Sin apuesta'} />
    </div>
  );
}

function Row({ icon, label, value }: { icon: any; label: string; value: string }) {
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 12, padding: '8px 0', borderBottom: '1px solid var(--border)' }}>
      <div style={{
        width: 30, height: 30, borderRadius: 9, flex: 'none',
        display: 'grid', placeItems: 'center', background: 'var(--surface-2)',
      }}>
        <Icon name={icon} size={16} color="var(--accent)" />
      </div>
      <div style={{ flex: 1, minWidth: 0 }}>
        <div className="dim" style={{ fontSize: '.74em', fontWeight: 600 }}>{label.toUpperCase()}</div>
        <div style={{ fontWeight: 600, fontSize: '.92em', overflow: 'hidden', textOverflow: 'ellipsis' }}>{value}</div>
      </div>
    </div>
  );
}
