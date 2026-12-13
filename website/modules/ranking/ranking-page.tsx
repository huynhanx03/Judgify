"use client";

import { useCallback, useEffect, useState } from "react";
import { PublicPageLead } from "@/components/public-page-lead";
import { Button } from "@/components/ui/button";
import { useLocale } from "@/contexts/locale-context";
import { DailyRankingList } from "@/modules/ranking/daily-ranking-list";
import { rankingService } from "@/services/ranking.service";
import type { DailyRanking, RankingBoard } from "@/types/ranking";

const BOARDS = [
  { id: 1, label: "RANKING.BOARD_TOTAL_EXPERIENCE", unit: "RANKING.UNIT_EXPERIENCE" },
  { id: 2, label: "RANKING.BOARD_RATING", unit: "RANKING.UNIT_RATING" },
  { id: 3, label: "RANKING.BOARD_METAL", unit: "RANKING.UNIT_EXPERIENCE" },
  { id: 4, label: "RANKING.BOARD_WOOD", unit: "RANKING.UNIT_EXPERIENCE" },
  { id: 5, label: "RANKING.BOARD_WATER", unit: "RANKING.UNIT_EXPERIENCE" },
  { id: 6, label: "RANKING.BOARD_FIRE", unit: "RANKING.UNIT_EXPERIENCE" },
  { id: 7, label: "RANKING.BOARD_EARTH", unit: "RANKING.UNIT_EXPERIENCE" },
] as const satisfies readonly {
  id: RankingBoard;
  label: `RANKING.${string}`;
  unit: `RANKING.${string}`;
}[];

export default function RankingPage() {
  const { t } = useLocale();
  const [board, setBoard] = useState<RankingBoard>(1);
  const [ranking, setRanking] = useState<DailyRanking>();
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState(false);
  const selected = BOARDS.find((candidate) => candidate.id === board) ?? BOARDS[0];
  const visibleRanking = ranking?.board === board ? ranking : undefined;

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setFailed(false);
    try {
      setRanking(await rankingService.find(board, signal));
    } catch (error) {
      if (!(error instanceof DOMException && error.name === "AbortError")) {
        setFailed(true);
      }
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [board]);

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [load]);

  return (
    <div className="space-y-8 pb-16 sm:space-y-10 sm:pb-20">
      <PublicPageLead
        art="ranking"
        eyebrow={t("RANKING.HERO_BADGE")}
        title={t("NAV.RANKING")}
        description={t("RANKING.HERO_DESC")}
      />

      <nav aria-label={t("RANKING.BOARD_SELECTOR")} className="-mx-1 flex gap-2 overflow-x-auto px-1 pb-2">
        {BOARDS.map((option) => (
          <Button
            key={option.id}
            type="button"
            variant={board === option.id ? "default" : "outline"}
            aria-pressed={board === option.id}
            onClick={() => setBoard(option.id)}
          >
            {t(option.label)}
          </Button>
        ))}
      </nav>

      <DailyRankingList
        title={t(selected.label)}
        unit={t(selected.unit)}
        items={visibleRanking?.items ?? []}
        loading={loading}
        failed={failed}
        onRetry={() => void load()}
      />
    </div>
  );
}
