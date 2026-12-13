import { Separator } from "@/components/ui/separator";
import { TEXT } from "@/constants/text";
import { TraitCard } from "@/modules/cultivation/trait-card";
import type {
  RewardProfileResponse,
  RewardProfileTrait,
} from "@/types/cultivation";

function traitCardData(trait: RewardProfileTrait) {
  return {
    id: trait.trait_id,
    type: trait.trait_type,
    name: trait.trait_name,
    description: trait.description,
    rarity: {
      code: trait.rarity_code,
      name: trait.rarity_name,
    },
    effect_revision: trait.effect_revision,
  };
}

export function RewardProfileSummary({
  profile,
}: {
  profile: RewardProfileResponse;
}) {
  return (
    <RewardProfileTraitGrid traits={profile.traits} idPrefix="profile" />
  );
}

export function RewardProfileTraitGrid({
  traits,
  idPrefix,
}: {
  traits: RewardProfileTrait[];
  idPrefix: string;
}) {
  const root = traits.find((trait) => trait.slot === "root_bone");
  const talents = traits
    .filter((trait) => trait.slot === "talent")
    .sort((left, right) => left.slot_order - right.slot_order);
  return (
    <div className="space-y-5">
      {root ? (
        <section aria-labelledby={`reward-profile-root-${idPrefix}`}>
          <h3
            id={`reward-profile-root-${idPrefix}`}
            className="mb-3 text-xs font-bold tracking-wider text-muted-foreground uppercase"
          >
            {TEXT.AUTH.TRAIT_ROOT_BONE}
          </h3>
          <TraitCard trait={traitCardData(root)} variant="compact" />
        </section>
      ) : null}
      <Separator />
      <section aria-labelledby={`reward-profile-talents-${idPrefix}`}>
        <h3
          id={`reward-profile-talents-${idPrefix}`}
          className="mb-3 text-xs font-bold tracking-wider text-muted-foreground uppercase"
        >
          {TEXT.PROFILE.TALENTS_LABEL}
        </h3>
        <div className="grid gap-2 md:grid-cols-3">
          {talents.map((trait) => (
            <TraitCard
              key={trait.trait_id}
              trait={traitCardData(trait)}
              variant="compact"
            />
          ))}
        </div>
      </section>
    </div>
  );
}
