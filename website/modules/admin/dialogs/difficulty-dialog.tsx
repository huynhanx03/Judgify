"use client";

/**
 * Create / edit dialog for Difficulty entities.
 * Form fields: name (required), level (required), exp_reward (optional), description (optional).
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
import type { DifficultyResponse } from "@/types/difficulty";
import {
  CatalogLocalizationFields,
  useCatalogLocalization,
} from "@/modules/admin/dialogs/catalog-localization-fields";
import type { CatalogTranslations } from "@/services/catalog-i18n.service";

type DifficultyCreateInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  level: number;
  exp_reward?: number;
};

type DifficultyUpdateInput = {
  translations: CatalogTranslations;
  level: number;
  exp_reward?: number;
};

interface DifficultyDialogProps {
  open: boolean;
  editing: DifficultyResponse | null;
  onSave: (input: DifficultyCreateInput | DifficultyUpdateInput) => Promise<void>;
  onClose: () => void;
  isSaving: boolean;
}

export function DifficultyDialog({ open, editing, onSave, onClose, isSaving }: DifficultyDialogProps) {
  const [level, setLevel] = useState(editing?.level ?? 1);
  const [expReward, setExpReward] = useState(
    editing?.exp_reward != null ? String(editing.exp_reward) : "",
  );
  const localization = useCatalogLocalization("problem", "difficulty", editing);

  function handleSubmit() {
    if (!localization.valid) return;
    const business = {
      level,
      exp_reward: expReward !== "" ? Number(expReward) : undefined,
    };
    const translations = localization.draft.translations;
    if (editing) void onSave({ ...business, translations });
    else void onSave({
      ...business,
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
            {editing ? ADMIN_TEXT.DIFFICULTIES.DIALOG_EDIT_TITLE : ADMIN_TEXT.DIFFICULTIES.DIALOG_CREATE_TITLE}
          </DialogTitle>
          <DialogDescription>
            {editing ? ADMIN_TEXT.DIFFICULTIES.DIALOG_EDIT_DESC : ADMIN_TEXT.DIFFICULTIES.DIALOG_CREATE_DESC}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <CatalogLocalizationFields localization={localization} editing={Boolean(editing)} disabled={isSaving} />
          <div className="space-y-2">
            <Label htmlFor="difficulty-level">{ADMIN_TEXT.FIELDS.LEVEL_NUM}</Label>
            <Input id="difficulty-level" type="number" min={1} value={level} onChange={(e) => setLevel(Number(e.target.value))} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="difficulty-exp-reward">{ADMIN_TEXT.FIELDS.EXP_REWARD}</Label>
            <Input
              id="difficulty-exp-reward"
              type="number"
              min={0}
              placeholder={ADMIN_TEXT.OPTIONAL}
              value={expReward}
              onChange={(e) => setExpReward(e.target.value)}
            />
          </div>
        </div>

        <DialogFooter>
          <Button variant="outline" className="cursor-pointer" onClick={onClose} disabled={isSaving}>
            {TEXT.COMMON.CANCEL}
          </Button>
          <Button
            className="cursor-pointer"
            disabled={!localization.valid || isSaving}
            onClick={handleSubmit}
          >
            {isSaving && <Loader2 className="h-4 w-4 animate-spin mr-2 motion-reduce:animate-none" aria-hidden="true" />}
            {editing ? TEXT.COMMON.SAVE : TEXT.COMMON.CREATE}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
