-- Stable identifiers keep local catalog references reproducible.
CREATE OR REPLACE FUNCTION pg_temp.seed_uuid(namespace_id integer, item_id bigint)
RETURNS uuid
LANGUAGE sql
IMMUTABLE
PARALLEL SAFE
AS $$
  SELECT (
    '019c1234-abcd-7' ||
    lpad(to_hex(namespace_id), 3, '0') ||
    '-8000-' ||
    lpad(to_hex(item_id), 12, '0')
  )::uuid
$$;

-- Seed only missing system catalog rows; never clear user data.

-- Insert Elements
INSERT INTO "elements" (id, name, code, description, created_at, updated_at) VALUES
(pg_temp.seed_uuid(5, 1), 'element.metal.name', 'metal', 'element.metal.description', NOW(), NOW()),
(pg_temp.seed_uuid(5, 2), 'element.wood.name', 'wood', 'element.wood.description', NOW(), NOW()),
(pg_temp.seed_uuid(5, 3), 'element.water.name', 'water', 'element.water.description', NOW(), NOW()),
(pg_temp.seed_uuid(5, 4), 'element.fire.name', 'fire', 'element.fire.description', NOW(), NOW()),
(pg_temp.seed_uuid(5, 5), 'element.earth.name', 'earth', 'element.earth.description', NOW(), NOW()) ON CONFLICT DO NOTHING;

-- Insert Difficulties
INSERT INTO "difficulties" (id, name, level, exp_reward, description, created_at, updated_at) VALUES
(pg_temp.seed_uuid(6, 1), 'difficulty.easy.name', 1, 10, 'difficulty.easy.description', NOW(), NOW()),
(pg_temp.seed_uuid(6, 2), 'difficulty.medium.name', 2, 25, 'difficulty.medium.description', NOW(), NOW()),
(pg_temp.seed_uuid(6, 3), 'difficulty.hard.name', 3, 50, 'difficulty.hard.description', NOW(), NOW()) ON CONFLICT DO NOTHING;

-- Insert Levels
INSERT INTO "levels" (id, name, min_exp, description, created_at, updated_at) VALUES
(pg_temp.seed_uuid(7, 1), 'level.mortal.name', 0, 'level.mortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 2), 'level.rogue_cultivator.name', 1000, 'level.rogue_cultivator.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 3), 'level.outer_disciple.name', 5000, 'level.outer_disciple.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 4), 'level.inner_disciple.name', 20000, 'level.inner_disciple.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 5), 'level.core_disciple.name', 100000, 'level.core_disciple.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 6), 'level.true_inheritor.name', 500000, 'level.true_inheritor.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 7), 'level.steward.name', 2000000, 'level.steward.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 8), 'level.elder.name', 10000000, 'level.elder.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 9), 'level.grand_elder.name', 50000000, 'level.grand_elder.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 10), 'level.sect_leader.name', 100000000, 'level.sect_leader.description', NOW(), NOW()),
(pg_temp.seed_uuid(7, 11), 'level.immortal_venerable.name', 500000000, 'level.immortal_venerable.description', NOW(), NOW()) ON CONFLICT DO NOTHING;

-- Insert Ranks
INSERT INTO "ranks" (id, name, min_rating, description, created_at, updated_at) VALUES
(pg_temp.seed_uuid(8, 1), 'rank.qi_refining.name', 0, 'rank.qi_refining.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 2), 'rank.foundation_building.name', 1200, 'rank.foundation_building.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 3), 'rank.golden_core.name', 1400, 'rank.golden_core.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 4), 'rank.nascent_soul.name', 1600, 'rank.nascent_soul.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 5), 'rank.spirit_transformation.name', 1800, 'rank.spirit_transformation.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 6), 'rank.void_refinement.name', 2000, 'rank.void_refinement.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 7), 'rank.body_integration.name', 2200, 'rank.body_integration.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 8), 'rank.great_vehicle.name', 2400, 'rank.great_vehicle.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 9), 'rank.tribulation.name', 2600, 'rank.tribulation.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 10), 'rank.demi_immortal.name', 2800, 'rank.demi_immortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 11), 'rank.earth_immortal.name', 3000, 'rank.earth_immortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 12), 'rank.heavenly_immortal.name', 3200, 'rank.heavenly_immortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 13), 'rank.true_immortal.name', 3400, 'rank.true_immortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 14), 'rank.mystic_immortal.name', 3600, 'rank.mystic_immortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 15), 'rank.great_luo_golden_immortal.name', 3800, 'rank.great_luo_golden_immortal.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 16), 'rank.immortal_venerable.name', 4000, 'rank.immortal_venerable.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 17), 'rank.immortal_emperor.name', 4200, 'rank.immortal_emperor.description', NOW(), NOW()),
(pg_temp.seed_uuid(8, 18), 'rank.dao_ancestor.name', 5000, 'rank.dao_ancestor.description', NOW(), NOW()) ON CONFLICT DO NOTHING;

