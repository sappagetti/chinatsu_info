package store

import "testing"

func score(name, difficulty, id string, technical int) map[string]any {
	row := map[string]any{
		"name":               name,
		"difficulty":         difficulty,
		"level":              "14+",
		"technicalHighScore": float64(technical),
	}
	if id != "" {
		row["music_ex_id"] = id
	}
	return row
}

func TestNormalizeTitle_WidthAndSpace(t *testing.T) {
	a := NormalizeTitle("ハルシナイト（starring オンゲキシューターズ）")
	b := NormalizeTitle("ハルシナイト(starring オンゲキシューターズ)")
	if a == "" || a != b {
		t.Fatalf("normalized titles differ: %q vs %q", a, b)
	}
}

func TestDedupeScoreRows_DropsStaleRowWhenIDArrives(t *testing.T) {
	rows := []map[string]any{
		score("電脳スペクタクル", "MASTER", "", 1009783),
		score("電脳スペクタクル", "MASTER", "100006", 1009783),
		score("Demonia", "MASTER", "600106", 1009020),
	}
	got := DedupeScoreRows(rows)
	if len(got) != 2 {
		t.Fatalf("len=%d want 2", len(got))
	}
	if scoreMusicExID(got[0]) != "100006" {
		t.Fatalf("first id=%q want 100006", scoreMusicExID(got[0]))
	}
}

func TestDedupeScoreRows_NFKCTitleCollapsesStaleRow(t *testing.T) {
	rows := []map[string]any{
		score("ハルシナイト(starring オンゲキシューターズ)", "MASTER", "", 1000000),
		score("ハルシナイト（starring オンゲキシューターズ）", "MASTER", "600108", 1000000),
	}
	got := DedupeScoreRows(rows)
	if len(got) != 1 {
		t.Fatalf("len=%d want 1", len(got))
	}
	if scoreMusicExID(got[0]) != "600108" {
		t.Fatalf("id=%q want 600108", scoreMusicExID(got[0]))
	}
}

func TestDedupeScoreRows_KeepsDistinctSameTitleCharts(t *testing.T) {
	rows := []map[string]any{
		score("Perfect Shining!!", "MASTER", "1", 1000000),
		score("Perfect Shining!!", "MASTER", "2", 990000),
	}
	got := DedupeScoreRows(rows)
	if len(got) != 2 {
		t.Fatalf("len=%d want 2 distinct ids", len(got))
	}
}

func TestMergeScoreRows_ReplacesNamelessIDWhenCatalogIDAppears(t *testing.T) {
	prev := []map[string]any{score("電脳スペクタクル", "MASTER", "", 1009783)}
	incoming := []map[string]any{score("電脳スペクタクル", "MASTER", "100006", 1009783)}
	got := mergeScoreRows(prev, incoming)
	if len(got) != 1 {
		t.Fatalf("len=%d want 1", len(got))
	}
	if scoreMusicExID(got[0]) != "100006" {
		t.Fatalf("id=%q want 100006", scoreMusicExID(got[0]))
	}
}

func TestMergeScoreRows_DoesNotClobberIdentifiedRowWithMissingID(t *testing.T) {
	prev := []map[string]any{score("電脳スペクタクル", "MASTER", "100006", 1009783)}
	incoming := []map[string]any{score("電脳スペクタクル", "MASTER", "", 1000000)}
	got := mergeScoreRows(prev, incoming)
	if len(got) != 1 {
		t.Fatalf("len=%d want 1", len(got))
	}
	if scoreMusicExID(got[0]) != "100006" || scoreTechnical(got[0]) != 1009783 {
		t.Fatalf("row was overwritten: %+v", got[0])
	}
}

func TestMergeSnapshotPayload_PartialUpgrade(t *testing.T) {
	prev := map[string]any{
		"full_snapshot": true,
		"scores": []any{
			score("電脳スペクタクル", "MASTER", "", 1009783),
			score("Demonia", "MASTER", "600106", 1009020),
		},
	}
	incoming := map[string]any{
		"full_snapshot": false,
		"scores": []any{
			score("電脳スペクタクル", "MASTER", "100006", 1009783),
		},
	}
	merged := mergeSnapshotPayload(prev, incoming)
	rows := rowsFromPayload(merged["scores"])
	if len(rows) != 2 {
		t.Fatalf("len=%d want 2", len(rows))
	}
	found := false
	for _, row := range rows {
		if scoreFieldString(row, "name") == "電脳スペクタクル" {
			found = true
			if scoreMusicExID(row) != "100006" {
				t.Fatalf("id=%q want 100006", scoreMusicExID(row))
			}
		}
	}
	if !found {
		t.Fatal("song missing")
	}
}
