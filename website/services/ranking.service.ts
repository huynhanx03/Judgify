import { RANKING_API } from "@/constants/api/cultivation";
import { api } from "@/lib/api/client";
import { dailyRankingSchema } from "@/lib/cultivation/ranking-schema";
import type { DailyRanking, RankingBoard } from "@/types/ranking";

export const rankingService = {
  find(board: RankingBoard, signal?: AbortSignal): Promise<DailyRanking> {
    return api<DailyRanking, { board: RankingBoard }>(RANKING_API.FIND, {
      method: "POST",
      body: { board },
      auth: "none",
      signal,
      schema: dailyRankingSchema,
    });
  },
};
