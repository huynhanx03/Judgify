import type { EntityID } from "@/types/api";

export const MATERIAL_API = {
  FIND: "/materials/find",
  GET: (id: EntityID) => `/materials/${encodeURIComponent(id)}`,
  RELATED: (id: EntityID) => `/materials/${encodeURIComponent(id)}/related`,
  RECORD_VIEW: (id: EntityID) => `/materials/${encodeURIComponent(id)}/views`,
  FIND_ADMIN: "/admin/materials/find",
  GET_ADMIN: (id: EntityID) => `/admin/materials/${encodeURIComponent(id)}`,
  VERSIONS: (id: EntityID) => `/admin/materials/${encodeURIComponent(id)}/versions`,
  VERSION: (id: EntityID, versionID: EntityID) =>
    `/admin/materials/${encodeURIComponent(id)}/versions/${encodeURIComponent(versionID)}`,
  CREATE: "/admin/materials",
  UPDATE: (id: EntityID) => `/admin/materials/${encodeURIComponent(id)}`,
  ARCHIVE: (id: EntityID) => `/admin/materials/${encodeURIComponent(id)}/archive`,
  RESTORE: (id: EntityID) => `/admin/materials/${encodeURIComponent(id)}/restore`,
  ROLLBACK: (id: EntityID) => `/admin/materials/${encodeURIComponent(id)}/rollback`,
} as const;
