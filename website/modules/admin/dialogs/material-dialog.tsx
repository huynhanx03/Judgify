"use client";

import { useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { tryEntityID, type EntityID } from "@/lib/api/contracts";
import type { CreateMaterialRequest, MaterialArticle, UpdateMaterialRequest } from "@/types/material";
import type { DifficultyResponse } from "@/types/difficulty";
import type { Tag } from "@/types/tag";

interface MaterialDialogProps {
  open: boolean;
  editing: MaterialArticle | null;
  onSave: (input: CreateMaterialRequest | UpdateMaterialRequest) => Promise<void>;
  onClose: () => void;
  isSaving: boolean;
  difficulties: DifficultyResponse[];
  tags: Tag[];
}

export function MaterialDialog({ open, editing, onSave, onClose, isSaving, difficulties, tags }: MaterialDialogProps) {
  const [title, setTitle] = useState(editing?.title ?? "");
  const [description, setDescription] = useState(editing?.description ?? "");
  const [content, setContent] = useState(editing?.content ?? "");
  const [difficultyID, setDifficultyID] = useState<EntityID | "">(editing?.difficulty?.id ?? "");
  const [tagIDs, setTagIDs] = useState<EntityID[]>(editing?.tags.map((tag) => tag.id) ?? []);
  const [visibility, setVisibility] = useState<MaterialArticle["visibility"]>(editing?.visibility ?? "public");

  const valid = Boolean(title.trim() && description.trim() && content.trim() && difficultyID);
  function submit() {
    if (!valid || !difficultyID) return;
    const command = {
      title: title.trim(),
      description: description.trim(),
      content,
      difficulty_id: difficultyID,
      tag_ids: tagIDs,
      visibility,
    };
    void onSave(editing ? { ...command, expected_version: editing.version } : command);
  }

  return (
    <Dialog open={open} onOpenChange={(value) => { if (!value) onClose(); }}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{editing ? ADMIN_TEXT.MATERIALS.DIALOG_EDIT_TITLE : ADMIN_TEXT.MATERIALS.DIALOG_CREATE_TITLE}</DialogTitle>
          <DialogDescription>{editing ? ADMIN_TEXT.MATERIALS.DIALOG_EDIT_DESC : ADMIN_TEXT.MATERIALS.DIALOG_CREATE_DESC}</DialogDescription>
        </DialogHeader>
        <div className="space-y-4 py-2">
          <div className="space-y-2">
            <Label htmlFor="material-title">{ADMIN_TEXT.MATERIALS.FORM_TITLE}</Label>
            <Input id="material-title" value={title} onChange={(event) => setTitle(event.target.value)} maxLength={255} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="material-description">{ADMIN_TEXT.MATERIALS.FORM_DESCRIPTION}</Label>
            <Input id="material-description" value={description} onChange={(event) => setDescription(event.target.value)} maxLength={1_000} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="material-difficulty">{ADMIN_TEXT.MATERIALS.FORM_DIFFICULTY}</Label>
            <select id="material-difficulty" className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={difficultyID} onChange={(event) => setDifficultyID(tryEntityID(event.target.value) ?? "")}>
              <option value="">{ADMIN_TEXT.SELECT_DIFFICULTY}</option>
              {difficulties.map((difficulty) => <option key={difficulty.id} value={difficulty.id}>{difficulty.name}</option>)}
            </select>
          </div>
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium text-foreground">{ADMIN_TEXT.MATERIALS.FORM_TAGS}</legend>
            <div className="flex flex-wrap gap-3">
              {tags.map((tag) => (
                <label key={tag.id} className="flex cursor-pointer items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={tagIDs.includes(tag.id)}
                    onChange={() => setTagIDs((current) => current.includes(tag.id) ? current.filter((id) => id !== tag.id) : [...current, tag.id])}
                    className="accent-primary"
                  />
                  {tag.name}
                </label>
              ))}
            </div>
          </fieldset>
          <div className="space-y-2">
            <Label htmlFor="material-visibility">{ADMIN_TEXT.MATERIALS.FORM_VISIBILITY}</Label>
            <select id="material-visibility" className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={visibility} onChange={(event) => setVisibility(event.target.value as MaterialArticle["visibility"])}>
              <option value="public">{ADMIN_TEXT.MATERIALS.VISIBILITY_PUBLIC}</option>
              <option value="authenticated">{ADMIN_TEXT.MATERIALS.VISIBILITY_AUTHENTICATED}</option>
            </select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="material-content">{ADMIN_TEXT.MATERIALS.FORM_CONTENT}</Label>
            <Textarea id="material-content" value={content} onChange={(event) => setContent(event.target.value)} rows={14} maxLength={1_048_576} className="font-mono text-sm" />
          </div>
          <p className="text-xs text-muted-foreground">
            {editing ? ADMIN_TEXT.MATERIALS.FORM_UPDATE_PUBLIC_VERSION : ADMIN_TEXT.MATERIALS.FORM_CREATE_PUBLIC}
          </p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isSaving}>{TEXT.COMMON.CANCEL}</Button>
          <Button disabled={!valid || isSaving} onClick={submit}>
            {isSaving ? <Loader2 className="mr-2 size-4 animate-spin" aria-hidden="true" /> : null}
            {editing ? TEXT.COMMON.SAVE : TEXT.COMMON.CREATE}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