-- Insert Tags
INSERT INTO "tags" (id, name, created_at, updated_at) VALUES
(pg_temp.seed_uuid(9, 1), 'tag.array.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 2), 'tag.string.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 3), 'tag.hash_map.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 4), 'tag.dynamic_programming.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 5), 'tag.math.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 6), 'tag.sorting.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 7), 'tag.greedy.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 8), 'tag.depth_first_search.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 9), 'tag.breadth_first_search.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 10), 'tag.tree.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 11), 'tag.binary_search.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 12), 'tag.two_pointers.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 13), 'tag.graph.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 14), 'tag.sliding_window.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 15), 'tag.linked_list.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 16), 'tag.divide_and_conquer.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 17), 'tag.dijkstra.name', NOW(), NOW()),
(pg_temp.seed_uuid(9, 18), 'tag.bit_manipulation.name', NOW(), NOW()) ON CONFLICT DO NOTHING;

-- Insert Tag-Element Mapping (tag_id, element_id)
-- Kim (metal/logic): Math, Binary Search, Two Pointers, Sliding Window, Divide and Conquer
-- Mộc (wood/growth): Dynamic Programming, Tree, Greedy
-- Thủy (water/flow): String, Array, Sorting, Linked List
-- Hỏa (fire/explore): Depth-First Search, Breadth-First Search, Graph, Dijkstra
-- Thổ (earth/foundation): Hash Map, Bit Manipulation
INSERT INTO "tag_elements" (tag_id, element_id) VALUES
(pg_temp.seed_uuid(9, 5), pg_temp.seed_uuid(5, 1)),   -- Math → Kim
(pg_temp.seed_uuid(9, 11), pg_temp.seed_uuid(5, 1)),  -- Binary Search → Kim
(pg_temp.seed_uuid(9, 12), pg_temp.seed_uuid(5, 1)),  -- Two Pointers → Kim
(pg_temp.seed_uuid(9, 14), pg_temp.seed_uuid(5, 1)),  -- Sliding Window → Kim
(pg_temp.seed_uuid(9, 16), pg_temp.seed_uuid(5, 1)),  -- Divide and Conquer → Kim
(pg_temp.seed_uuid(9, 4), pg_temp.seed_uuid(5, 2)),   -- Dynamic Programming → Mộc
(pg_temp.seed_uuid(9, 10), pg_temp.seed_uuid(5, 2)),  -- Tree → Mộc
(pg_temp.seed_uuid(9, 7), pg_temp.seed_uuid(5, 2)),   -- Greedy → Mộc
(pg_temp.seed_uuid(9, 2), pg_temp.seed_uuid(5, 3)),   -- String → Thủy
(pg_temp.seed_uuid(9, 1), pg_temp.seed_uuid(5, 3)),   -- Array → Thủy
(pg_temp.seed_uuid(9, 6), pg_temp.seed_uuid(5, 3)),   -- Sorting → Thủy
(pg_temp.seed_uuid(9, 15), pg_temp.seed_uuid(5, 3)),  -- Linked List → Thủy
(pg_temp.seed_uuid(9, 8), pg_temp.seed_uuid(5, 4)),   -- Depth-First Search → Hỏa
(pg_temp.seed_uuid(9, 9), pg_temp.seed_uuid(5, 4)),   -- Breadth-First Search → Hỏa
(pg_temp.seed_uuid(9, 13), pg_temp.seed_uuid(5, 4)),  -- Graph → Hỏa
(pg_temp.seed_uuid(9, 17), pg_temp.seed_uuid(5, 4)),  -- Dijkstra → Hỏa
(pg_temp.seed_uuid(9, 3), pg_temp.seed_uuid(5, 5)),   -- Hash Map → Thổ
(pg_temp.seed_uuid(9, 18), pg_temp.seed_uuid(5, 5)) ON CONFLICT DO NOTHING;  -- Bit Manipulation → Thổ

-- Insert Rarities (Phẩm chất)
INSERT INTO "rarities" (id, name, code, weight, description, created_at, updated_at) VALUES
(pg_temp.seed_uuid(10, 1), 'rarity.common.name', 'common', 75, 'rarity.common.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 2), 'rarity.uncommon.name', 'uncommon', 50, 'rarity.uncommon.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 3), 'rarity.rare.name', 'rare', 35, 'rarity.rare.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 4), 'rarity.epic.name', 'epic', 20, 'rarity.epic.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 5), 'rarity.legendary.name', 'legendary', 12, 'rarity.legendary.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 6), 'rarity.mythic.name', 'mythic', 5, 'rarity.mythic.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 7), 'rarity.transcendent.name', 'transcendent', 2, 'rarity.transcendent.description', NOW(), NOW()),
(pg_temp.seed_uuid(10, 8), 'rarity.origin.name', 'origin', 1, 'rarity.origin.description', NOW(), NOW()) ON CONFLICT DO NOTHING;

