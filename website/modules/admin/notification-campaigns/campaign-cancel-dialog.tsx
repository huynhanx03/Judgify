"use client";

import { useState } from "react";
import { Ban } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import type {
  CampaignCancelResult,
  NotificationCampaign,
} from "@/types/notification-campaign";

interface CampaignCancelDialogProps {
  campaign: NotificationCampaign | null;
  pending: boolean;
  onClose(): void;
  onCancel(campaign: NotificationCampaign): Promise<CampaignCancelResult>;
  onCancelled(result: CampaignCancelResult): void;
}

export function CampaignCancelDialog({
  campaign,
  pending,
  onClose,
  onCancel,
  onCancelled,
}: CampaignCancelDialogProps) {
  const [error, setError] = useState<string | null>(null);

  async function confirm() {
    if (!campaign) return;
    setError(null);
    try {
      const result = await onCancel(campaign);
      onCancelled(result);
      onClose();
    } catch {
      setError(ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_DIALOG.ERROR);
    }
  }

  return (
    <Dialog open={Boolean(campaign)} onOpenChange={(open) => !open && !pending && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <Ban className="size-5 text-destructive" aria-hidden="true" />
          <DialogTitle>{ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_DIALOG.TITLE}</DialogTitle>
          <DialogDescription>
            {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_DIALOG.DESCRIPTION}
          </DialogDescription>
        </DialogHeader>
        {error ? <p className="text-sm text-destructive" role="alert">{error}</p> : null}
        <DialogFooter>
          <Button type="button" variant="outline" disabled={pending} onClick={onClose}>
            {TEXT.COMMON.CANCEL}
          </Button>
          <Button type="button" variant="destructive" disabled={pending || !campaign} onClick={() => void confirm()}>
            {pending
              ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_DIALOG.PENDING
              : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.CANCEL_DIALOG.CONFIRM}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
