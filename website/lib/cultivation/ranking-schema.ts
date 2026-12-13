import { entityIDSchema } from "@/lib/api/contracts";
import {
  arraySchema,
  integerSchema,
  strictObjectSchema,
  stringSchema,
  type Schema,
} from "@/lib/api/schema";
import type { DailyRanking, DailyRankingItem, RankingBoard } from "@/types/ranking";

const rankingBoardSchema: Schema<RankingBoard> = {
  parse(value: unknown, path = "$") {
    const board = integerSchema({ minimum: 1, maximum: 7, label: "ranking board" }).parse(value, path);
    return board as RankingBoard;
  },
};

const dailyRankingItemSchema: Schema<DailyRankingItem> = strictObjectSchema({
  position: integerSchema({ minimum: 1, maximum: 10, label: "ranking position" }),
  user_id: entityIDSchema,
  username: stringSchema({ minimumLength: 1, maximumLength: 50 }),
  score: integerSchema({ minimum: 0, label: "ranking score" }),
});

const dailyRankingDocumentSchema: Schema<DailyRanking> = strictObjectSchema({
  board: rankingBoardSchema,
  items: arraySchema(dailyRankingItemSchema, { maximumLength: 10 }),
});

export const dailyRankingSchema: Schema<DailyRanking> = {
  parse(value: unknown, path = "$") {
    const ranking = dailyRankingDocumentSchema.parse(value, path);
    if (ranking.items.some((item, index) => item.position !== index + 1)) {
      throw new TypeError(`${path}: ranking positions must be contiguous and start at one`);
    }
    return ranking;
  },
};
