"use client";

import { useState } from "react";
import dynamic from "next/dynamic";
import {
  ArrowDown,
  ArrowUp,
  Search,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  ARENA_POLICY,
  ARENA_SORT_DIRECTION,
  ARENA_SORT_FIELD,
} from "@/constants/arena";
import { TEXT } from "@/constants/text";
import type { UseArenaFiltersReturn } from "@/modules/arena/hooks/use-arena-filters";
import type { DifficultyResponse } from "@/types/difficulty";
import type { Tag } from "@/types/tag";

const ArenaFilterDialog = dynamic(
  () =>
    import("@/modules/arena/components/arena-filter-dialog").then(
      (module) => module.ArenaFilterDialog,
    ),
  { ssr: false },
);

interface ArenaFilterBarProps {
  filters: UseArenaFiltersReturn;
  tags: Tag[];
  difficulties: DifficultyResponse[];
  referenceDataLoading: boolean;
  difficultyFilterAvailable: boolean;
  tagFilterAvailable: boolean;
}

export function ArenaFilterBar({
  filters,
  tags,
  difficulties,
  referenceDataLoading,
  difficultyFilterAvailable,
  tagFilterAvailable,
}: ArenaFilterBarProps) {
  const {
    searchTerm,
    setSearchTerm,
    difficultyFilter,
    setDifficultyFilter,
    tagFilters,
    removeTag,
    sortField,
    setSort,
    sortDirection,
    clearAll,
    hasActiveFilters,
  } = filters;
  const activeFilterCount =
    (difficultyFilter !== null ? 1 : 0) +
    tagFilters.length +
    (sortField !== ARENA_SORT_FIELD.NONE ? 1 : 0);
  const [filterDialogRequested, setFilterDialogRequested] = useState(false);
  const [filterDialogOpen, setFilterDialogOpen] = useState(false);

  const openFilterDialog = () => {
    setFilterDialogRequested(true);
    setFilterDialogOpen(true);
  };

  return (
    <section
      className="flex flex-col gap-3"
      aria-label={TEXT.ARENA.FILTER_TITLE}
    >
      <div className="flex items-center justify-between gap-2 sm:gap-3">
        <div className="group relative min-w-0 flex-1">
          <label htmlFor="arena-problem-search" className="sr-only">
            {TEXT.ARENA.SEARCH_LABEL}
          </label>
          <Search
            className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground transition-colors group-focus-within:text-primary"
            aria-hidden="true"
          />
          <Input
            id="arena-problem-search"
            type="search"
            placeholder={TEXT.ARENA.SEARCH_PLACEHOLDER}
            value={searchTerm}
            maxLength={ARENA_POLICY.MAXIMUM_SEARCH_CHARACTERS}
            onChange={(event) => setSearchTerm(event.target.value)}
            className="h-11 w-full rounded-xl border-border bg-surface-sunken/50 pl-9 pr-3 text-base shadow-none transition-colors focus-visible:bg-surface"
          />
        </div>

        <Button
          type="button"
          variant="outline"
          aria-label={TEXT.ARENA.FILTER_TITLE}
          aria-haspopup="dialog"
          aria-expanded={filterDialogOpen}
          className="h-11 shrink-0 gap-2 rounded-xl px-3 sm:px-4"
          onClick={openFilterDialog}
        >
          <SlidersHorizontal className="size-4" aria-hidden="true" />
          <span className="hidden font-medium sm:inline">
            {TEXT.ARENA.FILTER_TITLE}
          </span>
          {activeFilterCount > 0 ? (
            <Badge className="ml-0.5 flex size-5 items-center justify-center rounded-full p-0 text-[11px]">
              {activeFilterCount}
            </Badge>
          ) : null}
        </Button>
        {filterDialogRequested ? (
          <ArenaFilterDialog
            open={filterDialogOpen}
            onOpenChange={setFilterDialogOpen}
            filters={filters}
            tags={tags}
            difficulties={difficulties}
            referenceDataLoading={referenceDataLoading}
            difficultyFilterAvailable={difficultyFilterAvailable}
            tagFilterAvailable={tagFilterAvailable}
          />
        ) : null}
      </div>

      {hasActiveFilters ? (
        <div className="flex flex-wrap items-center gap-2 px-1 motion-safe:animate-in motion-safe:slide-in-from-top-1">
          <span className="mr-1 text-xs font-medium text-muted-foreground">
            {TEXT.ARENA.ACTIVE_FILTERS}
          </span>

          {difficultyFilter !== null ? (
            <button
              type="button"
              className="inline-flex min-h-11 items-center gap-1.5 rounded-full border border-border bg-surface px-3 text-xs font-medium outline-none transition-colors hover:border-destructive/30 hover:bg-destructive/10 hover:text-destructive focus-visible:ring-3 focus-visible:ring-ring/50"
              onClick={() => setDifficultyFilter(null)}
            >
              {TEXT.ARENA.DIFFICULTY}:{" "}
              {difficulties.find(
                (difficulty) => difficulty.id === difficultyFilter,
              )?.name ?? TEXT.COMMON.UNKNOWN}
              <X className="size-3" aria-hidden="true" />
            </button>
          ) : null}

          {tagFilters.map((id) => {
            const tagName =
              tags.find((candidate) => candidate.id === id)?.name ??
              TEXT.COMMON.UNKNOWN;
            return (
              <button
                key={id}
                type="button"
                className="inline-flex min-h-11 items-center gap-1.5 rounded-full border border-border bg-surface px-3 text-xs font-medium outline-none transition-colors hover:border-destructive/30 hover:bg-destructive/10 hover:text-destructive focus-visible:ring-3 focus-visible:ring-ring/50"
                onClick={() => removeTag(id)}
              >
                {tagName}
                <X className="size-3" aria-hidden="true" />
              </button>
            );
          })}

          {sortField !== ARENA_SORT_FIELD.NONE ? (
            <button
              type="button"
              className="inline-flex min-h-11 items-center gap-1.5 rounded-full border border-primary/30 bg-primary/5 px-3 text-xs font-medium text-primary outline-none transition-colors hover:border-destructive/30 hover:bg-destructive/10 hover:text-destructive focus-visible:ring-3 focus-visible:ring-ring/50"
              onClick={() => setSort(ARENA_SORT_FIELD.NONE)}
            >
              {TEXT.ARENA.SORT_TITLE}:{" "}
              {sortField === ARENA_SORT_FIELD.ACCEPTANCE
                ? TEXT.ARENA.SORT_ACCEPTANCE
                : TEXT.ARENA.SORT_SOLVED}
              {sortDirection === ARENA_SORT_DIRECTION.DESCENDING ? (
                <ArrowDown className="size-3" aria-hidden="true" />
              ) : (
                <ArrowUp className="size-3" aria-hidden="true" />
              )}
              <X className="size-3" aria-hidden="true" />
            </button>
          ) : null}

          <button
            type="button"
            onClick={clearAll}
            className="min-h-11 rounded-lg px-2 text-xs font-medium text-muted-foreground outline-none transition-colors hover:text-primary focus-visible:ring-3 focus-visible:ring-ring/50"
          >
            {TEXT.ARENA.CLEAR_ALL}
          </button>
        </div>
      ) : null}
    </section>
  );
}
