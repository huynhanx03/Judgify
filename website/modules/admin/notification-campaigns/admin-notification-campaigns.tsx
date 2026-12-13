"use client";

import { useMemo, useState } from "react";
import { CalendarClock, CircleAlert, Eye, Megaphone, Plus, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { AUTHORIZATION_ACTION, AUTHORIZATION_RESOURCE } from "@/constants/authorization";
import { CAMPAIGN_LIMITS, CAMPAIGN_STATUS, CAMPAIGN_STATUSES } from "@/constants/notification-campaign";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { TEXT } from "@/constants/text";
import { useAuth } from "@/contexts/auth-context";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { ApiError } from "@/lib/api/error";
import { formatDateTime, formatNumber } from "@/lib/format";
import { campaignAudienceLabel } from "@/lib/notifications/campaign-presentation";
import { notify } from "@/lib/toast";
import { notificationCampaignService } from "@/services/notification-campaign.service";
import type { Cursor } from "@/types/api";
import type {
  CampaignCancelResult,
  CampaignListQuery,
  CampaignPage,
  CampaignScheduleResult,
  CampaignStatus,
  CreateCampaignInput,
  NotificationCampaign,
} from "@/types/notification-campaign";
import { CampaignCancelDialog } from "./campaign-cancel-dialog";
import { CampaignComposerDialog } from "./campaign-composer-dialog";
import { CampaignDetailSheet } from "./campaign-detail-sheet";
import { CampaignScheduleDialog } from "./campaign-schedule-dialog";
import { CampaignStatusBadge } from "./campaign-status";

type StatusFilter = CampaignStatus | "all";
const EMPTY_PAGE: CampaignPage = { items: [] };
const ALL_STATUSES = "all" as const;

function statusText(status: CampaignStatus) {
  switch (status) {
    case CAMPAIGN_STATUS.DRAFT:
      return ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.STATUS.DRAFT;
    case CAMPAIGN_STATUS.SCHEDULED:
      return ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.STATUS.SCHEDULED;
    case CAMPAIGN_STATUS.PUBLISHED:
      return ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.STATUS.PUBLISHED;
    case CAMPAIGN_STATUS.CANCELLED:
      return ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.STATUS.CANCELLED;
  }
}

function CampaignRow({
  campaign,
  onDetails,
  onEdit,
  onSchedule,
  onCancel,
}: {
  campaign: NotificationCampaign;
  onDetails(campaign: NotificationCampaign): void;
  onEdit(campaign: NotificationCampaign): void;
  onSchedule(campaign: NotificationCampaign): void;
  onCancel(campaign: NotificationCampaign): void;
}) {
  const currentVersion = campaign.current_version;
  return (
    <TableRow>
      <TableCell className="min-w-64">
        <p className="font-medium">{currentVersion.title}</p>
        <p className="mt-1 font-mono text-xs text-muted-foreground">{campaign.id}</p>
      </TableCell>
      <TableCell className="max-w-56 truncate text-sm">
        {campaignAudienceLabel({
          kind: currentVersion.audience_kind,
          ...(currentVersion.experiment_id
            ? {
                experiment_id: currentVersion.experiment_id,
                cohort: currentVersion.cohort,
                cohort_percent: currentVersion.cohort_percent,
              }
            : {}),
        })}
      </TableCell>
      <TableCell>
        <CampaignStatusBadge status={campaign.status} />
      </TableCell>
      <TableCell className="whitespace-nowrap text-xs">
        {campaign.scheduled_for
          ? formatDateTime(campaign.scheduled_for)
          : campaign.published_at
            ? formatDateTime(campaign.published_at)
            : formatDateTime(campaign.created_at)}
      </TableCell>
      <TableCell className="text-right tabular-nums">
        {formatNumber(campaign.stats.viewers)} / {formatNumber(campaign.stats.clickers)}
      </TableCell>
      <TableCell>
        <div className="flex justify-end gap-1">
          <Button type="button" variant="ghost" size="icon-sm" onClick={() => onDetails(campaign)} aria-label={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.VIEW_DETAILS_ARIA(currentVersion.title)}>
            <Eye className="size-4" aria-hidden="true" />
          </Button>
          {campaign.status === CAMPAIGN_STATUS.DRAFT ? (
            <>
              <Button type="button" variant="outline" size="sm" onClick={() => onEdit(campaign)}>
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.EDIT}
              </Button>
              <Button type="button" size="sm" onClick={() => onSchedule(campaign)}>
                <CalendarClock className="size-4" aria-hidden="true" />
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.REVIEW_ACTION}
              </Button>
            </>
          ) : campaign.status === CAMPAIGN_STATUS.SCHEDULED ? (
            <Button type="button" variant="destructive" size="sm" onClick={() => onCancel(campaign)}>
              {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_ACTION}
            </Button>
          ) : null}
        </div>
      </TableCell>
    </TableRow>
  );
}

