import type { EntityID } from "@/types/api";

const tenantPath = (id: EntityID) => `/tenants/${encodeURIComponent(id)}`;

/** Tenant membership and invitation endpoints. */
export const TENANT_API = {
  FIND_FOR_USER: "/tenants",
  CREATE: "/tenants",
  RENAME: (id: EntityID) => `${tenantPath(id)}/name`,
  INVITE: (id: EntityID) => `${tenantPath(id)}/invitations`,
  LEAVE: (id: EntityID) => `${tenantPath(id)}/leave`,
  FIND_MEMBERS_FOR_OWNER: (id: EntityID) => `${tenantPath(id)}/members`,
  REMOVE_MEMBER: (tenantID: EntityID, userID: EntityID) =>
    `${tenantPath(tenantID)}/members/${encodeURIComponent(userID)}`,
  TRANSFER_OWNERSHIP: (id: EntityID) => `${tenantPath(id)}/transfer`,
} as const;

export const TENANT_INVITATION_API = {
  FIND_PENDING_FOR_USER: "/tenant-invitations",
  ACCEPT: (id: EntityID) =>
    `/tenant-invitations/${encodeURIComponent(id)}/accept`,
} as const;
