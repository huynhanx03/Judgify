"use client";

/**
 * Create / edit dialog for Rarity entities.
 * Form fields: name (required), code (required), weight (required), description (optional).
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
import type { RarityResponse } from "@/types/cultivation";
import {
  CatalogLocalizationFields,
  useCatalogLocalization,
} from "@/modules/admin/dialogs/catalog-localization-fields";
import type { CatalogTranslations } from "@/services/catalog-i18n.service";

type RarityCreateInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  code: string;
  weight: number;
};

type RarityUpdateInput = {
  translations: CatalogTranslations;
  code: string;
  weight: number;
};

interface RarityDialogProps {
  open: boolean;
  editing: RarityResponse | null;
  onSave: (input: RarityCreateInput | RarityUpdateInput) => Promise<void>;
  onClose: () => void;
  isSaving: boolean;
}

export function RarityDialog({ open, editing, onSave, onClose, isSaving }: RarityDialogProps) {
  const [code, setCode] = useState(editing?.code ?? "");
  const [weight, setWeight] = useState(editing?.weight ?? 100);
  const localization = useCatalogLocalization("cultivation", "rarity", editing);

  function handleSubmit() {
    if (!localization.valid || !code.trim()) return;
    const business = { code: code.trim().toUpperCase(), weight };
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
            {editing ? ADMIN_TEXT.RARITIES.DIALOG_EDIT_TITLE : ADMIN_TEXT.RARITIES.DIALOG_CREATE_TITLE}
          </DialogTitle>
          <DialogDescription>
            {editing ? ADMIN_TEXT.RARITIES.DIALOG_EDIT_DESC : ADMIN_TEXT.RARITIES.DIALOG_CREATE_DESC}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <CatalogLocalizationFields localization={localization} editing={Boolean(editing)} disabled={isSaving} />
          <div className="space-y-2">
            <Label htmlFor="rarity-code">{ADMIN_TEXT.FIELDS.CODE}</Label>
            <Input id="rarity-code" placeholder={ADMIN_TEXT.EXAMPLES.RARITY_CODE} value={code} onChange={(e) => setCode(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rarity-weight">{ADMIN_TEXT.FIELDS.WEIGHT}</Label>
            <Input id="rarity-weight" type="number" min={1} value={weight} onChange={(e) => setWeight(Number(e.target.value))} />
          </div>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" className="cursor-pointer" onClick={onClose} disabled={isSaving}>
            {TEXT.COMMON.CANCEL}
          </Button>
          <Button
            type="button"
            className="cursor-pointer"
            disabled={!localization.valid || !code.trim() || isSaving}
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
