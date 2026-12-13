import assert from "node:assert/strict";
import { test } from "vitest";

import { rewardProfileSchema } from "@/lib/cultivation/reward-profile-schema";

const effectiveAt = "2026-08-01T11:59:59.000Z";

function trait(index: number, type: "root_bone" | "talent", slotOrder: number) {
  const suffix = (index + 32).toString(16).padStart(2, "0");
  return {
    trait_id: `019f6abb-8dd5-7581-8449-2b9ad77873${suffix}`,
    trait_code: `${type}_${index}`,
    trait_type: type,
    trait_name: `${type} ${index}`,
    rarity_code: "rare",
    rarity_name: "Rare",
    slot: type,
    slot_order: slotOrder,
    effect_revision: {
      id: `019f6abb-8dd5-7581-8449-2b9ad77874${suffix}`,
      revision: 1,
      effect: { v: 1, kind: "exp_bonus", scope: "all", flat_bonus: 10 },
      checksum: `${index + 1}`.repeat(64),
      effective_at: effectiveAt,
    },
  };
}

const traits = [
  trait(0, "root_bone", 0),
  trait(1, "talent", 0),
  trait(2, "talent", 1),
  trait(3, "talent", 2),
];

test("reward profile accepts one root bone and three ordered talents", () => {
  const parsed = rewardProfileSchema.parse({ traits });
  assert.equal(parsed.traits.length, 4);
  assert.deepEqual(
    parsed.traits.filter((item) => item.slot === "talent").map((item) => item.slot_order),
    [0, 1, 2],
  );
});

test("reward profile rejects duplicate traits and invalid slot topology", () => {
  assert.throws(() => rewardProfileSchema.parse({ traits: [traits[0], traits[1], traits[2], traits[2]] }));
  assert.throws(() => rewardProfileSchema.parse({ traits: traits.map((item, index) => index === 3 ? { ...item, slot_order: 1 } : item) }));
  assert.throws(() => rewardProfileSchema.parse({ traits: traits.slice(0, 3) }));
});
