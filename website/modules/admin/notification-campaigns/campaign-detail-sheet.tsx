"use client";

import { useMemo, useState } from "react";
import { CalendarClock, Eye, FilePenLine, MousePointer2, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  CAMPAIGN_INTERACTION,
  CAMPAIGN_LIMITS,
  CAMPAIGN_STATUS,
} from "@/constants/notification-campaign";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { TEXT } from "@/constants/text";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { formatDateTime, formatNumber } from "@/lib/format";
import { campaignAudienceLabel } from "@/lib/notifications/campaign-presentation";
import { notificationCampaignService } from "@/services/notification-campaign.service";
import { MarkdownRenderer } from "@/modules/shared/markdown-renderer";
import type {
  CampaignInteractionListQuery,
  CampaignInteractionPage,
  CampaignInteractionType,
  NotificationCampaign,
} from "@/types/notification-campaign";
import { CampaignStatusBadge } from "./campaign-status";

interface CampaignDetailSheetProps {
  campaign: NotificationCampaign | null;
  canReadInteractions: boolean;
  onClose(): void;
  onEdit(campaign: NotificationCampaign): void;
  onSchedule(campaign: NotificationCampaign): void;
  onCancel(campaign: NotificationCampaign): void;
}

const EMPTY_PAGE: CampaignInteractionPage = { items: [] };

