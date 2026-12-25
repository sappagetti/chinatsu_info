import { describe, expect, it } from "vitest";
import { dedupeScoreRows, extractScoreRows } from "../ratingView";
import type { IngestScoreRow } from "../../types/ingestPayload";

function row(name: string, id: string | undefined, score = 1009783): IngestScoreRow {
  return {
    name,
    difficulty: "MASTER",
    level: "14+",
    genre: "",
    technicalHighScore: score,
    overDamageHighScore: 0,
    battleHighScore: 0,
    fullBell: true,
    fullCombo: true,
    allBreak: true,
    platinumHighScore: 0,
    platinumStar: 0,
    platinumMaxScore: 0,
    music_ex_id: id,
  };
}

describe("dedupeScoreRows", () => {
  it("drops the stale no-id row after the official id arrives", () => {
    const got = dedupeScoreRows([
      row("電脳スペクタクル", undefined),
      row("電脳スペクタクル", "100006"),
    ]);
    expect(got).toHaveLength(1);
    expect(got[0]?.music_ex_id).toBe("100006");
  });

  it("keeps same-title charts that already have distinct ids", () => {
    const got = dedupeScoreRows([row("Perfect Shining!!", "1"), row("Perfect Shining!!", "2")]);
    expect(got.map((r) => r.music_ex_id)).toEqual(["1", "2"]);
  });
});

describe("extractScoreRows", () => {
  it("dedupes stored snapshots that still contain both rows", () => {
    const rows = extractScoreRows({
      scores: [
        { name: "電脳スペクタクル", difficulty: "MASTER", technicalHighScore: 1 },
        { name: "電脳スペクタクル", difficulty: "MASTER", technicalHighScore: 2, music_ex_id: "100006" },
      ],
    });
    expect(rows).toHaveLength(1);
    expect(rows[0]?.music_ex_id).toBe("100006");
  });
});
