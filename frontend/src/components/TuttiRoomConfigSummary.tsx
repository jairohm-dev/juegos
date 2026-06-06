import type { TuttiRoomResponse } from '@/api/types';
import { Icon } from './Avatar';

/**
 * TuttiRoomConfigSummary — espejo del RoomConfigSummary del Impostor pero
 * para Tutti Frutti. Sólo lectura, compacto, pensado para no-admins.
 * Hace que el lobby se sienta IGUAL para los jugadores que no editan: ven
 * lo importante (rondas, letra, categorías) sin el ruido del formulario.
 */
const TUTTI_ACCENT = '#ffb020';

export function TuttiRoomConfigSummary({ room }: { room: TuttiRoomResponse }) {
  return (
    <div className="card" style={{ padding: 14 }}>
      <Row icon="play"  label="Rondas" value={`${room.total_rounds}`} />
      <Row icon="dice"  label="Letra"
        value={room.letter_mode === 'random' ? 'Aleatoria' : 'La elige el admin'} />
      <Row icon="bulb"  label="Categorías" value={room.categories.join(' · ')} />
      <Row icon="users" label="Jugadores máximos" value={`${room.max_players}`} />
      <Row icon="lock"  label="Privacidad"
        value={room.visibility === 'public' ? 'Pública' : 'Privada'} />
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
        <Icon name={icon} size={16} color={TUTTI_ACCENT} />
      </div>
      <div style={{ flex: 1, minWidth: 0 }}>
        <div className="dim" style={{ fontSize: '.74em', fontWeight: 600 }}>{label.toUpperCase()}</div>
        <div style={{ fontWeight: 600, fontSize: '.92em', overflow: 'hidden', textOverflow: 'ellipsis' }}>{value}</div>
      </div>
    </div>
  );
}
