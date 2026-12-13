"use client";

import { useState } from "react";
import { Archive, History, RotateCcw, Undo2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { materialService } from "@/services/material.service";
import { notify, getErrorMessage } from "@/lib/toast";
import type { MaterialArticle, MaterialVersion } from "@/types/material";

interface MaterialLifecycleActionsProps {
  material: MaterialArticle;
  onChanged: () => void;
}

export function MaterialLifecycleActions({ material, onChanged }: MaterialLifecycleActionsProps) {
  const [versions, setVersions] = useState<MaterialVersion[] | null>(null);
  const [loadingVersions, setLoadingVersions] = useState(false);
  const [busy, setBusy] = useState(false);

  async function changeStatus() {
    const archive = material.status === 0;
    const confirmed = window.confirm(
      archive
        ? ADMIN_TEXT.MATERIALS.ARCHIVE_CONFIRM
        : ADMIN_TEXT.MATERIALS.RESTORE_CONFIRM,
    );
    if (!confirmed) return;
    setBusy(true);
    try {
      if (archive) await materialService.archive(material.id, material.version);
      else await materialService.restore(material.id, material.version);
      notify.success(ADMIN_TEXT.MATERIALS.LIFECYCLE_SUCCESS);
      onChanged();
    } catch (error) {
      notify.error(getErrorMessage(error, ADMIN_TEXT.MATERIALS.LIFECYCLE_ERROR));
    } finally {
      setBusy(false);
    }
  }

  async function showVersions() {
    if (versions) return;
    setLoadingVersions(true);
    try {
      const page = await materialService.findVersions(material.id);
      setVersions(page.records);
    } catch (error) {
      notify.error(getErrorMessage(error, ADMIN_TEXT.MATERIALS.ROLLBACK_REVISION_LOAD_ERROR));
    } finally {
      setLoadingVersions(false);
    }
  }

  async function rollback(version: MaterialVersion) {
    if (!window.confirm(ADMIN_TEXT.MATERIALS.ROLLBACK_CONFIRM(version.version))) return;
    setBusy(true);
    try {
      await materialService.rollback(material.id, version.id, material.version);
      notify.success(ADMIN_TEXT.UPDATE_SUCCESS);
      onChanged();
      setVersions(null);
    } catch (error) {
      notify.error(getErrorMessage(error, ADMIN_TEXT.MATERIALS.LIFECYCLE_ERROR));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex items-center justify-end gap-1">
      <Button variant="ghost" size="icon" disabled={busy} onClick={() => void changeStatus()} aria-label={material.status === 0 ? ADMIN_TEXT.MATERIALS.ARCHIVE_ACTION : ADMIN_TEXT.MATERIALS.RESTORE_ACTION}>
        {material.status === 0 ? <Archive className="size-4" /> : <Undo2 className="size-4" />}
      </Button>
      <details className="relative">
        <summary onClick={() => void showVersions()} className="flex size-10 cursor-pointer list-none items-center justify-center rounded-md hover:bg-muted" aria-label={ADMIN_TEXT.MATERIALS.VERSION_HISTORY_LABEL}>
          <History className="size-4" />
        </summary>
        <div className="absolute right-0 z-20 mt-2 max-h-80 w-80 overflow-y-auto rounded-lg border border-border bg-popover p-3 shadow-lg">
          <h3 className="mb-2 text-sm font-semibold">{ADMIN_TEXT.MATERIALS.VERSION_HISTORY_TITLE}</h3>
          {loadingVersions ? <p className="text-sm text-muted-foreground">{ADMIN_TEXT.MATERIALS.ROLLBACK_REVISION_LOADING}</p> : null}
          {versions?.map((version) => (
            <div key={version.id} className="flex items-center justify-between gap-3 border-t border-border py-2">
              <div className="min-w-0">
                <p className="truncate text-sm">v{version.version} · {version.title}</p>
                <time className="text-xs text-muted-foreground" dateTime={version.created_at}>{new Date(version.created_at).toLocaleString()}</time>
              </div>
              {version.version !== material.version ? (
                <Button size="sm" variant="outline" disabled={busy} onClick={() => void rollback(version)}>
                  <RotateCcw className="mr-1 size-3" />{ADMIN_TEXT.MATERIALS.ROLLBACK_ACTION}
                </Button>
              ) : <span className="text-xs text-muted-foreground">{ADMIN_TEXT.MATERIALS.CURRENT_VERSION}</span>}
            </div>
          ))}
          {versions?.length === 0 ? <p className="text-sm text-muted-foreground">{ADMIN_TEXT.MATERIALS.NO_SAVED_VERSIONS}</p> : null}
        </div>
      </details>
    </div>
  );
}
