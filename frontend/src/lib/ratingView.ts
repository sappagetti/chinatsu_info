/**
 * 인제스트 JSON에서 스코어 배열을 꺼내고, 레이팅 참고용으로 쓸 정렬·필터를 한다.
 * 게임 공식의 '레이팅 대상'과 1:1로 일치하지 않을 수 있음（定数·バージョンはGCSが取れた場合のみ有効）.
 */

import type { IngestScoreRow, MusicExTrack } from "../types/ingestPayload";
import { normalizeTitle } from "./ratingCalc";
const JACKET_BASE = (import.meta.env.VITE_JACKET_BASE_URL ?? "").trim();

function buildInternalJacketUrl(fileName: string): string {
  const safe = fileName.trim();
  if (!safe) return "";
  if (JACKET_BASE) return `${JACKET_BASE.replace(/\/$/, "")}/${safe}`;
  const apiBase = (import.meta.env.VITE_API_URL ?? "").trim().replace(/\/$/, "");
  if (apiBase) return `${apiBase}/api/v1/jacket/${safe}`;
  return `/api/v1/jacket/${safe}`;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** last_payload を安全にパースして scores 行だけ取り出す */
export function extractScoreRows(lastPayload: Record<string, unknown> | null): IngestScoreRow[] {
  if (!lastPayload) return [];
  const raw = lastPayload.scores;
  if (!Array.isArray(raw)) return [];
  const out: IngestScoreRow[] = [];
  for (const item of raw) {
    if (!isRecord(item)) continue;
    const name = typeof item.name === "string" ? item.name : "";
    if (!name) continue;
    const n = (x: unknown, d = 0) => (typeof x === "number" && !Number.isNaN(x) ? x : d);
    const b = (x: unknown) => x === true;
    const s = (x: unknown) => (typeof x === "string" ? x : "");
    const c = item.const;
    const constVal = typeof c === "number" && !Number.isNaN(c) ? c : undefined;
    const level = s(item.level);
    const fullComboRaw = (item as { fullCombo?: unknown; full_combo?: unknown }).fullCombo ?? (item as { full_combo?: unknown }).full_combo;
    const mid = item.music_ex_id;
    const musicExID =
      typeof mid === "string" && mid.trim()
        ? mid.trim()
        : typeof mid === "number" && Number.isFinite(mid)
          ? String(Math.trunc(mid))
          : undefined;
    out.push({
      name,
      difficulty: s(item.difficulty),
      level,
      genre: s(item.genre),
      technicalHighScore: n(item.technicalHighScore),
      overDamageHighScore: n(item.overDamageHighScore),
      battleHighScore: n(item.battleHighScore),
      fullBell: b(item.fullBell),
      fullCombo: fullComboRaw === true,
      allBreak: b(item.allBreak),
      const: constVal,
      platinumHighScore: n(item.platinumHighScore),
      platinumStar: n(item.platinumStar),
      platinumMaxScore: n(item.platinumMaxScore),
      character: item.character !== undefined && item.character !== null ? s(item.character) : undefined,
      version: item.version !== undefined && item.version !== null ? s(item.version) : undefined,
      music_ex_id: musicExID,
    });
  }
  return dedupeScoreRows(out);
}

function preferScoreRow(cur: IngestScoreRow, next: IngestScoreRow): IngestScoreRow {
  const curID = (cur.music_ex_id ?? "").trim();
  const nextID = (next.music_ex_id ?? "").trim();
  if (!curID && nextID) return next;
  if (curID && !nextID) return cur;
  if (next.technicalHighScore > cur.technicalHighScore) return next;
  return cur;
}

/** Drop stale no-id rows once the same chart later syncs with a music_ex_id. */
export function dedupeScoreRows(rows: IngestScoreRow[]): IngestScoreRow[] {
  type Group = { ids: Map<string, IngestScoreRow>; noID?: IngestScoreRow; order: string[] };
  const groups = new Map<string, Group>();
  const groupOrder: string[] = [];
  for (const row of rows) {
    const nameKey = `${normalizeTitle(row.name)}::${row.difficulty.trim().toUpperCase()}`;
    let g = groups.get(nameKey);
    if (!g) {
      g = { ids: new Map(), order: [] };
      groups.set(nameKey, g);
      groupOrder.push(nameKey);
    }
    const id = (row.music_ex_id ?? "").trim();
    if (!id) {
      g.noID = g.noID ? preferScoreRow(g.noID, row) : row;
      continue;
    }
    const prev = g.ids.get(id);
    if (prev) {
      g.ids.set(id, preferScoreRow(prev, row));
      continue;
    }
    g.ids.set(id, row);
    g.order.push(id);
  }
  const out: IngestScoreRow[] = [];
  for (const key of groupOrder) {
    const g = groups.get(key)!;
    if (g.ids.size === 0) {
      if (g.noID) out.push(g.noID);
      continue;
    }
    for (const id of g.order) {
      const row = g.ids.get(id);
      if (row) out.push(row);
    }
  }
  return out;
}

/** last_payload.music_catalog を取り出す（無ければ空配列） */
export function extractMusicCatalog(lastPayload: Record<string, unknown> | null): MusicExTrack[] {
  if (!lastPayload) return [];
  const raw = lastPayload.music_catalog;
  if (!Array.isArray(raw)) return [];
  const out: MusicExTrack[] = [];
  for (const item of raw) {
    if (!isRecord(item)) continue;
    const row: MusicExTrack = {};
    for (const [k, v] of Object.entries(item)) {
      if (typeof v === "string") row[k] = v;
      else if (typeof v === "number" || typeof v === "boolean") row[k] = String(v);
      else if (v == null) row[k] = "";
    }
    out.push(row);
  }
  return out;
}

/** id（music-ex の id）→ 曲レコード。重複 id は後勝ち */
export function indexMusicCatalogById(catalog: MusicExTrack[]): Map<string, MusicExTrack> {
  const m = new Map<string, MusicExTrack>();
  for (const t of catalog) {
    const id = (t.id ?? "").trim();
    if (id) m.set(id, t);
  }
  return m;
}

export function resolveTrackJacketUrl(track: MusicExTrack | undefined): string | undefined {
  if (!track) return undefined;
  const raw = (track.image_url ?? track.jacket_url ?? track.jacket ?? track.image ?? "").trim();
  if (!raw) return undefined;
  const cleaned = raw.replace(/\\/g, "/");
  if (/^https?:\/\//i.test(cleaned)) {
    try {
      const u = new URL(cleaned);
      const fileNameFromPath = u.pathname.split("/").pop() ?? "";
      if (!/\.(png|jpe?g|webp|gif)$/i.test(fileNameFromPath)) return undefined;
      const internal = buildInternalJacketUrl(fileNameFromPath);
      return internal || undefined;
    } catch {
      return undefined;
    }
  }
  const fileName = cleaned.split("/").pop() ?? "";
  if (!fileName || !/\.(png|jpe?g|webp|gif)$/i.test(fileName)) return undefined;
  const internal = buildInternalJacketUrl(fileName);
  return internal || undefined;
}

function parseTrackConst(v: string | undefined): number | undefined {
  if (!v) return undefined;
  const n = Number.parseFloat(v);
  return Number.isFinite(n) ? n : undefined;
}

/** music-ex 행에서 난이도별 정수 추출 */
export function catalogConstByDifficulty(track: MusicExTrack | undefined, difficulty: string): number | undefined {
  if (!track) return undefined;
  const d = difficulty.toUpperCase();
  if (d === "BASIC") return parseTrackConst(track.lev_bas_i);
  if (d === "ADVANCED") return parseTrackConst(track.lev_adv_i);
  if (d === "EXPERT") return parseTrackConst(track.lev_exc_i);
  if (d === "MASTER") return parseTrackConst(track.lev_mas_i);
  if (d === "LUNATIC") return parseTrackConst(track.lev_lnt_i);
  return undefined;
}

