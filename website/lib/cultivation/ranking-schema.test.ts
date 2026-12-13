import assert from "node:assert/strict";
import { test } from "vitest";

import { dailyRankingSchema } from "@/lib/cultivation/ranking-schema";

const USER_ID = "019f6abb-8dd5-7581-8449-2b9ad77873e5";

test("daily ranking contract accepts a bounded top ten without refresh metadata", () => {
  const ranking = dailyRankingSchema.parse({
    board: 6,
    items: [
      { position: 1, user_id: USER_ID, username: "An", score: 1200 },
      { position: 2, user_id: "019f6abb-8dd5-7581-8449-2b9ad77873e6", username: "Bình", score: 1100 },
    ],
  });

  assert.equal(ranking.board, 6);
  assert.equal(ranking.items.length, 2);
  assert.throws(
    () => dailyRankingSchema.parse({
      board: 6,
      updated_at: "2026-12-04T00:00:00Z",
      items: [],
    }),
    /unknown field/,
  );
  assert.throws(
    () => dailyRankingSchema.parse({ board: 8, items: [] }),
    /invalid ranking board/,
  );
  assert.throws(
    () => dailyRankingSchema.parse({
      board: 6,
      items: [
        { position: 2, user_id: USER_ID, username: "An", score: 1200 },
      ],
    }),
    /contiguous and start at one/,
  );
});
