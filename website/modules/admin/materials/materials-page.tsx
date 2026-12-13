"use client";

import { useMemo } from "react";
import { LoadingSpinner } from "@/components/loading-spinner";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { AUTHORIZATION_ACTION, AUTHORIZATION_RESOURCE } from "@/constants/authorization";
import { useAuth } from "@/contexts/auth-context";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { usePaginatedCRUD } from "@/modules/admin/hooks/use-paginated-crud";
import { AdminDataTable, type AdminColumn } from "@/modules/admin/admin-data-table";
import { AdminResourceActions } from "@/modules/admin/admin-resource-actions";
import { DataTableShell } from "@/modules/admin/data-table-shell";
import { MaterialCursorPagination } from "@/modules/admin/material-cursor-pagination";
import { MaterialDialog } from "@/modules/admin/dialogs/material-dialog";
import { MaterialLifecycleActions } from "@/modules/admin/material-lifecycle-actions";
import { difficultyService } from "@/services/difficulty.service";
import { materialService } from "@/services/material.service";
import { tagService } from "@/services/tag.service";
import type { CreateMaterialRequest, MaterialArticle, UpdateMaterialRequest } from "@/types/material";
import type { DifficultyResponse } from "@/types/difficulty";
import type { Tag } from "@/types/tag";
import { notify } from "@/lib/toast";

