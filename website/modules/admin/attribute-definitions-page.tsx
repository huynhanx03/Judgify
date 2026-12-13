"use client";

import { useMemo, useState } from "react";
import { Archive, Pencil } from "lucide-react";
import { Button } from "@/components/ui/button";
import { LoadingSpinner } from "@/components/loading-spinner";
import { AUTHORIZATION_ACTION, AUTHORIZATION_RESOURCE } from "@/constants/authorization";
import { ATTRIBUTE_DEFINITION_STATUS } from "@/constants/identity";
import { TEXT } from "@/constants/text";
import { ADMIN_TEXT } from "@/constants/admin-text";
import { useAuth } from "@/contexts/auth-context";
import { AdminDataTable, type AdminColumn } from "@/modules/admin/admin-data-table";
import { DataTableShell } from "@/modules/admin/data-table-shell";
import { AttributeDefinitionDialog } from "@/modules/admin/dialogs/attribute-definition-dialog";
import { usePaginatedCRUD } from "@/modules/admin/hooks/use-paginated-crud";
import { getErrorMessage, notify } from "@/lib/toast";
import { attributeDataTypeLabel } from "@/lib/admin/auxiliary-form";
import { attributeDefinitionService } from "@/services/attribute-definition.service";
import type {
  AttributeDefinition,
  CreateAttributeDefinitionInput,
  UpdateAttributeDefinitionInput,
} from "@/types/admin-auxiliary";

export default function AttributeDefinitionsPage() {
  const { can } = useAuth();
  const resource = AUTHORIZATION_RESOURCE.ATTRIBUTE_DEFINITION;
  const service = useMemo(() => ({
    find: attributeDefinitionService.find,
    create: attributeDefinitionService.create,
    update: attributeDefinitionService.update,
  }), []);
  const crud = usePaginatedCRUD<
    AttributeDefinition,
    CreateAttributeDefinitionInput,
    UpdateAttributeDefinitionInput
  >({ service, resource, searchKey: "label" });
  const [archivingID, setArchivingID] = useState<string | null>(null);
  const canArchive = can(resource, AUTHORIZATION_ACTION.DELETE);

  async function archive(item: AttributeDefinition) {
    const reason = window.prompt(ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.REASON_PLACEHOLDER);
    if (reason === null) return;
    const normalizedReason = reason.trim();
    if (normalizedReason.length < 3 || archivingID !== null) return;
    setArchivingID(item.id);
    try {
      await attributeDefinitionService.archive(item.id, item.version, normalizedReason);
      notify.success(ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.ARCHIVE_SUCCESS);
      crud.refresh();
    } catch (error) {
      notify.error(getErrorMessage(error, ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.APPLY_ERROR));
    } finally {
      setArchivingID(null);
    }
  }

  const columns: AdminColumn<AttributeDefinition>[] = [
    {
      key: "id",
      label: ADMIN_TEXT.COLUMN_ID,
      className: "min-w-48",
      render: (item) => <span className="text-xs tabular-nums text-muted-foreground">{item.id}</span>,
    },
    {
      key: "data_type",
      label: ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.COL_DATA_TYPE,
      className: "min-w-32",
      render: (item) => <span className="rounded bg-muted px-1.5 py-0.5 text-xs">{attributeDataTypeLabel(item.data_type)}</span>,
    },
    {
      key: "status_id",
      label: ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.COL_STATUS,
      className: "min-w-32",
      render: (item) => (
        <span className="rounded-full border border-border bg-background px-2 py-0.5 text-xs">
          {item.status_id === ATTRIBUTE_DEFINITION_STATUS.ACTIVE
            ? ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.STATUS_ACTIVE
            : ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.STATUS_ARCHIVED}
        </span>
      ),
    },
    {
      key: "label",
      label: ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.COL_DESCRIPTION,
      className: "min-w-56",
      render: (item) => (
        <div>
          <p className="text-sm">{item.label}</p>
          <p className="text-sm text-muted-foreground">{item.description || TEXT.COMMON.NOT_AVAILABLE}</p>
        </div>
      ),
    },
    {
      key: "actions",
      label: "",
      className: "w-24",
      render: (item) => {
        const active = item.status_id === ATTRIBUTE_DEFINITION_STATUS.ACTIVE;
        const archivable = active && item.kind === "custom" && !item.required;
        return (
          <div className="flex items-center justify-end gap-1">
            {active && can(resource, AUTHORIZATION_ACTION.UPDATE) ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-10 w-10 text-muted-foreground hover:text-foreground"
                onClick={() => crud.openEdit(item)}
                aria-label={TEXT.COMMON.EDIT}
              >
                <Pencil className="h-4 w-4" aria-hidden="true" />
              </Button>
            ) : null}
            {canArchive && archivable ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-10 w-10 text-muted-foreground hover:text-destructive"
                disabled={archivingID !== null}
                onClick={() => void archive(item)}
                aria-label={ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.ARCHIVE_ACTION}
              >
                <Archive className="h-4 w-4" aria-hidden="true" />
              </Button>
            ) : null}
          </div>
        );
      },
    },
  ];

  if (!crud.hasSettled) return <LoadingSpinner />;

  return (
    <DataTableShell
      title={ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.TITLE}
      subtitle={ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.SUBTITLE}
      createLabel={ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.CREATE}
      canCreate={can(resource, AUTHORIZATION_ACTION.CREATE)}
      onCreateClick={crud.openCreate}
      searchValue={crud.search}
      onSearch={crud.onSearch}
      searchLabel={ADMIN_TEXT.FIELDS.SEARCH}
      searchPlaceholder={ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.SEARCH_PLACEHOLDER}
      searchError={crud.searchError}
      isLoading={crud.isLoading}
      loadError={crud.loadError}
      onRetryLoad={crud.refresh}
      table={
        <AdminDataTable
          columns={columns}
          data={crud.data}
          keyExtractor={(item) => item.id}
          emptyMessage={ADMIN_TEXT.ATTRIBUTE_DEFINITIONS.EMPTY}
          pagination={crud.pagination}
          onPageChange={crud.onPageChange}
        />
      }
      dialog={
        <AttributeDefinitionDialog
          key={`${crud.dialogOpen}:${crud.editing?.id ?? "create"}`}
          open={crud.dialogOpen}
          editing={crud.editing}
          onCreate={crud.handleCreate}
          onUpdate={crud.handleUpdate}
          onClose={crud.closeDialog}
          isSaving={crud.isSaving}
        />
      }
      confirmDialog={null}
    />
  );
}