-- Minimal immutable trait catalog needed for onboarding offers.
INSERT INTO "traits" (
  id, code, type, name, rarity_id, description,
  display_order, active, version, created_at, updated_at
) VALUES
(pg_temp.seed_uuid(11, 1), 'local_root_bone', 'root_bone', 'trait.local_root_bone.name', pg_temp.seed_uuid(10, 1), 'trait.local_root_bone.description', 0, true, 1, NOW(), NOW()),
(pg_temp.seed_uuid(11, 2), 'local_talent_1', 'talent', 'trait.local_talent_1.name', pg_temp.seed_uuid(10, 1), 'trait.local_talent_1.description', 1, true, 1, NOW(), NOW()),
(pg_temp.seed_uuid(11, 3), 'local_talent_2', 'talent', 'trait.local_talent_2.name', pg_temp.seed_uuid(10, 1), 'trait.local_talent_2.description', 2, true, 1, NOW(), NOW()),
(pg_temp.seed_uuid(11, 4), 'local_talent_3', 'talent', 'trait.local_talent_3.name', pg_temp.seed_uuid(10, 1), 'trait.local_talent_3.description', 3, true, 1, NOW(), NOW()),
(pg_temp.seed_uuid(11, 5), 'local_talent_4', 'talent', 'trait.local_talent_4.name', pg_temp.seed_uuid(10, 1), 'trait.local_talent_4.description', 4, true, 1, NOW(), NOW()),
(pg_temp.seed_uuid(11, 6), 'local_talent_5', 'talent', 'trait.local_talent_5.name', pg_temp.seed_uuid(10, 1), 'trait.local_talent_5.description', 5, true, 1, NOW(), NOW()),
(pg_temp.seed_uuid(11, 7), 'local_talent_6', 'talent', 'trait.local_talent_6.name', pg_temp.seed_uuid(10, 1), 'trait.local_talent_6.description', 6, true, 1, NOW(), NOW())
ON CONFLICT DO NOTHING;

-- Checksums use the same immutable revision payload as the cultivation domain.
INSERT INTO "trait_effect_revisions" (
  id, trait_id, revision, schema_version, effect,
  target_element_ids, checksum, effective_at, created_at
) VALUES
(pg_temp.seed_uuid(12, 1), pg_temp.seed_uuid(11, 1), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":100}'::jsonb, '[]'::jsonb, decode('cdee93a51b4c8687af5fa4fdd9c18079713c0b5ef6ad2d437a6a7aa5fcab78ac', 'hex'), '2026-01-01 00:00:00+00', NOW()),
(pg_temp.seed_uuid(12, 2), pg_temp.seed_uuid(11, 2), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":50}'::jsonb, '[]'::jsonb, decode('90a0c0f097aa11cd43c69c2b1d28e98abfa842b1016568c25787fc6765684e11', 'hex'), '2026-01-01 00:00:00+00', NOW()),
(pg_temp.seed_uuid(12, 3), pg_temp.seed_uuid(11, 3), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":50}'::jsonb, '[]'::jsonb, decode('a3128fdf161b43f7ef75c747f24a0ac261e27a0db6a6413e425a6f4231c296cc', 'hex'), '2026-01-01 00:00:00+00', NOW()),
(pg_temp.seed_uuid(12, 4), pg_temp.seed_uuid(11, 4), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":50}'::jsonb, '[]'::jsonb, decode('c9bec1bd4fae9d4681da4801891d904d1de359797ce386a7754700aa2f47f27e', 'hex'), '2026-01-01 00:00:00+00', NOW()),
(pg_temp.seed_uuid(12, 5), pg_temp.seed_uuid(11, 5), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":50}'::jsonb, '[]'::jsonb, decode('429366a857a435120ece2e93d4b048bf298c1c614b54cd8ef43d8907ca555069', 'hex'), '2026-01-01 00:00:00+00', NOW()),
(pg_temp.seed_uuid(12, 6), pg_temp.seed_uuid(11, 6), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":50}'::jsonb, '[]'::jsonb, decode('8eeda99722f2cb80b3d8ebcb2ebc12383a62142bbcb6dc5f703f002622393088', 'hex'), '2026-01-01 00:00:00+00', NOW()),
(pg_temp.seed_uuid(12, 7), pg_temp.seed_uuid(11, 7), 1, 1, '{"v":1,"kind":"exp_multiplier","scope":"all","multiplier_delta_bps":50}'::jsonb, '[]'::jsonb, decode('f2fe91bb25e53a58e1c58944d75e5851baa1cd9862e83553d83523b0e395ed28', 'hex'), '2026-01-01 00:00:00+00', NOW())
ON CONFLICT DO NOTHING;

