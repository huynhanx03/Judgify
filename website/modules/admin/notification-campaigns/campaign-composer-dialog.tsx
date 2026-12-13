"use client";

import { type FormEvent, useState } from "react";
import { Eye, FilePenLine } from "lucide-react";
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import {
  CAMPAIGN_AUDIENCE,
  CAMPAIGN_COHORT,
  CAMPAIGN_LIMITS,
} from "@/constants/notification-campaign";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { tryEntityID } from "@/lib/api/contracts";
import { MarkdownRenderer } from "@/modules/shared/markdown-renderer";
import type {
  CampaignAudienceInput,
  CreateCampaignInput,
  NotificationCampaign,
} from "@/types/notification-campaign";

interface CampaignComposerDialogProps {
  open: boolean;
  campaign?: NotificationCampaign | null;
  pending: boolean;
  error?: string | null;
  onOpenChange(open: boolean): void;
  onSave(input: CreateCampaignInput): Promise<void>;
}

const encoder = new TextEncoder();

function bytes(value: string) {
  return encoder.encode(value.trim()).byteLength;
}

export function CampaignComposerDialog({
  open,
  campaign,
  pending,
  error,
  onOpenChange,
  onSave,
}: CampaignComposerDialogProps) {
  const version = campaign?.current_version;
  const [title, setTitle] = useState(() => version?.title ?? "");
  const [body, setBody] = useState(() => version?.body_markdown ?? "");
  const [actionPath, setActionPath] = useState(() => version?.action_path ?? "");
  const [audienceKind, setAudienceKind] = useState<number>(
    () => version?.audience_kind ?? CAMPAIGN_AUDIENCE.ALL,
  );
  const [experimentID, setExperimentID] = useState(
    () => version?.experiment_id ?? "",
  );
  const [cohort, setCohort] = useState<number>(
    () => version?.cohort ?? CAMPAIGN_COHORT.A,
  );
  const [cohortPercent, setCohortPercent] = useState(
    () => version?.cohort_percent ?? 50,
  );
  const [preview, setPreview] = useState(false);
  const [validationError, setValidationError] = useState<string | null>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setValidationError(null);
    const titleBytes = bytes(title);
    const bodyBytes = bytes(body);
    const parsedExperimentID = tryEntityID(experimentID);
    if (
      titleBytes < 1 ||
      titleBytes > CAMPAIGN_LIMITS.TITLE_BYTES ||
      bodyBytes < 1 ||
      bodyBytes > CAMPAIGN_LIMITS.BODY_BYTES
    ) {
      setValidationError(ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.INVALID);
      return;
    }
    if (
      audienceKind === CAMPAIGN_AUDIENCE.EXPERIMENT &&
      (!parsedExperimentID ||
        !Number.isInteger(cohortPercent) ||
        cohortPercent < 1 ||
        cohortPercent > 99)
    ) {
      setValidationError(
        ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.AUDIENCE_INVALID,
      );
      return;
    }
    const audience: CampaignAudienceInput =
      audienceKind === CAMPAIGN_AUDIENCE.EXPERIMENT
        ? {
            kind: CAMPAIGN_AUDIENCE.EXPERIMENT,
            experiment_id: parsedExperimentID!,
            cohort: cohort as 0 | 1,
            cohort_percent: cohortPercent,
          }
        : { kind: CAMPAIGN_AUDIENCE.ALL };
    try {
      await onSave({
        title,
        body_markdown: body,
        category: version?.category ?? "campaign",
        ...(actionPath.trim() ? { action_path: actionPath.trim() } : {}),
        audience,
      });
    } catch {
      // The parent keeps the submitted fields and presents the request error.
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <FilePenLine className="size-5 text-primary" aria-hidden="true" />
          <DialogTitle>
            {campaign
              ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.EDIT_TITLE
              : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.CREATE_TITLE}
          </DialogTitle>
          <DialogDescription>
            {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.DESCRIPTION}
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={submit} className="space-y-5">
          <div className="space-y-2">
            <div className="flex items-center justify-between gap-3">
              <Label htmlFor="campaign-title">
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.TITLE}
              </Label>
              <span className="text-xs tabular-nums text-muted-foreground">
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.BYTE_COUNT(
                  bytes(title),
                  CAMPAIGN_LIMITS.TITLE_BYTES,
                )}
              </span>
            </div>
            <Input
              id="campaign-title"
              value={title}
              disabled={pending}
              onChange={(event) => setTitle(event.target.value)}
              maxLength={CAMPAIGN_LIMITS.TITLE_BYTES}
              autoFocus
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between gap-3">
              <Label htmlFor="campaign-body">
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.BODY}
              </Label>
              <span className="text-xs tabular-nums text-muted-foreground">
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.BYTE_COUNT(
                  bytes(body),
                  CAMPAIGN_LIMITS.BODY_BYTES,
                )}
              </span>
            </div>
            {preview ? (
              <div className="min-h-48 rounded-md border border-border p-4">
                {body ? (
                  <MarkdownRenderer content={body} />
                ) : (
                  <p className="text-sm text-muted-foreground">
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.PREVIEW_EMPTY}
                  </p>
                )}
              </div>
            ) : (
              <Textarea
                id="campaign-body"
                value={body}
                disabled={pending}
                onChange={(event) => setBody(event.target.value)}
                className="min-h-48 resize-y font-mono text-sm leading-6"
              />
            )}
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setPreview((value) => !value)}
            >
              <Eye className="size-4" aria-hidden="true" />
              {preview
                ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.COMPOSE_TAB
                : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.PREVIEW_TAB}
            </Button>
          </div>

          <div className="space-y-2">
            <Label htmlFor="campaign-action">
              {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.ACTION_PATH}
            </Label>
            <Input
              id="campaign-action"
              value={actionPath}
              disabled={pending}
              onChange={(event) => setActionPath(event.target.value)}
              maxLength={CAMPAIGN_LIMITS.ACTION_PATH_BYTES}
              placeholder={ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.ACTION_PLACEHOLDER}
            />
          </div>

          <div className="grid gap-4 rounded-xl border border-border p-4 sm:grid-cols-2">
            <div className="space-y-2 sm:col-span-2">
              <Label htmlFor="campaign-audience">
                {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.AUDIENCE_KIND}
              </Label>
              <Select
                value={String(audienceKind)}
                disabled={pending}
                onValueChange={(value) => setAudienceKind(Number(value))}
              >
                <SelectTrigger id="campaign-audience" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={String(CAMPAIGN_AUDIENCE.ALL)}>
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.AUDIENCE.ALL_ACTIVE}
                  </SelectItem>
                  <SelectItem value={String(CAMPAIGN_AUDIENCE.EXPERIMENT)}>
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.AUDIENCE.EXPERIMENT}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            {audienceKind === CAMPAIGN_AUDIENCE.EXPERIMENT ? (
              <>
                <div className="space-y-2 sm:col-span-2">
                  <Label htmlFor="campaign-experiment">
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.EXPERIMENT_ID}
                  </Label>
                  <Input
                    id="campaign-experiment"
                    value={experimentID}
                    disabled={pending}
                    onChange={(event) => setExperimentID(event.target.value)}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="campaign-cohort">
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.COHORT}
                  </Label>
                  <Select
                    value={String(cohort)}
                    disabled={pending}
                    onValueChange={(value) => setCohort(Number(value))}
                  >
                    <SelectTrigger id="campaign-cohort" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value={String(CAMPAIGN_COHORT.A)}>
                        {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.COHORT_A}
                      </SelectItem>
                      <SelectItem value={String(CAMPAIGN_COHORT.B)}>
                        {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.COHORT_B}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="campaign-cohort-percent">
                    {ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.COHORT_PERCENT}
                  </Label>
                  <Input
                    id="campaign-cohort-percent"
                    type="number"
                    min={1}
                    max={99}
                    value={cohortPercent}
                    disabled={pending}
                    onChange={(event) => setCohortPercent(Number(event.target.value))}
                  />
                </div>
              </>
            ) : null}
          </div>

          {validationError || error ? (
            <p className="text-sm text-destructive" role="alert">
              {validationError ?? error}
            </p>
          ) : null}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={() => onOpenChange(false)}
            >
              {TEXT.COMMON.CANCEL}
            </Button>
            <Button type="submit" disabled={pending}>
              {pending
                ? ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.SAVING
                : ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.COMPOSER.SAVE}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
