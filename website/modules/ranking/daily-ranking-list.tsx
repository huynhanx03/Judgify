"use client";

import { CircleAlert, Crown, Flame, RefreshCw, Trophy } from "lucide-react";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { getPodiumPresentation } from "@/constants/ranking-presentation";
import { useLocale } from "@/contexts/locale-context";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import type { DailyRankingItem } from "@/types/ranking";

interface DailyRankingListProps {
  title: string;
  unit: string;
  items: DailyRankingItem[];
  loading: boolean;
  failed: boolean;
  onRetry: () => void;
}

export function DailyRankingList({
  title,
  unit,
  items,
  loading,
  failed,
  onRetry,
}: DailyRankingListProps) {
  const { t } = useLocale();

  return (
    <section aria-busy={loading} className="overflow-hidden rounded-2xl border border-primary/15 bg-card shadow-sm">
      <header className="flex items-center gap-3 border-b border-primary/15 bg-primary/[0.04] px-5 py-4">
        <Trophy className="size-5 text-primary" aria-hidden="true" />
        <div>
          <h2 className="font-bold tracking-wide">{title}</h2>
          <p className="text-xs text-muted-foreground">{t("RANKING.TOP_TEN_SUBTITLE")}</p>
        </div>
      </header>

      {failed ? (
        <div className="flex items-center gap-3 px-5 py-8" role="alert">
          <CircleAlert className="size-5 shrink-0 text-destructive" aria-hidden="true" />
          <p className="flex-1 text-sm">{t("RANKING.LOAD_ERROR_DESCRIPTION")}</p>
          <Button type="button" variant="outline" onClick={onRetry}>
            <RefreshCw className="size-4" aria-hidden="true" />
            {t("COMMON.RETRY")}
          </Button>
        </div>
      ) : loading && items.length === 0 ? (
        <div className="space-y-3 p-5" role="status" aria-label={t("RANKING.LOADING_LABEL")}>
          {Array.from({ length: 5 }, (_, index) => (
            <div key={index} className="h-14 animate-pulse rounded-xl bg-muted/50 motion-reduce:animate-none" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="flex min-h-56 flex-col items-center justify-center px-6 py-12 text-center">
          <Trophy className="mb-3 size-8 text-muted-foreground/60" aria-hidden="true" />
          <p className="text-sm font-semibold">{t("RANKING.EMPTY_CULTIVATORS")}</p>
          <p className="mt-1 max-w-sm text-xs leading-5 text-muted-foreground">
            {t("RANKING.EMPTY_DESCRIPTION")}
          </p>
        </div>
      ) : (
        <ol className="divide-y divide-border/50" aria-label={title}>
          {items.map((item) => {
            const podium = getPodiumPresentation(item.position, "amber");
            const Icon = item.position === 1 ? Crown : item.position <= 3 ? Flame : null;
            return (
              <li
                key={item.user_id}
                className={cn(
                  "flex items-center gap-4 px-5 py-3 transition-colors hover:bg-primary/[0.03]",
                  item.position === 1 && "bg-primary/[0.04] py-4",
                )}
              >
                <span className={cn("w-7 text-center font-mono text-sm font-black text-muted-foreground", podium?.text, item.position === 1 && "text-xl")}>
                  {item.position}
                </span>
                <Avatar className="size-9 border border-border">
                  <AvatarFallback className={cn("bg-muted text-xs font-bold", podium?.background, podium?.text)}>
                    {item.username.slice(0, 1).toLocaleUpperCase()}
                  </AvatarFallback>
                </Avatar>
                <span className="min-w-0 flex-1 truncate text-sm font-semibold">{item.username}</span>
                <span className="flex shrink-0 items-center gap-1.5 text-right text-sm font-bold tabular-nums">
                  {Icon ? <Icon className="size-3.5 text-primary" aria-hidden="true" /> : null}
                  {formatNumber(item.score)} <span className="text-xs font-medium text-muted-foreground">{unit}</span>
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </section>
  );
}
