import { FormEvent, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { categoriesApi, roomsApi } from '@/api/endpoints';
import { ApiException } from '@/api/client';
import { Icon } from '@/components/Avatar';
import { UserBadge } from '@/components/UserBadge';
import { RoomConfigEditor, RoomConfigValue } from '@/components/RoomConfigEditor';
import { useEffect } from 'react';

export function CreateRoomPage() {
  const nav = useNavigate();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const [config, setConfig] = useState<RoomConfigValue>({
    name: '',
    max_players: 8,
    impostors_count: 1,
    discussion_rounds: 2,
    hint_show_category: true,
    hint_show_first_letter: false,
    hint_show_letter_count: false,
    hint_show_word_hints: true,
    visibility: 'public',
    private_mode: 'approval',
    pin: '',
    is_betting: false,
    bet_amount: 10,
    bet_currency: 'PEN',
    // category_ids vacío al inicio; lo llenamos con TODAS apenas carguen.
    category_ids: [],
  });

  // Al cargar las categorías, seleccionamos TODAS por defecto (toggle ON).
  useEffect(() => {
    categoriesApi.list().then((cats) => {
      setConfig((c) => c.category_ids.length === 0
        ? { ...c, category_ids: cats.map((x) => x.id) }
        : c);
    }).catch(() => {});
  }, []);

  const valid = config.name.trim().length >= 2
    && config.category_ids.length > 0
    && (config.visibility !== 'private'
      || config.private_mode !== 'pin'
      || config.pin.length >= 4);

  const submit = async (ev?: FormEvent) => {
    ev?.preventDefault();
    if (!valid || busy) return;
    setBusy(true); setErr(null);
    try {
      const room = await roomsApi.create({
        name: config.name,
        max_players: config.max_players,
        impostors_count: config.impostors_count,
        discussion_rounds: config.discussion_rounds,
        hint_show_category: config.hint_show_category,
        hint_show_first_letter: config.hint_show_first_letter,
        hint_show_letter_count: config.hint_show_letter_count,
        hint_show_word_hints: config.hint_show_word_hints,
        visibility: config.visibility,
        private_mode: config.visibility === 'private' ? config.private_mode : undefined,
        pin: config.visibility === 'private' && config.private_mode === 'pin' ? config.pin : undefined,
        is_betting: config.is_betting,
        bet_amount: config.is_betting ? config.bet_amount : 0,
        bet_currency: config.is_betting ? config.bet_currency : undefined,
        category_ids: config.category_ids,
      });
      nav(`/rooms/${room.id}`);
    } catch (e) {
      setErr(e instanceof ApiException ? e.message : 'No se pudo crear la sala');
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="screen">
      <div className="topbar">
        <button type="button" className="icon-btn" onClick={() => nav(-1)}>
          <Icon name="back" size={20} />
        </button>
        <div className="title">Crear sala</div>
        <UserBadge size={28} showName={false} />
      </div>

      <div className="scroll pad" style={{ paddingTop: 8 }}>
        <RoomConfigEditor value={config} onChange={setConfig} editable hideName={false} />

        {err && <div className="error" style={{ marginTop: 14 }}>{err}</div>}
        <div style={{ height: 14 }} />
      </div>

      <div className="pad" style={{ borderTop: '1px solid var(--border)', background: 'var(--bg-1)' }}>
        <button type="submit" className="btn" disabled={!valid || busy}>
          <Icon name="crown" size={18} color="#fff" /> {busy ? 'Creando…' : 'Crear sala'}
        </button>
      </div>
    </form>
  );
}
