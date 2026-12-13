"use client";

import { type FormEvent, useState } from "react";
import { CalendarClock } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { isoDateTimeSchema } from "@/lib/api/contracts";
import type {
  CampaignScheduleResult,
  NotificationCampaign,
  ScheduleCampaignInput,
} from "@/types/notification-campaign";

interface CampaignScheduleDialogProps {
  campaign: NotificationCampaign | null;
  pending: boolean;
  onClose(): void;
  onSchedule(input: ScheduleCampaignInput): Promise<CampaignScheduleResult>;
  onScheduled(result: CampaignScheduleResult): void;
}

export function CampaignScheduleDialog({
  campaign,
  pending,
  onClose,
  onSchedule,
  onScheduled,
}: CampaignScheduleDialogProps) {
  const [scheduledFor, setScheduledFor] = useState("");
  const [error, setError] = useState<string | null>(null);

  if (!campaign) return null;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!campaign) return;
    setError(null);
    const timestamp = scheduledFor ? new Date(scheduledFor) : null;
    if (timestamp && (!Number.isFinite(timestamp.getTime()) || timestamp <= new Date())) {
      setError(ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.REVIEW.SCHEDULE_INVALID);
      return;
    }
    try {
      const result = await onSchedule({
        expected_version: campaign.version,
        ...(timestamp
          ? { scheduled_for: isoDateTimeSchema.parse(timestamp.toISOString()) }
          : {}),
      });
      onScheduled(result);
      onClose();
    } catch {
      setError(ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.ERROR);
    }
  }

  return (
    <Dialog open={Boolean(campaign)} onOpenChange={(open) => !open && !pending && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <CalendarClock className="size-5 text-primary" aria-hidden="true" />
          <DialogTitle>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.TITLE}</DialogTitle>
          <DialogDescription>
            {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.DESCRIPTION}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="campaign-scheduled-for">
              {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.SCHEDULED_FOR}
            </Label>
            <Input
              id="campaign-scheduled-for"
              type="datetime-local"
              value={scheduledFor}
              disabled={pending}
              onChange={(event) => setScheduledFor(event.target.value)}
            />
          </div>
          {error ? <p className="text-sm text-destructive" role="alert">{error}</p> : null}
          <DialogFooter>
            <Button type="button" variant="outline" disabled={pending} onClick={onClose}>
              {TEXT.COMMON.CANCEL}
            </Button>
            <Button type="submit" disabled={pending}>
              {pending
                ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.PENDING
                : scheduledFor
                  ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.CONFIRM
                  : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.SCHEDULE_DIALOG.SEND_NOW}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