export function AdminNotificationCampaigns() {
  const { authorizationRevision, can } = useAuth();
  const canCompose = can(
    AUTHORIZATION_RESOURCE.NOTIFICATION,
    AUTHORIZATION_ACTION.BROADCAST_ALL_ACTIVE,
  );
  const canReadInteractions = can(
    AUTHORIZATION_RESOURCE.NOTIFICATION,
    AUTHORIZATION_ACTION.READ_DELIVERY,
  );
  const [status, setStatus] = useState<StatusFilter>(ALL_STATUSES);
  const [pageIndex, setPageIndex] = useState(0);
  const [cursors, setCursors] = useState<Array<Cursor | undefined>>([undefined]);
  const [editing, setEditing] = useState<NotificationCampaign | null>(null);
  const [selected, setSelected] = useState<NotificationCampaign | null>(null);
  const [scheduling, setScheduling] = useState<NotificationCampaign | null>(null);
  const [cancelling, setCancelling] = useState<NotificationCampaign | null>(null);
  const [composerOpen, setComposerOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [mutationError, setMutationError] = useState<string | null>(null);
  const cursor = cursors[pageIndex];
  const query = useMemo<CampaignListQuery>(
    () => ({
      limit: CAMPAIGN_LIMITS.PAGE_SIZE,
      ...(status === ALL_STATUSES ? {} : { status }),
      ...(cursor ? { cursor } : {}),
    }),
    [cursor, status],
  );
  const campaignResource = useRetryableResource<CampaignPage | null>({
    resetKey: `${authorizationRevision}:${JSON.stringify(query)}`,
    initialData: null,
    keepPreviousData: true,
    load: (signal) => notificationCampaignService.find(query, signal),
    onSuccess: (result) => {
      if (!result) return;
      setCursors((current) => {
        const next = current.slice(0, pageIndex + 1);
        if (result.next_cursor && result.next_cursor !== cursor) {
          next[pageIndex + 1] = result.next_cursor;
        }
        return next;
      });
      setSelected((current) =>
        current ? result.items.find(({ id }) => id === current.id) ?? current : null,
      );
    },
  });
  const page = campaignResource.isPreviousData
    ? EMPTY_PAGE
    : campaignResource.data ?? EMPTY_PAGE;
  const availableStatuses = CAMPAIGN_STATUSES as CampaignStatus[];

  function resetPage(nextStatus: StatusFilter) {
    setStatus(nextStatus);
    setCursors([undefined]);
    setPageIndex(0);
  }

  async function save(input: CreateCampaignInput) {
    setPending(true);
    setMutationError(null);
    try {
      const saved = editing
        ? await notificationCampaignService.update(editing.id, {
            ...input,
            expected_version: editing.version,
          })
        : await notificationCampaignService.create(input);
      setComposerOpen(false);
      setEditing(null);
      setSelected(saved);
      notify.success(
        editing
          ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.UPDATE_SUCCESS
          : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CREATE_SUCCESS,
      );
      campaignResource.retry();
    } catch (error) {
      const conflict = error instanceof ApiError && error.status === 409;
      setMutationError(
        conflict
          ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CONFLICT
          : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SAVE_ERROR,
      );
      if (conflict) campaignResource.retry();
      throw error;
    } finally {
      setPending(false);
    }
  }

  function onScheduled(result: CampaignScheduleResult) {
    setScheduling(null);
    setSelected(result.campaign);
    campaignResource.retry();
    notify.success(ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_SUCCESS);
  }

  async function schedule(input: Parameters<typeof notificationCampaignService.schedule>[1]) {
    if (!scheduling) throw new Error("campaign is not selected");
    setPending(true);
    try {
      return await notificationCampaignService.schedule(scheduling.id, input);
    } finally {
      setPending(false);
    }
  }

  function onCancelled(result: CampaignCancelResult) {
    setCancelling(null);
    setSelected(result.campaign);
    campaignResource.retry();
    notify.success(ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_SUCCESS);
  }

  async function cancel(campaign: NotificationCampaign) {
    setPending(true);
    try {
      return await notificationCampaignService.cancel(campaign.id, campaign.version);
    } finally {
      setPending(false);
    }
  }

  const loading = campaignResource.status === "loading" && !campaignResource.data;
  const errors = campaignResource.status === "error";

  return (
    <section className="mx-auto w-full max-w-[100rem] space-y-6" aria-label={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.TITLE}>
      <PageHeader
        icon={Megaphone}
        eyebrow={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.EYEBROW}
        title={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.TITLE}
        description={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SUBTITLE}
        actions={
          <div className="flex gap-2">
            <Button type="button" variant="outline" onClick={campaignResource.retry} disabled={campaignResource.status === "loading"}>
              <RefreshCw className="size-4" aria-hidden="true" />
              {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.REFRESH}
            </Button>
            {canCompose ? (
              <Button type="button" onClick={() => { setEditing(null); setMutationError(null); setComposerOpen(true); }}>
                <Plus className="size-4" aria-hidden="true" />
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CREATE}
              </Button>
            ) : null}
          </div>
        }
      />

      <Card>
        <CardHeader>
          <CardTitle>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.FILTERS_TITLE}</CardTitle>
          <CardDescription>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.FILTERS_DESCRIPTION}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap items-end justify-between gap-4">
          <div className="space-y-2">
            <label className="text-sm font-medium" htmlFor="campaign-status-filter">
              {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.STATUS_LABEL}
            </label>
            <Select value={String(status)} onValueChange={(value) => resetPage(value === ALL_STATUSES ? ALL_STATUSES : Number(value) as CampaignStatus)}>
              <SelectTrigger id="campaign-status-filter" className="w-56">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL_STATUSES}>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.ALL_STATUSES}</SelectItem>
                {availableStatuses.map((value) => (
                  <SelectItem key={value} value={String(value)}>{statusText(value)}</SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="text-right text-sm text-muted-foreground">
            <p>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.VIEWS} / {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.CLICKS}</p>
          </div>
        </CardContent>
      </Card>

      {loading ? (
        <Card><CardContent className="p-8 text-center text-sm text-muted-foreground">{TEXT.COMMON.LOADING}</CardContent></Card>
      ) : errors && !campaignResource.data ? (
        <Card className="border-destructive/30"><CardContent className="flex items-center justify-between gap-4 p-6" role="alert">
          <span className="flex items-center gap-2 text-sm"><CircleAlert className="size-4 text-destructive" aria-hidden="true" />{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.LOAD_ERROR_DESCRIPTION}</span>
          <Button type="button" variant="outline" onClick={campaignResource.retry}>{TEXT.COMMON.RETRY}</Button>
        </CardContent></Card>
      ) : (
        <Card className="overflow-hidden">
          <CardHeader>
            <CardTitle>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.LIST_TITLE}</CardTitle>
            <CardDescription>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.LIST_COUNT(page.items.length)}</CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            {page.items.length ? (
              <Table aria-label={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.TABLE_LABEL}>
                <TableHeader><TableRow>
                  <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COLUMN_CAMPAIGN}</TableHead>
                  <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COLUMN_AUDIENCE}</TableHead>
                  <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COLUMN_STATUS}</TableHead>
                  <TableHead>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COLUMN_TIMING}</TableHead>
                  <TableHead className="text-right">{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.VIEWS} / {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.DETAIL.CLICKS}</TableHead>
                  <TableHead className="text-right">{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COLUMN_ACTIONS}</TableHead>
                </TableRow></TableHeader>
                <TableBody>{page.items.map((campaign) => (
                  <CampaignRow
                    key={campaign.id}
                    campaign={campaign}
                    onDetails={setSelected}
                    onEdit={(value) => { setEditing(value); setMutationError(null); setComposerOpen(true); }}
                    onSchedule={setScheduling}
                    onCancel={setCancelling}
                  />
                ))}</TableBody>
              </Table>
            ) : (
              <div className="p-10 text-center">
                <Megaphone className="mx-auto size-8 text-muted-foreground" aria-hidden="true" />
                <h2 className="mt-3 font-semibold">{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.EMPTY_TITLE}</h2>
                <p className="mt-1 text-sm text-muted-foreground">{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.EMPTY_DESCRIPTION}</p>
              </div>
            )}
            <div className="flex items-center justify-between border-t border-border p-3">
              <Button type="button" variant="outline" disabled={campaignResource.status === "loading" || pageIndex === 0} onClick={() => { setSelected(null); setPageIndex((index) => Math.max(0, index - 1)); }}>
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.PREVIOUS_PAGE}
              </Button>
              <span className="text-sm text-muted-foreground">{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.PAGE_NUMBER(pageIndex + 1)}</span>
              <Button type="button" variant="outline" disabled={campaignResource.status === "loading" || !page.next_cursor} onClick={() => {
                if (!page.next_cursor) return;
                const next = cursors.slice(0, pageIndex + 1);
                next[pageIndex + 1] = page.next_cursor;
                setCursors(next);
                setPageIndex((index) => index + 1);
                setSelected(null);
              }}>
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.NEXT_PAGE}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      <CampaignComposerDialog
        key={`${editing?.id ?? "create"}:${editing?.version ?? 0}`}
        open={composerOpen}
        campaign={editing}
        pending={pending}
        error={mutationError}
        onOpenChange={(open) => { if (!pending && !open) { setComposerOpen(false); setEditing(null); } }}
        onSave={save}
      />
      <CampaignScheduleDialog
        campaign={scheduling}
        pending={pending}
        onClose={() => setScheduling(null)}
        onSchedule={schedule}
        onScheduled={onScheduled}
      />
      <CampaignCancelDialog
        campaign={cancelling}
        pending={pending}
        onClose={() => setCancelling(null)}
        onCancel={cancel}
        onCancelled={onCancelled}
      />
      <CampaignDetailSheet
        campaign={selected}
        canReadInteractions={canReadInteractions}
        onClose={() => setSelected(null)}
        onEdit={(value) => { setSelected(null); setEditing(value); setMutationError(null); setComposerOpen(true); }}
        onSchedule={(value) => { setSelected(null); setScheduling(value); }}
        onCancel={(value) => { setSelected(null); setCancelling(value); }}
      />
    </section>
  );
}
