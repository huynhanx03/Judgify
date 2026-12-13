"use client";

/**
 * Create / edit dialog for Element entities.
 * Form fields: name (required), code (required), description (optional).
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
import type { ElementResponse } from "@/types/cultivation";
import {
  CatalogLocalizationFields,
  useCatalogLocalization,
} from "@/modules/admin/dialogs/catalog-localization-fields";
import type { CatalogTranslations } from "@/services/catalog-i18n.service";

type ElementCreateInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  code: string;
};

type ElementUpdateInput = {
  translations: CatalogTranslations;
  code: string;
};

interface ElementDialogProps {
  open: boolean;
  editing: ElementResponse | null;
  onSave: (input: ElementCreateInput | ElementUpdateInput) => Promise<void>;
  onClose: () => void;
  isSaving: boolean;
}

export function ElementDialog({ open, editing, onSave, onClose, isSaving }: ElementDialogProps) {
  const [code, setCode] = useState(editing?.code ?? "");
  const localization = useCatalogLocalization("cultivation", "element", editing);

  function handleSubmit() {
    if (!localization.valid || !code.trim()) return;
    const business = { code: code.trim().toUpperCase() };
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
            {editing ? ADMIN_TEXT.ELEMENTS.DIALOG_EDIT_TITLE : ADMIN_TEXT.ELEMENTS.DIALOG_CREATE_TITLE}
          </DialogTitle>
          <DialogDescription>
            {editing ? ADMIN_TEXT.ELEMENTS.DIALOG_EDIT_DESC : ADMIN_TEXT.ELEMENTS.DIALOG_CREATE_DESC}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <CatalogLocalizationFields localization={localization} editing={Boolean(editing)} disabled={isSaving} />
          <div className="space-y-2">
            <Label htmlFor="element-code">{ADMIN_TEXT.FIELDS.CODE}</Label>
            <Input
              id="element-code"
              placeholder={ADMIN_TEXT.FIELDS.CODE_PLACEHOLDER}
              value={code}
              onChange={(e) => setCode(e.target.value)}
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
