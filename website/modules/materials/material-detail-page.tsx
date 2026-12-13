"use client";

import { useEffect } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { ArrowLeft, BookOpen, Clock, Eye } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { LoadingSpinner } from "@/components/loading-spinner";
import { APP_ROUTES } from "@/constants/routes";
import { TEXT } from "@/constants/text";
import { materialService } from "@/services/material.service";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { MaterialsArticleCard } from "@/modules/materials/materials-article-card";
import { ResourceErrorFeedback, ResourceLoadingFeedback } from "@/modules/shared/resource-feedback";
import { DIFFICULTY_SLUG } from "@/types/difficulty";
import type { MaterialArticle } from "@/types/material";
import { ApiError } from "@/lib/api/error";

const difficultyStyles: Record<string, string> = {
  easy: "border-difficulty-1/25 bg-difficulty-1/10 text-difficulty-1",
  medium: "border-difficulty-2/25 bg-difficulty-2/10 text-difficulty-2",
  hard: "border-difficulty-3/25 bg-difficulty-3/10 text-difficulty-3",
};

export default function MaterialDetailPage() {
  const params = useParams();
  const id = typeof params.id === "string" ? params.id : "";
  const materialResource = useRetryableResource<MaterialArticle | null>({
    resetKey: id || "invalid-material-id",
    enabled: Boolean(id),
    initialData: null,
    load: (signal) => id ? materialService.getPublic(id, signal) : Promise.resolve(null),
  });
  const material = materialResource.data;
  const relatedResource = useRetryableResource<MaterialArticle[]>({
    resetKey: material?.id ?? "unresolved-material",
    enabled: Boolean(material),
    initialData: [],
    load: (signal) => material ? materialService.related(material.id, signal) : Promise.resolve([]),
  });

  useEffect(() => {
    if (!material) return;
    const controller = new AbortController();
    void materialService.recordView(material.id, controller.signal).catch(() => undefined);
    return () => controller.abort();
  }, [material?.id]);

  if (!id) return <MaterialNotFound />;
  if (materialResource.status === "loading") return <LoadingSpinner label={TEXT.MATERIALS.ARTICLE_LOADING} />;
  const notFound = materialResource.error instanceof ApiError && materialResource.error.status === 404;
  if (materialResource.status === "error" && !notFound) {
    return <div className="flex min-h-[60vh] max-w-2xl items-center">
      <ResourceErrorFeedback
        title={TEXT.MATERIALS.ARTICLE_LOAD_ERROR_TITLE}
        description={TEXT.MATERIALS.ARTICLE_LOAD_ERROR_DESCRIPTION}
        retryLabel={TEXT.MATERIALS.RETRY}
        onRetry={materialResource.retry}
      />
    </div>;
  }
  if (notFound || !material) return <MaterialNotFound />;

  const difficultyStyle = DIFFICULTY_SLUG[material.difficulty?.level ?? 2] ?? "medium";
  return (
    <div className="space-y-8 pb-16 sm:space-y-10 sm:pb-20">
      <Link href={APP_ROUTES.MATERIALS} className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" />{TEXT.MATERIALS.LIBRARY}
      </Link>
      <Card className="border-border/60 bg-card">
        <CardContent className="space-y-6 p-6 sm:p-8">
          <header className="space-y-3">
            <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
              <BookOpen className="size-4" aria-hidden="true" />
              <span>{TEXT.MATERIALS.ARTICLE}</span>
              {material.estimated_read_minutes > 0 ? <>
                <span aria-hidden="true">·</span>
                <span className="inline-flex items-center gap-1"><Clock className="size-3" aria-hidden="true" />{TEXT.MATERIALS.READ_MINUTES(material.estimated_read_minutes)}</span>
              </> : null}
              <span aria-hidden="true">·</span>
              <span className="inline-flex items-center gap-1"><Eye className="size-3" aria-hidden="true" />{TEXT.MATERIALS.VIEW_COUNT(material.view_count)}</span>
            </div>
            <h1 className="text-2xl font-bold text-foreground">{material.title}</h1>
            <div className="flex flex-wrap items-center gap-2">
              {material.difficulty ? <Badge variant="outline" className={`border px-2.5 py-0.5 text-xs font-medium ${difficultyStyles[difficultyStyle]}`}>
                {material.difficulty.name}
              </Badge> : null}
              {material.tags.map((tag) => <span key={tag.id} className="inline-flex rounded-md bg-muted px-2 py-0.5 text-[11px] font-medium text-muted-foreground">{tag.name}</span>)}
            </div>
            <p className="text-sm text-muted-foreground">{material.description}</p>
          </header>
          <div className="h-px bg-border/40" />
          <article className="prose prose-sm max-w-none text-foreground dark:prose-invert sm:prose-base" dangerouslySetInnerHTML={{ __html: material.sanitized_html ?? "" }} />
        </CardContent>
      </Card>
      <section className="space-y-3" aria-busy={relatedResource.status === "loading"} aria-labelledby="related-materials-heading">
        <h2 id="related-materials-heading" className="text-lg font-semibold">{TEXT.MATERIALS.RELATED_TITLE}</h2>
        {relatedResource.status === "loading" ? (
          <ResourceLoadingFeedback className="min-h-52" label={TEXT.MATERIALS.RELATED_LOADING} />
        ) : relatedResource.status === "error" ? (
          <ResourceErrorFeedback compact title={TEXT.MATERIALS.RELATED_LOAD_ERROR_TITLE} description={TEXT.MATERIALS.RELATED_LOAD_ERROR_DESCRIPTION} retryLabel={TEXT.MATERIALS.RETRY} onRetry={relatedResource.retry} />
        ) : relatedResource.data.length ? (
          <div className="grid gap-3 md:grid-cols-2">{relatedResource.data.map((item) => <MaterialsArticleCard key={item.id} article={item} />)}</div>
        ) : (
          <p className="rounded-xl border border-border bg-muted/20 px-4 py-6 text-center text-sm text-muted-foreground">{TEXT.MATERIALS.RELATED_EMPTY}</p>
        )}
      </section>
    </div>
  );
}

function MaterialNotFound() {
  return (
    <div className="flex min-h-[60vh] flex-col items-center justify-center gap-3 text-center">
      <h1 className="text-xl font-bold text-foreground">{TEXT.MATERIALS.NOT_FOUND}</h1>
      <p className="max-w-md text-sm text-muted-foreground">{TEXT.MATERIALS.NOT_FOUND_DESCRIPTION}</p>
      <Link href={APP_ROUTES.MATERIALS} className="mt-2 text-sm font-medium text-primary hover:underline">{TEXT.MATERIALS.BACK_TO_LIBRARY}</Link>
    </div>
  );
}
