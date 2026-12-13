export type RankingBoard = 1 | 2 | 3 | 4 | 5 | 6 | 7;

export interface DailyRankingItem {
  position: number;
  user_id: string;
  username: string;
  score: number;
}

export interface DailyRanking {
  board: RankingBoard;
  items: DailyRankingItem[];
}
