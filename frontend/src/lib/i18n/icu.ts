// Lightweight ICU MessageFormat subset formatter for Svelte/TS.
// Supports {name}, {count, plural, =0{...} one{...} other{...}} with '#',
// {mode, select, a{...} other{...}}, and nested blocks.

export type IcuParams = Record<string, string | number>;

function skipWs(s: string, i: number): number {
  while (i < s.length && (s[i] === ' ' || s[i] === '\t' || s[i] === '\r' || s[i] === '\n')) i++;
  return i;
}

function pluralCategory(locale: string, n: number): string {
  const loc = String(locale || '').toLowerCase();
  if (loc.startsWith('zh') || loc.startsWith('ja') || loc.startsWith('ko')) return 'other';
  if (typeof Intl !== 'undefined' && typeof Intl.PluralRules === 'function') {
    try {
      return new Intl.PluralRules(locale).select(n);
    } catch {
      /* fallback below */
    }
  }
  return n === 1 ? 'one' : 'other';
}

function renderSeq(
  locale: string,
  s: string,
  startIdx: number,
  stopAtBrace: boolean,
  params: IcuParams | undefined,
  pluralNum: string | null,
): [string, number] {
  let out = '';
  let i = startIdx;
  const n = s.length;
  while (i < n) {
    const ch = s[i];
    if (ch === '}') {
      if (stopAtBrace) return [out, i];
      out += ch;
      i++;
      continue;
    }
    if (ch === '#' && pluralNum !== null) {
      out += pluralNum;
      i++;
      continue;
    }
    if (ch === '{') {
      const [rendered, next] = renderArg(locale, s, i + 1, params, pluralNum);
      out += rendered;
      i = next;
      continue;
    }
    out += ch;
    i++;
  }
  return [out, i];
}

function renderArg(
  locale: string,
  s: string,
  startIdx: number,
  params: IcuParams | undefined,
  outerPlural: string | null,
): [string, number] {
  const origStart = startIdx - 1;
  const n = s.length;
  let i = skipWs(s, startIdx);
  const nameStart = i;
  while (i < n && s[i] !== ',' && s[i] !== '}') i++;
  const name = s.slice(nameStart, i).trim();
  if (i >= n) return [s.slice(origStart), n];
  if (s[i] === '}') {
    if (params && Object.prototype.hasOwnProperty.call(params, name)) {
      return [String(params[name]), i + 1];
    }
    return [`{${name}}`, i + 1];
  }

  i = skipWs(s, i + 1);
  const kindStart = i;
  while (i < n && s[i] !== ',' && s[i] !== '}') i++;
  const kind = s.slice(kindStart, i).trim();
  if (i >= n || s[i] !== ',' || (kind !== 'plural' && kind !== 'select')) {
    const end = s.indexOf('}', i);
    if (end < 0) return [s.slice(origStart), n];
    return [s.slice(origStart, end + 1), end + 1];
  }
  i++; // skip ','

  const branches: Record<string, string> = Object.create(null);
  while (true) {
    i = skipWs(s, i);
    if (i >= n) return [s.slice(origStart), n];
    if (s[i] === '}') {
      i++;
      break;
    }
    const bkStart = i;
    while (i < n && s[i] !== '{' && s[i] !== '}' && s[i] !== ' ' && s[i] !== '\t' && s[i] !== '\r' && s[i] !== '\n') {
      i++;
    }
    const bkey = s.slice(bkStart, i).trim();
    i = skipWs(s, i);
    if (i >= n || s[i] !== '{') return [s.slice(origStart), n];
    const bStart = i + 1;
    let depth = 1;
    let j = bStart;
    while (j < n && depth > 0) {
      if (s[j] === '{') depth++;
      else if (s[j] === '}') depth--;
      if (depth > 0) j++;
    }
    if (depth !== 0) return [s.slice(origStart), n];
    branches[bkey] = s.slice(bStart, j);
    i = j + 1;
  }

  const hasVal = params && Object.prototype.hasOwnProperty.call(params, name);
  if (!hasVal) {
    const br = branches.other ?? '';
    const [res] = renderSeq(locale, br, 0, false, params, outerPlural);
    return [res, i];
  }

  const rawVal = params![name];
  if (kind === 'select') {
    const key = String(rawVal);
    const br = Object.prototype.hasOwnProperty.call(branches, key) ? branches[key] : (branches.other ?? '');
    const [res] = renderSeq(locale, br, 0, false, params, outerPlural);
    return [res, i];
  }

  const num = Number(rawVal);
  if (!Number.isFinite(num)) {
    const br = branches.other ?? '';
    const [res] = renderSeq(locale, br, 0, false, params, outerPlural);
    return [res, i];
  }
  let chosen: string | undefined;
  if (Number.isInteger(num)) {
    const exactKey = `=${num}`;
    if (Object.prototype.hasOwnProperty.call(branches, exactKey)) chosen = branches[exactKey];
  }
  if (chosen === undefined) {
    const cat = pluralCategory(locale, num);
    chosen = Object.prototype.hasOwnProperty.call(branches, cat) ? branches[cat] : (branches.other ?? '');
  }
  const [res] = renderSeq(locale, chosen, 0, false, params, String(num));
  return [res, i];
}

export function formatICU(locale: string, template: string, params?: IcuParams): string {
  if (!template.includes('{')) return template;
  return renderSeq(locale, template, 0, false, params, null)[0];
}
