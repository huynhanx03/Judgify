"use client";

import Link from "next/link";
import { ExternalLink, Megaphone } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { CAMPAIGN_INTERACTION } from "@/constants/notification-campaign";
import { TEXT } from "@/constants/text";
import { notificationCampaignService } from "@/services/notification-campaign.service";
import type { Notification } from "@/types/notification";

interface NotificationCampaignDialogProps {
  open: boolean;
  notification: Notification;
  onOpenChange(open: boolean): void;
}

export function NotificationCampaignDialog({
  open,
  notification,
  onOpenChange,
}: NotificationCampaignDialogProps) {
  const recordClick = () => {
    if (notification.kind === 1) {
      void notificationCampaignService
        .recordInteraction(notification.id, CAMPAIGN_INTERACTION.CLICK)
        .catch(() => undefined);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="grid max-h-[calc(100dvh-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden p-0 sm:max-w-3xl">
        <DialogHeader className="border-b border-border px-5 py-5 pr-12 sm:px-7">
          <div className="mb-1 flex size-11 items-center justify-center rounded-xl bg-info/10 text-info">
            <Megaphone className="size-5" aria-hidden="true" />
          </div>
          <DialogTitle>
            {notification.title ?? TEXT.NOTIFICATION.CAMPAIGN.DIALOG_TITLE}
          </DialogTitle>
          <DialogDescription>
            {TEXT.NOTIFICATION.CAMPAIGN.DIALOG_DESCRIPTION}
          </DialogDescription>
        </DialogHeader>

        <div className="min-h-0 overflow-y-auto px-5 py-5 sm:px-7 sm:py-6">
          <article
            className="prose max-w-none dark:prose-invert"
            dangerouslySetInnerHTML={{ __html: notification.sanitized_html ?? "" }}
          />
        </div>

        <DialogFooter className="border-t border-border bg-background/95 px-5 py-4 sm:px-7">
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {TEXT.COMMON.CLOSE}
          </Button>
          {notification.action_path ? (
            <Button render={<Link href={notification.action_path} onClick={recordClick} />}>
              <ExternalLink className="size-4" aria-hidden="true" />
              {TEXT.NOTIFICATION.OPEN_ACTION}
            </Button>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
