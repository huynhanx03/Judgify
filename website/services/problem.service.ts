import { api } from "@/lib/api/client";
import { PROBLEM_API } from "@/constants/api/problem";
import type { Paginated, QueryOptions } from "@/types/api";
import type {
  Problem,
  ProblemAuthoringCatalog,
  ProblemAuthoringState,
  ProblemRollbackReceipt,
  ProblemSaveReceipt,
  ProblemStatusReceipt,
  SaveProblemInput,
} from "@/types/problem";
import type { SampleTestCaseResponse } from "@/types/submission";
import { entityIDSchema } from "@/lib/api/contracts";
import {
  problemPageSchema,
  problemSchema,
  sampleTestCaseListSchema,
} from "@/lib/problems/public-problem-schema";
import {
  problemAuthoringCatalogSchema,
  problemAuthoringStateSchema,
  problemSaveReceiptSchema,
  problemRollbackReceiptSchema,
  problemStatusReceiptSchema,
} from "@/lib/problems/authoring-schema";

export const problemService = {
  // Read
  async find(
    query?: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<Problem>> {
    return api<Paginated<Problem>, QueryOptions | undefined>(
      PROBLEM_API.FIND,
      {
        method: "POST",
        body: query,
        signal,
        schema: problemPageSchema,
      },
    );
  },
  async getById(id: string, signal?: AbortSignal): Promise<Problem> {
    return api<Problem, never>(
      PROBLEM_API.GET(entityIDSchema.parse(id)),
      {
        method: "GET",
        signal,
        schema: problemSchema,
      },
    );
  },
  async getPublicSamples(
    id: string,
    signal?: AbortSignal,
  ): Promise<SampleTestCaseResponse[]> {
    return api<SampleTestCaseResponse[], never>(
      PROBLEM_API.SAMPLES(entityIDSchema.parse(id)),
      {
        method: "GET",
        auth: "none",
        signal,
        schema: sampleTestCaseListSchema,
      },
    );
  },

  // Administrative reads include published and archived records.
  async findForAdmin(
    query?: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<Problem>> {
    return api<Paginated<Problem>, QueryOptions | undefined>(
      PROBLEM_API.ADMIN_FIND,
      {
        method: "POST",
        body: query,
        signal,
        schema: problemPageSchema,
      },
    );
  },
  async getAdminById(id: string, signal?: AbortSignal): Promise<Problem> {
    return api<Problem, never>(
      PROBLEM_API.ADMIN_GET(entityIDSchema.parse(id)),
      {
        method: "GET",
        signal,
        schema: problemSchema,
      },
    );
  },
  async getAuthoringState(
    id: string,
    signal?: AbortSignal,
  ): Promise<ProblemAuthoringState> {
    return api<ProblemAuthoringState, never>(
      PROBLEM_API.ADMIN_AUTHORING(entityIDSchema.parse(id)),
      {
        method: "GET",
        signal,
        schema: problemAuthoringStateSchema,
      },
    );
  },
  async getAuthoringCatalog(
    signal?: AbortSignal,
  ): Promise<ProblemAuthoringCatalog> {
    return api<ProblemAuthoringCatalog, never>(
      PROBLEM_API.ADMIN_AUTHORING_CATALOG,
      {
        method: "GET",
        signal,
        schema: problemAuthoringCatalogSchema,
      },
    );
  },

  // The first save publishes the Problem and creates its first immutable version.
  async create(data: {
    title: string;
    description: string;
    difficulty_id: string;
    cpu_time_limit_ms?: number;
    memory_limit_kb?: number;
    tag_ids?: string[];
  }): Promise<Problem> {
    return api<Problem, typeof data>(PROBLEM_API.CREATE, {
      method: "POST",
      body: {
        ...data,
        difficulty_id: entityIDSchema.parse(data.difficulty_id),
        tag_ids: data.tag_ids?.map((tagID) => entityIDSchema.parse(tagID)),
      },
      schema: problemSchema,
    });
  },
  async save(
    id: string,
    data: SaveProblemInput,
  ): Promise<ProblemSaveReceipt> {
    return api<ProblemSaveReceipt, SaveProblemInput>(
      PROBLEM_API.SAVE(entityIDSchema.parse(id)),
      {
        method: "PUT",
        body: {
          ...data,
          difficulty_id: entityIDSchema.parse(data.difficulty_id),
          tag_ids: data.tag_ids.map((tagID) =>
            entityIDSchema.parse(tagID),
          ),
        },
        schema: problemSaveReceiptSchema,
      },
    );
  },
  async archive(
    id: string,
    data: { expected_version: number; reason: string },
  ): Promise<ProblemStatusReceipt> {
    return api<
      ProblemStatusReceipt,
      { expected_version: number; reason: string }
    >(
      PROBLEM_API.ARCHIVE(entityIDSchema.parse(id)),
      {
        method: "POST",
        body: data,
        schema: problemStatusReceiptSchema,
      },
    );
  },
  async restore(
    id: string,
    data: { expected_version: number; reason: string },
  ): Promise<ProblemStatusReceipt> {
    return api<
      ProblemStatusReceipt,
      { expected_version: number; reason: string }
    >(
      PROBLEM_API.RESTORE(entityIDSchema.parse(id)),
      {
        method: "POST",
        body: data,
        schema: problemStatusReceiptSchema,
      },
    );
  },
  async rollback(
    id: string,
    data: {
      problem_version_id: string;
      expected_version: number;
      reason: string;
    },
  ): Promise<ProblemRollbackReceipt> {
    return api<
      ProblemRollbackReceipt,
      typeof data
    >(PROBLEM_API.ROLLBACK(entityIDSchema.parse(id)), {
      method: "POST",
      body: {
        ...data,
        problem_version_id: entityIDSchema.parse(data.problem_version_id),
      },
      schema: problemRollbackReceiptSchema,
    });
  },
};
