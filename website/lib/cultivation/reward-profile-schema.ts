import {
  arraySchema,
  enumSchema,
  integerSchema,
  optionalSchema,
  strictObjectSchema,
  stringSchema,
  type Schema,
} from "@/lib/api/schema";
import { entityIDSchema } from "@/lib/api/contracts";
import { traitEffectRevisionSchema, traitTypeSchema } from "@/lib/cultivation/trait-schema";
import type { RewardProfileResponse, RewardProfileTrait } from "@/types/cultivation";

const rewardProfileTraitSchema = strictObjectSchema({
  trait_id: entityIDSchema,
  trait_code: stringSchema({ minimumLength: 1, maximumLength: 64 }),
  trait_type: traitTypeSchema,
  trait_name: stringSchema({ minimumLength: 1, maximumLength: 100 }),
  description: optionalSchema(stringSchema({ maximumLength: 500 })),
  rarity_code: stringSchema({ minimumLength: 1, maximumLength: 20 }),
  rarity_name: stringSchema({ minimumLength: 1, maximumLength: 50 }),
  slot: enumSchema(["root_bone", "talent"] as const),
  slot_order: integerSchema({ minimum: 0, maximum: 2 }),
  effect_revision: traitEffectRevisionSchema,
}) as Schema<RewardProfileTrait>;

function assertRewardProfileTraits(traits: RewardProfileTrait[], path: string): void {
  if (traits.length !== 4) {
    throw new TypeError(`${path}: reward profile must contain four traits`);
  }
  const identities = new Set<string>();
  const talentOrders: number[] = [];
  let roots = 0;
  for (const trait of traits) {
    if (identities.has(trait.trait_id)) {
      throw new TypeError(`${path}: duplicate reward profile trait`);
    }
    identities.add(trait.trait_id);
    if (trait.slot === "root_bone") {
      if (trait.trait_type !== "root_bone" || trait.slot_order !== 0) {
        throw new TypeError(`${path}: invalid root-bone assignment`);
      }
      roots += 1;
    } else {
      if (trait.trait_type !== "talent") {
        throw new TypeError(`${path}: invalid talent assignment`);
      }
      talentOrders.push(trait.slot_order);
    }
  }
  talentOrders.sort((left, right) => left - right);
  if (
    roots !== 1 ||
    talentOrders.length !== 3 ||
    talentOrders.some((value, index) => value !== index)
  ) {
    throw new TypeError(`${path}: invalid reward profile slot topology`);
  }
}

const responseSchema = strictObjectSchema({
  traits: arraySchema(rewardProfileTraitSchema, { maximumLength: 4 }),
});

export const rewardProfileSchema: Schema<RewardProfileResponse> = {
  parse(value: unknown, path = "$" ): RewardProfileResponse {
    const profile = responseSchema.parse(value, path);
    assertRewardProfileTraits(profile.traits, `${path}.traits`);
    return profile as RewardProfileResponse;
  },
};
