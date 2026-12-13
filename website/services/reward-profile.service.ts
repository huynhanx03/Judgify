import { REWARD_PROFILE_API } from "@/constants/api/cultivation";
import { api } from "@/lib/api/client";
import { rewardProfileSchema } from "@/lib/cultivation/reward-profile-schema";
import type { RewardProfileResponse } from "@/types/cultivation";

export const rewardProfileService = {
  current(signal?: AbortSignal): Promise<RewardProfileResponse> {
    return api<RewardProfileResponse, never>(REWARD_PROFILE_API.CURRENT, {
      method: "GET",
      signal,
      schema: rewardProfileSchema,
    });
  },
};
