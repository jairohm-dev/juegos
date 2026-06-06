import { useEffect, useMemo, useRef, useState } from 'react';
import { Icon } from './Avatar';

interface Props {
  /** Valor en formato ISO YYYY-MM-DD o cadena vacía. */
  value: string;
  onChange: (iso: string) => void;
  /** Edad mínima requerida (por defecto 18, igual al backend). */
  minAge?: number;
  /** Año mínimo permitido. */
  minYear?: number;
  label?: string;
  required?: boolean;
}

const MONTHS_ES = [
  'Enero', 'Febrero', 'Marzo', 'Abril', 'Mayo', 'Junio',
  'Julio', 'Agosto', 'Septiembre', 'Octubre', 'Noviembre', 'Diciembre',
];

/**
 * Selector de fecha de nacimiento con 3 segmentos (día, mes, año).
 * - Evita el feo input nativo type=date.
 * - Restringe automáticamente días válidos según mes/año.
 * - Calcula y muestra la edad en vivo.
 * - Marca error si la edad < minAge.
 */
export function DatePicker({
  value, onChange,
  minAge = 18,
  minYear = 1925,
  label = 'Fecha de nacimiento',
  required = false,
}: Props) {
  const today = new Date();
  const maxYear = today.getFullYear() - minAge;

  // Parsea valor recibido — si llega vacío o inválido, mantenemos campos vacíos.
  const parsed = parseISO(value);
  const [year, setYear]   = useState<number | ''>(parsed?.year ?? '');
  const [month, setMonth] = useState<number | ''>(parsed?.month ?? '');
  const [day, setDay]     = useState<number | ''>(parsed?.day ?? '');

  // Sincroniza si el padre cambia el valor externamente
  useEffect(() => {
    const p = parseISO(value);
    if (p && (p.year !== year || p.month !== month || p.day !== day)) {
      setYear(p.year); setMonth(p.month); setDay(p.day);
    }
    if (!p && (year !== '' || month !== '' || day !== '')) {
      // padre limpió — no forzamos limpieza para evitar parpadeos durante edición
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value]);

  // Días disponibles en el mes seleccionado (usa último día del mes JS)
  const daysInMonth = useMemo(() => {
    if (!year || !month) return 31;
    return new Date(year, month, 0).getDate();
  }, [year, month]);

  // Corrige el día si supera el máximo del mes (ej. 31 → febrero)
  useEffect(() => {
    if (day !== '' && day > daysInMonth) setDay(daysInMonth);
  }, [daysInMonth, day]);

  // Emite onChange cuando los 3 campos son válidos
  useEffect(() => {
    if (year && month && day) {
      const iso = `${year}-${pad(month)}-${pad(day)}`;
      if (iso !== value) onChange(iso);
    } else if (value !== '') {
      onChange('');
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [year, month, day]);

  // Edad calculada (sólo si los 3 campos están completos)
  const age = useMemo(() => {
    if (!year || !month || !day) return null;
    const b = new Date(year, month - 1, day);
    let a = today.getFullYear() - b.getFullYear();
    const md = today.getMonth() - b.getMonth();
    if (md < 0 || (md === 0 && today.getDate() < b.getDate())) a--;
    return a;
  }, [year, month, day, today]);

  const tooYoung = age !== null && age < minAge;
  const complete = year !== '' && month !== '' && day !== '';

  return (
    <div className="field">
      {label && <label>{label}{required && ' *'}</label>}
      <div className="datepicker">
        <SegmentNumber
          label="Día"
          value={day}
          onChange={setDay}
          min={1}
          max={daysInMonth}
          width={68}
          flexValue={1.1}
        />
        <SegmentSelect
          label="Mes"
          value={month}
          onChange={setMonth}
          options={MONTHS_ES.map((m, i) => ({ value: i + 1, label: m }))}
          placeholder="Mes"
          flexValue={1.8}
        />
        <SegmentSelect
          label="Año"
          value={year}
          onChange={setYear}
          options={yearOptions(minYear, maxYear)}
          placeholder="Año"
          flexValue={1.3}
        />
      </div>

      {complete && (
        <div style={{
          marginTop: 6, fontSize: '.78em', fontWeight: 600,
          color: tooYoung ? 'var(--bad)' : 'var(--text-dim)',
          display: 'flex', alignItems: 'center', gap: 6,
        }}>
          <Icon name="calendar" size={13} color={tooYoung ? 'var(--bad)' : 'var(--text-dim)'} />
          {tooYoung
            ? `Tienes ${age} años — debes tener al menos ${minAge}`
            : `Tienes ${age} años`}
        </div>
      )}
    </div>
  );
}

function SegmentNumber({
  label, value, onChange, min, max, width, flexValue,
}: {
  label: string;
  value: number | '';
  onChange: (v: number | '') => void;
  min: number; max: number;
  width?: number;
  flexValue?: number;
}) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <div className="seg" style={{ flex: flexValue ?? 1, minWidth: width }}>
      <div className="seg-label">{label}</div>
      <input
        ref={ref}
        className="seg-input"
        inputMode="numeric"
        value={value === '' ? '' : String(value)}
        onChange={(e) => {
          const raw = e.target.value.replace(/\D/g, '').slice(0, 2);
          if (raw === '') return onChange('');
          const n = parseInt(raw, 10);
          if (n > max) return onChange(max);
          onChange(n);
        }}
        onBlur={() => {
          if (value === '') return;
          if (value < min) onChange(min);
        }}
        placeholder="--"
      />
    </div>
  );
}

function SegmentSelect<T extends number | ''>({
  label, value, onChange, options, placeholder, flexValue,
}: {
  label: string;
  value: T;
  onChange: (v: T) => void;
  options: { value: number; label: string }[];
  placeholder: string;
  flexValue?: number;
}) {
  return (
    <div className="seg" style={{ flex: flexValue ?? 1 }}>
      <div className="seg-label">{label}</div>
      <select
        className="seg-input seg-select"
        value={value === '' ? '' : String(value)}
        onChange={(e) => onChange(((e.target.value === '' ? '' : parseInt(e.target.value, 10)) as T))}
      >
        <option value="">{placeholder}</option>
        {options.map((o) => (
          <option key={o.value} value={o.value}>{o.label}</option>
        ))}
      </select>
    </div>
  );
}

function parseISO(s: string): { year: number; month: number; day: number } | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s || '');
  if (!m) return null;
  const y = parseInt(m[1], 10);
  const mo = parseInt(m[2], 10);
  const d = parseInt(m[3], 10);
  if (mo < 1 || mo > 12 || d < 1 || d > 31) return null;
  return { year: y, month: mo, day: d };
}

function pad(n: number): string { return n < 10 ? `0${n}` : `${n}`; }

function yearOptions(min: number, max: number) {
  const out: { value: number; label: string }[] = [];
  for (let y = max; y >= min; y--) out.push({ value: y, label: String(y) });
  return out;
}