export function CampaignDetailSheet({
  campaign,
  canReadInteractions,
  onClose,
  onEdit,
  onSchedule,
  onCancel,
}: CampaignDetailSheetProps) {
  const [interactionType, setInteractionType] = useState<"all" | CampaignInteractionType>("all");
  const query = useMemo<CampaignInteractionListQuery>(
    () => ({
      limit: CAMPAIGN_LIMITS.PAGE_SIZE,
      ...(interactionType === "all" ? {} : { type: interactionType }),
    }),
    [interactionType],
  );
  const interactions = useRetryableResource<CampaignInteractionPage | null>({
    resetKey: `${campaign?.id ?? "closed"}:${JSON.stringify(query)}`,
    enabled: Boolean(campaign && canReadInteractions),
    initialData: null,
    keepPreviousData: true,
    load: (signal) =>
      notificationCampaignService.interactions(campaign!.id, query, signal),
  });
  const page = interactions.data ?? EMPTY_PAGE;
  const currentVersion = campaign?.current_version;
  const canEdit = campaign?.status === CAMPAIGN_STATUS.DRAFT;
  const canSchedule = campaign?.status === CAMPAIGN_STATUS.DRAFT;
  const canCancel = campaign?.status === CAMPAIGN_STATUS.SCHEDULED;

  return (
    <Sheet open={Boolean(campaign)} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
        {campaign && currentVersion ? (
          <>
            <SheetHeader>
              <div className="flex items-center gap-2">
                <CampaignStatusBadge status={campaign.status} />
                <Badge variant="outline">
                  {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.VERSION(currentVersion.number)}
                </Badge>
              </div>
              <SheetTitle>{currentVersion.title}</SheetTitle>
              <SheetDescription>
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.DESCRIPTION}
              </SheetDescription>
            </SheetHeader>

            <div className="space-y-6 px-4 pb-6">
              <div className="grid gap-3 sm:grid-cols-2">
                <div className="rounded-xl border border-border p-4">
                  <div className="flex items-center gap-2 text-sm text-muted-foreground">
                    <Eye className="size-4" aria-hidden="true" />
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.VIEWS}
                  </div>
                  <p className="mt-2 text-2xl font-semibold tabular-nums">
                    {formatNumber(campaign.stats.viewers)}
                  </p>
                </div>
                <div className="rounded-xl border border-border p-4">
                  <div className="flex items-center gap-2 text-sm text-muted-foreground">
                    <MousePointer2 className="size-4" aria-hidden="true" />
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.CLICKS}
                  </div>
                  <p className="mt-2 text-2xl font-semibold tabular-nums">
                    {formatNumber(campaign.stats.clickers)}
                  </p>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border p-4 text-sm">
                <span>{campaignAudienceLabel({
                  kind: currentVersion.audience_kind,
                  ...(currentVersion.experiment_id
                    ? {
                        experiment_id: currentVersion.experiment_id,
                        cohort: currentVersion.cohort,
                        cohort_percent: currentVersion.cohort_percent,
                      }
                    : {}),
                })}</span>
                <span className="flex items-center gap-1 text-xs text-muted-foreground">
                  <CalendarClock className="size-3.5" aria-hidden="true" />
                  {campaign.scheduled_for
                    ? formatDateTime(campaign.scheduled_for)
                    : formatDateTime(campaign.created_at)}
                </span>
              </div>

              <section className="space-y-2">
                <h3 className="text-sm font-semibold">
                  {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.CONTENT}
                </h3>
                <div className="rounded-xl border border-border p-4">
                  <MarkdownRenderer content={currentVersion.body_markdown} />
                </div>
                {currentVersion.action_path ? (
                  <p className="text-xs text-muted-foreground">
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.ACTION_PATH}: {currentVersion.action_path}
                  </p>
                ) : null}
              </section>

              {canReadInteractions ? (
                <section className="space-y-3">
                  <div className="flex flex-wrap items-end justify-between gap-3">
                    <div>
                      <h3 className="text-sm font-semibold">
                        {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.INTERACTIONS}
                      </h3>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.DESCRIPTION}
                      </p>
                    </div>
                    <Select
                      value={String(interactionType)}
                      onValueChange={(value) =>
                        setInteractionType(value === "all" ? "all" : Number(value) as CampaignInteractionType)
                      }
                    >
                      <SelectTrigger className="w-36" aria-label={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.INTERACTION_TYPE}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="all">{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.ALL_STATUSES}</SelectItem>
                        <SelectItem value={String(CAMPAIGN_INTERACTION.VIEW)}>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.VIEW}</SelectItem>
                        <SelectItem value={String(CAMPAIGN_INTERACTION.CLICK)}>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.CLICK}</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  {interactions.status === "error" ? (
                    <div className="flex items-center justify-between rounded-lg border border-destructive/30 p-3 text-sm" role="alert">
                      {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.LOAD_ERROR}
                      <Button type="button" variant="ghost" size="icon-sm" onClick={interactions.retry}>
                        <RefreshCw className="size-4" aria-hidden="true" />
                      </Button>
                    </div>
                  ) : page.items.length ? (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.INTERACTION_TYPE}</TableHead>
                          <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.INTERACTIONS}</TableHead>
                          <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CREATED_AT}</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {page.items.map((interaction) => (
                          <TableRow key={`${interaction.user_id}:${interaction.type}`}>
                            <TableCell>{interaction.type === CAMPAIGN_INTERACTION.CLICK
                              ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.CLICK
                              : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.VIEW}</TableCell>
                            <TableCell className="font-mono text-xs">{interaction.user_id}</TableCell>
                            <TableCell className="text-xs">{formatDateTime(interaction.occurred_at)}</TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  ) : (
                    <p className="rounded-lg border border-border p-4 text-sm text-muted-foreground">
                      {interactions.status === "loading"
                        ? TEXT.COMMON.LOADING
                        : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.EMPTY}
                    </p>
                  )}
                </section>
              ) : null}

              <div className="flex flex-wrap justify-end gap-2 border-t border-border pt-4">
                {canEdit ? (
                  <Button type="button" variant="outline" onClick={() => onEdit(campaign)}>
                    <FilePenLine className="size-4" aria-hidden="true" />
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.EDIT}
                  </Button>
                ) : null}
                {canSchedule ? (
                  <Button type="button" onClick={() => onSchedule(campaign)}>
                    <CalendarClock className="size-4" aria-hidden="true" />
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.TITLE}
                  </Button>
                ) : null}
                {canCancel ? (
                  <Button type="button" variant="destructive" onClick={() => onCancel(campaign)}>
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_ACTION}
                  </Button>
                ) : null}
              </div>
            </div>
          </>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}
