package store

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NormalizeTitle folds width/case/spacing so catalog and score titles compare equal.
// Example: "ハルシナイト（starring オンゲキシューターズ）" == "ハルシナイト(starring オンゲキシューターズ)".
func NormalizeTitle(v string) string {
	v = norm.NFKC.String(v)
	v = strings.ToLower(v)
	var b strings.Builder
	b.Grow(len(v))
	for _, r := range v {
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func scoreFieldString(row map[string]any, key string) string {
	switch v := row[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	default:
		return ""
	}
}

func scoreMusicExID(row map[string]any) string {
	return scoreFieldString(row, "music_ex_id")
}

func scoreDifficulty(row map[string]any) string {
	return strings.ToUpper(scoreFieldString(row, "difficulty"))
}

func scoreNameKey(row map[string]any) string {
	name := NormalizeTitle(scoreFieldString(row, "name"))
	dif := scoreDifficulty(row)
	if name == "" || dif == "" {
		return ""
	}
	return name + "::" + dif
}

func scoreIDKey(row map[string]any) string {
	id := scoreMusicExID(row)
	dif := scoreDifficulty(row)
	if id == "" || dif == "" {
		return ""
	}
	return id + "::" + dif
}

func scoreTechnical(row map[string]any) int {
	switch v := row["technicalHighScore"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	default:
		return 0
	}
}

func preferScoreRow(cur, next map[string]any) map[string]any {
	curID := scoreMusicExID(cur)
	nextID := scoreMusicExID(next)
	if curID == "" && nextID != "" {
		return next
	}
	if curID != "" && nextID == "" {
		return cur
	}
	if scoreTechnical(next) > scoreTechnical(cur) {
		return next
	}
	return cur
}

// DedupeScoreRows collapses stale rows created when a chart later gains a music_ex_id.
// Same-title charts that already have distinct ids are kept, because ONGEKI has
// legitimate duplicate titles.
func DedupeScoreRows(rows []map[string]any) []map[string]any {
	if len(rows) <= 1 {
		return rows
	}

	type group struct {
		order []string
		byID  map[string]map[string]any
		noID  map[string]any
	}
	groups := map[string]*group{}
	groupOrder := make([]string, 0, len(rows))

	for _, row := range rows {
		nameKey := scoreNameKey(row)
		if nameKey == "" {
			nameKey = "anon::" + strconv.Itoa(len(groupOrder))
		}
		g, ok := groups[nameKey]
		if !ok {
			g = &group{byID: map[string]map[string]any{}}
			groups[nameKey] = g
			groupOrder = append(groupOrder, nameKey)
		}
		id := scoreMusicExID(row)
		if id == "" {
			if g.noID == nil {
				g.noID = row
			} else {
				g.noID = preferScoreRow(g.noID, row)
			}
			continue
		}
		if prev, exists := g.byID[id]; exists {
			g.byID[id] = preferScoreRow(prev, row)
			continue
		}
		g.byID[id] = row
		g.order = append(g.order, id)
	}

	out := make([]map[string]any, 0, len(rows))
	for _, nameKey := range groupOrder {
		g := groups[nameKey]
		if len(g.byID) == 0 {
			if g.noID != nil {
				out = append(out, g.noID)
			}
			continue
		}
		for _, id := range g.order {
			out = append(out, g.byID[id])
		}
	}
	return out
}

func rowsFromPayload(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, e := range arr {
		m, ok := e.(map[string]any)
		if ok {
			out = append(out, m)
		}
	}
	return out
}

func payloadWithDedupedScores(payload map[string]any) map[string]any {
	if payload == nil {
		return payload
	}
	rows := rowsFromPayload(payload["scores"])
	if len(rows) == 0 {
		return payload
	}
	deduped := DedupeScoreRows(rows)
	if len(deduped) == len(rows) {
		return payload
	}
	out := make([]any, 0, len(deduped))
	for _, row := range deduped {
		out = append(out, row)
	}
	payload["scores"] = out
	payload["row_count"] = len(out)
	return payload
}

func findMergeIndex(rows []map[string]any, incoming map[string]any) int {
	inID := scoreIDKey(incoming)
	inName := scoreNameKey(incoming)
	inLevel := scoreFieldString(incoming, "level")

	if inID != "" {
		for i, row := range rows {
			if scoreIDKey(row) == inID {
				return i
			}
		}
	}
	if inName == "" {
		return -1
	}
	fallback := -1
	for i, row := range rows {
		if scoreNameKey(row) != inName {
			continue
		}
		rowID := scoreMusicExID(row)
		inMusicID := scoreMusicExID(incoming)
		if inMusicID != "" && rowID == "" {
			return i
		}
		if inMusicID == "" && rowID == "" && (inLevel == "" || scoreFieldString(row, "level") == inLevel) {
			return i
		}
		if fallback < 0 && inMusicID == "" && rowID != "" {
			fallback = i
		}
	}
	return fallback
}

func mergeScoreRows(prevRows, incRows []map[string]any) []map[string]any {
	merged := make([]map[string]any, 0, len(prevRows)+len(incRows))
	merged = append(merged, prevRows...)
	for _, row := range incRows {
		if idx := findMergeIndex(merged, row); idx >= 0 {
			// Keep a catalog-identified row if a later partial payload lost the id.
			if scoreMusicExID(merged[idx]) != "" && scoreMusicExID(row) == "" {
				continue
			}
			merged[idx] = row
			continue
		}
		merged = append(merged, row)
	}
	return DedupeScoreRows(merged)
}
