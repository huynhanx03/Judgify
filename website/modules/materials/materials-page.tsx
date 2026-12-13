"use client";

import { useMemo, useState } from "react";
import { Loader2 } from "lucide-react";
import { PublicPageLead } from "@/components/public-page-lead";
import { useCursorFeed } from "@/hooks/use-cursor-feed";
import { useDebouncedValue } from "@/hooks/use-debounced-value";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { MATERIAL_DISCOVERY } from "@/constants/material";
import { TEXT } from "@/constants/text";
import { materialService } from "@/services/material.service";
import { difficultyService } from "@/services/difficulty.service";
import { tagService } from "@/services/tag.service";
import { MaterialsArticleCard } from "@/modules/materials/materials-article-card";
import { MaterialsDifficultyFilter } from "@/modules/materials/materials-difficulty-filter";
import { MaterialsSearchBar } from "@/modules/materials/materials-search-bar";
import {
  ResourceErrorFeedback,
  ResourceLoadingFeedback,
} from "@/modules/shared/resource-feedback";
import type { MaterialArticle, MaterialSearchRequest } from "@/types/material";
import type { DifficultyResponse } from "@/types/difficulty";
import type { EntityID } from "@/types/api";
import type { Tag } from "@/types/tag";

export default function MaterialsPage() {
  const [activeTag, setActiveTag] = useState<EntityID | null>(null);
  const [activeDifficulty, setActiveDifficulty] = useState<EntityID | null>(null);
  const [search, setSearch] = useState("");
  const debouncedSearch = useDebouncedValue(search.trim(), MATERIAL_DISCOVERY.SEARCH_DEBOUNCE_MS);
  const tagsResource = useRetryableResource<Tag[]>({
    resetKey: "shared-tags",
    initialData: [],
    keepPreviousData: true,
    load: (signal) => tagService.getAll(signal),
    onSuccess: (tags) => setActiveTag((current) =>
      current && !tags.some((tag) => tag.id === current) ? null : current,
    ),
  });
  const difficultiesResource = useRetryableResource<DifficultyResponse[]>({
    resetKey: "shared-difficulties",
    initialData: [],
    keepPreviousData: true,
    load: (signal) => difficultyService.getAll(signal),
    onSuccess: (items) => setActiveDifficulty((current) =>
      current && !items.some((item) => item.id === current) ? null : current,
    ),
  });
  const query = useMemo<MaterialSearchRequest>(() => ({
    ...(activeTag ? { tag_ids: [activeTag] } : {}),
    ...(activeDifficulty ? { difficulty_id: activeDifficulty } : {}),
    ...(debouncedSearch ? { text: debouncedSearch } : {}),
    limit: MATERIAL_DISCOVERY.PAGE_SIZE,
  }), [activeDifficulty, activeTag, debouncedSearch]);
  const queryKey = useMemo(() => JSON.stringify(query), [query]);
  const feed = useCursorFeed<MaterialArticle>({
    resetKey: queryKey,
    load: async (cursor, signal) => {
      const page = await materialService.findForPublic({ ...query, ...(cursor ? { cursor } : {}) }, signal);
      return { items: page.records, next_cursor: page.next_cursor };
    },
    keyOf: (item) => item.id,
  });
  const currentFeed = feed.dataKey === queryKey;
  const articles = currentFeed ? feed.items : [];
  const status = currentFeed ? feed.status : "loading";
  const busy = status === "loading" || status === "refreshing" || status === "loading_more";
  const searchPending = search.trim() !== debouncedSearch;

  return (
    <div className="space-y-10 pb-16 motion-safe:animate-in motion-safe:fade-in sm:space-y-12 sm:pb-20">
      <PublicPageLead
        art="materials"
        eyebrow={TEXT.MATERIALS.EYEBROW}
        title={TEXT.NAV.MATERIALS}
        description={TEXT.MATERIALS.HERO_DESCRIPTION}
      />
      <section className="space-y-5" aria-labelledby="materials-results-heading">
        <h2 id="materials-results-heading" className="text-lg font-bold text-foreground">
          {TEXT.MATERIALS.ALL_ARTICLES}
        </h2>
        <div className="space-y-3">
          <MaterialsSearchBar
            value={search}
            onChange={(value) => setSearch(value.slice(0, MATERIAL_DISCOVERY.MAXIMUM_SEARCH_CHARACTERS))}
            resultCount={articles.length}
          />
          <MaterialsDifficultyFilter
            difficulties={difficultiesResource.data}
            active={activeDifficulty}
            onChange={setActiveDifficulty}
            loading={difficultiesResource.status === "loading"}
            available={difficultiesResource.status !== "error" || difficultiesResource.data.length > 0}
          />
          {tagsResource.data.length > 0 ? (
            <div className="flex flex-wrap items-center gap-2" role="group" aria-label={TEXT.MATERIALS.TAGS}>
              <button
                type="button"
                aria-pressed={activeTag === null}
                onClick={() => setActiveTag(null)}
                className={`min-h-10 rounded-lg px-3 text-xs font-medium ${activeTag === null ? "bg-foreground text-background" : "text-muted-foreground hover:bg-muted"}`}
              >
                {TEXT.MATERIALS.ALL}
              </button>
              {tagsResource.data.map((tag) => (
                <button
                  key={tag.id}
                  type="button"
                  aria-pressed={activeTag === tag.id}
                  onClick={() => setActiveTag(tag.id)}
                  className={`min-h-10 rounded-lg border px-3 text-xs font-medium ${activeTag === tag.id ? "border-primary bg-primary/10 text-primary" : "border-border text-muted-foreground hover:bg-muted"}`}
                >
                  {tag.name}
                </button>
              ))}
            </div>
          ) : null}
        </div>
        <div className="space-y-3" aria-busy={busy}>
          {status === "refreshing" || searchPending ? (
            <p className="flex items-center gap-2 text-xs text-muted-foreground" role="status">
              <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden="true" />
              {TEXT.MATERIALS.ARTICLES_REFRESHING}
            </p>
          ) : null}
          {status === "loading" ? (
            <ResourceLoadingFeedback bare className="min-h-52" label={TEXT.MATERIALS.ARTICLES_LOADING} />
          ) : status === "error" && articles.length === 0 ? (
            <ResourceErrorFeedback
              title={TEXT.MATERIALS.ARTICLE_LOAD_ERROR_TITLE}
              description={TEXT.MATERIALS.ARTICLE_LOAD_ERROR_DESCRIPTION}
              retryLabel={TEXT.MATERIALS.RETRY}
              onRetry={feed.reload}
            />
          ) : articles.length === 0 ? (
            <p className="rounded-xl border border-border bg-muted/20 px-4 py-8 text-center text-sm text-muted-foreground">
              {TEXT.MATERIALS.EMPTY}. {TEXT.MATERIALS.EMPTY_DESCRIPTION}
            </p>
          ) : (
            <div className="grid gap-3 md:grid-cols-2">
              {articles.map((article) => <MaterialsArticleCard key={article.id} article={article} />)}
            </div>
          )}
          {feed.hasMore ? (
            <button
              type="button"
              onClick={() => void feed.loadMore()}
              disabled={status === "loading_more"}
              className="min-h-11 rounded-lg border border-border px-4 text-sm font-medium text-foreground hover:bg-muted disabled:opacity-60"
            >
              {status === "loading_more" ? TEXT.MATERIALS.ARTICLES_LOADING_MORE : TEXT.MATERIALS.ARTICLES_LOAD_MORE}
            </button>
          ) : null}
        </div>
      </section>
    </div>
  );
}
