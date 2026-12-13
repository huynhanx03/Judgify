"use client";

/**
 * Create / edit dialog for Rank entities.
 * Form fields: name (required), min_rating (required), description (optional).
 */

import { useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription,
  DialogFooter, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import type { RankResponse } from "@/types/cultivation";
import {
  CatalogLocalizationFields,
  useCatalogLocalization,
} from "@/modules/admin/dialogs/catalog-localization-fields";
import type { CatalogTranslations } from "@/services/catalog-i18n.service";

type RankCreateInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  min_rating: number;
};

type RankUpdateInput = { translations: CatalogTranslations; min_rating: number };

interface RankDialogProps {
  open: boolean;
  editing: RankResponse | null;
  onSave: (input: RankCreateInput | RankUpdateInput) => Promise<void>;
  onClose: () => void;
  isSaving: boolean;
}

export function RankDialog({ open, editing, onSave, onClose, isSaving }: RankDialogProps) {
  const [minRating, setMinRating] = useState(editing?.min_rating ?? 0);
  const localization = useCatalogLocalization("cultivation", "rank", editing);

  function handleSubmit() {
    if (!localization.valid) return;
    const translations = localization.draft.translations;
    if (editing) void onSave({ min_rating: minRating, translations });
    else void onSave({
      min_rating: minRating,
      name_key: localization.draft.nameKey,
      ...(localization.draft.descriptionKey
        ? { description_key: localization.draft.descriptionKey }
        : {}),
      translations,
    });
  }

  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) onClose(); }}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {editing ? ADMIN_TEXT.RANKS.DIALOG_EDIT_TITLE : ADMIN_TEXT.RANKS.DIALOG_CREATE_TITLE}
          </DialogTitle>
          <DialogDescription>
            {editing ? ADMIN_TEXT.RANKS.DIALOG_EDIT_DESC : ADMIN_TEXT.RANKS.DIALOG_CREATE_DESC}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <CatalogLocalizationFields localization={localization} editing={Boolean(editing)} disabled={isSaving} />
          <div className="space-y-2">
            <Label htmlFor="rank-min-rating">{ADMIN_TEXT.FIELDS.MIN_RATING}</Label>
            <Input
              id="rank-min-rating"
              type="number"
              min={0}
              value={minRating}
              onChange={(e) => setMinRating(Number(e.target.value))}
            />
          </div>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" className="cursor-pointer" onClick={onClose} disabled={isSaving}>
            {TEXT.COMMON.CANCEL}
          </Button>
          <Button
            type="button"
            className="cursor-pointer"
            disabled={!localization.valid || isSaving}
            onClick={handleSubmit}
          >
            {isSaving && <Loader2 className="mr-2 h-4 w-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />}
            {editing ? TEXT.COMMON.SAVE : TEXT.COMMON.CREATE}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
