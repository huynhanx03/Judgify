"use client";

/**
 * Create / edit dialog for Level entities.
 * Form fields: name (required), min_exp (required), description (optional).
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
import type { LevelResponse } from "@/types/cultivation";
import {
  CatalogLocalizationFields,
  useCatalogLocalization,
} from "@/modules/admin/dialogs/catalog-localization-fields";
import type { CatalogTranslations } from "@/services/catalog-i18n.service";

type LevelCreateInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  min_exp: number;
};

type LevelUpdateInput = { translations: CatalogTranslations; min_exp: number };

interface LevelDialogProps {
  open: boolean;
  editing: LevelResponse | null;
  onSave: (input: LevelCreateInput | LevelUpdateInput) => Promise<void>;
  onClose: () => void;
  isSaving: boolean;
}

export function LevelDialog({ open, editing, onSave, onClose, isSaving }: LevelDialogProps) {
  const [minExp, setMinExp] = useState(editing?.min_exp ?? 0);
  const localization = useCatalogLocalization("cultivation", "level", editing);

  function handleSubmit() {
    if (!localization.valid) return;
    const translations = localization.draft.translations;
    if (editing) void onSave({ min_exp: minExp, translations });
    else void onSave({
      min_exp: minExp,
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
            {editing ? ADMIN_TEXT.LEVELS.DIALOG_EDIT_TITLE : ADMIN_TEXT.LEVELS.DIALOG_CREATE_TITLE}
          </DialogTitle>
          <DialogDescription>
            {editing ? ADMIN_TEXT.LEVELS.DIALOG_EDIT_DESC : ADMIN_TEXT.LEVELS.DIALOG_CREATE_DESC}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <CatalogLocalizationFields localization={localization} editing={Boolean(editing)} disabled={isSaving} />
          <div className="space-y-2">
            <Label htmlFor="level-min-exp">{ADMIN_TEXT.FIELDS.MIN_EXP}</Label>
            <Input
              id="level-min-exp"
              type="number"
              min={0}
              value={minExp}
              onChange={(e) => setMinExp(Number(e.target.value))}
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