export default function AdminMaterialsPage() {
  const { can } = useAuth();
  const resource = AUTHORIZATION_RESOURCE.MATERIAL;
  const canReadDifficulties = can(AUTHORIZATION_RESOURCE.DIFFICULTY, AUTHORIZATION_ACTION.READ);
  const canReadTags = can(AUTHORIZATION_RESOURCE.TAG, AUTHORIZATION_ACTION.READ);
  const difficultyCatalog = useRetryableResource<DifficultyResponse[]>({
    resetKey: canReadDifficulties,
    enabled: canReadDifficulties,
    initialData: [],
    load: (signal) => difficultyService.getAll(signal),
  });
  const tagCatalog = useRetryableResource<Tag[]>({
    resetKey: canReadTags,
    enabled: canReadTags,
    initialData: [],
    load: (signal) => tagService.getAll(signal),
  });
  const service = useMemo(() => ({
    find: materialService.findForAdmin.bind(materialService),
    create: materialService.create.bind(materialService),
    update: materialService.update.bind(materialService),
  }), []);
  const crud = usePaginatedCRUD<MaterialArticle, CreateMaterialRequest, UpdateMaterialRequest>({ service, resource });

  async function openEditor(material: MaterialArticle) {
    try {
      crud.openEdit(await materialService.getAdmin(material.id));
    } catch {
      notify.error(ADMIN_TEXT.MATERIALS.EDITOR_LOAD_ERROR);
    }
  }

  const columns: AdminColumn<MaterialArticle>[] = [
    { key: "id", label: ADMIN_TEXT.COLUMN_ID, className: "w-16", render: (item) => <span className="text-muted-foreground">{item.id}</span> },
    { key: "title", label: ADMIN_TEXT.MATERIALS.COL_TITLE, render: (item) => <span className="font-medium">{item.title}</span> },
    { key: "tags", label: ADMIN_TEXT.MATERIALS.COL_TAGS, render: (item) => <div className="flex flex-wrap gap-1">{item.tags.map((tag) => <span key={tag.id} className="rounded bg-muted px-1.5 py-0.5 text-xs">{tag.name}</span>)}</div> },
    { key: "difficulty", label: ADMIN_TEXT.MATERIALS.COL_DIFFICULTY, className: "w-28", render: (item) => <span className="text-sm">{item.difficulty?.name ?? TEXT.COMMON.NOT_AVAILABLE}</span> },
    { key: "status", label: ADMIN_TEXT.MATERIALS.COL_STATUS, className: "w-28", render: (item) => <span className={`inline-flex rounded-md px-2 py-0.5 text-xs font-medium ${item.status === 0 ? "bg-success/10 text-success" : "bg-muted text-muted-foreground"}`}>{item.status === 0 ? ADMIN_TEXT.MATERIALS.STATUS_PUBLISHED : ADMIN_TEXT.MATERIALS.STATUS_ARCHIVED}</span> },
    { key: "view_count", label: ADMIN_TEXT.MATERIALS.COL_VIEWS, className: "w-20 text-center", render: (item) => <span className="tabular-nums text-sm">{item.view_count}</span> },
    { key: "actions", label: "", className: "w-36", render: (item) => <div className="flex items-center justify-end">
      <AdminResourceActions resource={resource} onEdit={item.status === 0 ? () => void openEditor(item) : undefined} />
      <MaterialLifecycleActions material={item} onChanged={crud.refresh} />
    </div> },
  ];

  return (
    <DataTableShell
      title={ADMIN_TEXT.MATERIALS.TITLE}
      subtitle={ADMIN_TEXT.MATERIALS.SUBTITLE}
      createLabel={ADMIN_TEXT.MATERIALS.CREATE}
      canCreate={can(resource, AUTHORIZATION_ACTION.CREATE) && canReadDifficulties && canReadTags}
      onCreateClick={crud.openCreate}
      searchValue={crud.search}
      onSearch={crud.onSearch}
      loadError={crud.loadError}
      onRetryLoad={() => { crud.refresh(); difficultyCatalog.retry(); tagCatalog.retry(); }}
      searchPlaceholder={ADMIN_TEXT.MATERIALS.SEARCH_PLACEHOLDER}
      extraFilters={<div className="grid w-full gap-2 sm:grid-cols-3 lg:w-auto">
        {canReadTags ? <select aria-label={ADMIN_TEXT.MATERIALS.FILTER_TAG} className="h-11 rounded-md border border-input bg-background px-3 text-sm" disabled={tagCatalog.status === "loading"} onChange={(event) => event.target.value ? crud.setFilter("tag_id", event.target.value) : crud.clearFilter("tag_id")}>
          <option value="">{ADMIN_TEXT.MATERIALS.FILTER_TAG_ALL}</option>{tagCatalog.data.map((tag) => <option key={tag.id} value={tag.id}>{tag.name}</option>)}
        </select> : null}
        {canReadDifficulties ? <select aria-label={ADMIN_TEXT.MATERIALS.FILTER_DIFFICULTY_ALL} className="h-11 rounded-md border border-input bg-background px-3 text-sm" disabled={difficultyCatalog.status === "loading"} onChange={(event) => event.target.value ? crud.setFilter("difficulty_id", event.target.value) : crud.clearFilter("difficulty_id")}>
          <option value="">{ADMIN_TEXT.MATERIALS.FILTER_DIFFICULTY_ALL}</option>{difficultyCatalog.data.map((difficulty) => <option key={difficulty.id} value={difficulty.id}>{difficulty.name}</option>)}
        </select> : null}
        <select aria-label={ADMIN_TEXT.MATERIALS.FILTER_STATUS_ALL} className="h-11 rounded-md border border-input bg-background px-3 text-sm" onChange={(event) => event.target.value ? crud.setFilter("status", event.target.value) : crud.clearFilter("status")}>
          <option value="">{ADMIN_TEXT.MATERIALS.FILTER_STATUS_ALL}</option>
          <option value="0">{ADMIN_TEXT.MATERIALS.STATUS_PUBLISHED}</option>
          <option value="1">{ADMIN_TEXT.MATERIALS.STATUS_ARCHIVED}</option>
        </select>
      </div>}
      table={crud.isLoading ? <LoadingSpinner /> : <div className="space-y-4">
        <AdminDataTable columns={columns} data={crud.data} keyExtractor={(item) => item.id} emptyMessage={ADMIN_TEXT.MATERIALS.EMPTY} />
        {crud.pagination ? <MaterialCursorPagination page={crud.pagination.current_page} hasPrevious={crud.pagination.has_prev} hasNext={crud.pagination.has_next} onPageChange={crud.onPageChange} /> : null}
      </div>}
      dialog={<MaterialDialog
        key={`${crud.dialogOpen}:${crud.editing?.id ?? "create"}`}
        open={crud.dialogOpen}
        editing={crud.editing}
        onSave={crud.handleSave}
        onClose={crud.closeDialog}
        isSaving={crud.isSaving}
        difficulties={difficultyCatalog.data}
        tags={tagCatalog.data}
      />}
      confirmDialog={null}
    />
  );
}
