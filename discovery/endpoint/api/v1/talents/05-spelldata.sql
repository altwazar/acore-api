-- spellData (stage 10 follow-up): the substitution data behind the rank tooltip templates.
--
-- The rank descriptions are tooltip templates - "$s1%", "Lasts $d.", "${0.36*$mw}" - and
-- the catalog answers them verbatim. This file measures what the database can PROVE about
-- the codes, so the catalog can ship the raw effect columns (the spellData map) and the
-- front can expand the deterministic codes itself. It runs on the research database; the
-- numbers in the comments are the research database.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/talents/05-spelldata.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. The token alphabet of the 2243 class-tree rank spells (measured over description_loc0
-- with grep -oP '\$\{[^}]*\}|\$<[^>]*>|\$[a-zA-Z][a-zA-Z0-9]*'):
--   $s1 1530, $s2 687, $s3 144 | $h 236 + $h1 9 | $d 74 + $D 1 | $n 6 | $a1 4 + $a2 3 |
--   $mN ~20 | $o1 4 + $o2 3 | $t1 1 | $b1 5 + $b3 3 | $x1 1 | $u 1 | $lsec 3 | $lpoint 1 |
--   ${...} 80 (formulas over $mN and caster stats $mw/$AP/$SPH/$RAP - the stats are NOT in
--   the database) | $<name> 9 (client-side named variables) | $?sNNNN[..][..] 1
--   (Conflagrate conditional) | $G...; 1 (gender) | $/1000;S1 + $lsec:secs; a few
--   (Permafrost, broken client plural markup). The spell-qualified form $NNNNsN/$NNNNd/
--   $NNNNmN closes over other spells - section 5.
-- The rest of this file resolves the families that ARE deterministic from the data.

-- 2. $sN is the effect SLOT N: effect1* -> $s1, effect2* -> $s2, effect3* -> $s3. The
-- order of appearance in the text is irrelevant - Arcane Subtlety (11210) writes "$s2%
-- ... dispelled ... threat ... by $s1%" while effect1 is the threat modifier and effect2
-- the dispel one; the values follow the slots, not the sentence. No rank spell uses $s1
-- while effect1Id = 0:
SELECT COUNT(*) AS s1_without_effect1
  FROM aowow.dbc_spell s
 WHERE s.id IN (SELECT d.rank1 FROM aowow.dbc_talent d JOIN aowow.dbc_talenttab tt ON tt.id = d.tabId
                WHERE tt.classMask <> 0 AND d.rank1 <> 0)
   AND s.effect1Id = 0 AND s.effect2Id <> 0 AND s.description_loc0 LIKE '%$s1%';
-- research: 0.

-- The stored value is the DISPLAY value minus one (the classic Spell.dbc offset), on both
-- sides of the sign; the client prints the absolute value where the sentence already says
-- "reduce". Verified on rank series against the live tooltips of these spells:
--   Power Infusion 10060:      19 / -21  -> "by 20%" / "by 20%"
--   Frost Warding 11189:       24 / 14   -> "by 25%" / "15% chance" (50/30 at rank 2: 49/29)
--   Magic Attunement 11247:    24 / 2    -> "by 25%" / "by 3 yards" (rank 2: 49/5 -> 50/6)
--   Burning Soul 11083:        34 / -11  -> "by 35%" / "by 10%"     (rank 2: 69/-21 -> 70/20)
-- procChance carries the same offset ($h family): Impact 11103 stores 4 -> "a 5% chance",
-- Sword Specialization 12281 stores 2 -> "3%" (3.3.5 weapon procs are a flat 3%).
SELECT id, name_loc0, effect1BasePoints, effect2BasePoints, procChance
  FROM aowow.dbc_spell WHERE id IN (10060, 11189, 11247, 11083, 11103, 12281) ORDER BY id;
-- dieSides > 1 renders a range ("between X and Y"): X = basePoints + 1, Y = X + dieSides - 1.

-- basePoints lives in the SLOT even when the effect itself was removed, and the client
-- reads $sN from the slot regardless of effectId: 16 rank spells carry "$s2" with
-- effect2Id = 0, 19 carry "$s3" with effect3Id = 0, and 34 of those 35 slot reads are
-- non-zero - that number IS the tooltip value. Blessing of Sanctuary 20911: effect1 is
-- the -4 -> "-3%" damage aura, the "$s2%" strength/stamina lives in the empty slot 2
-- (bp 9 -> 10); Heart of the Wild 17003 keeps "$s3" in empty slot 3 (bp 1 -> 2%); Mana
-- Tide Totem 16190 takes its "$s2%" health from empty slot 2 (bp 9 -> 10). spellData
-- exports all three slots unconditionally, so these codes expand - effectId does not.
SELECT COUNT(*) AS s2_dead_slot FROM aowow.dbc_spell
 WHERE id IN (SELECT spell FROM aowow.aowow_talents)
   AND description_loc0 LIKE '%$s2%' AND effect2Id = 0;
SELECT COUNT(*) AS s3_dead_slot FROM aowow.dbc_spell
 WHERE id IN (SELECT spell FROM aowow.aowow_talents)
   AND description_loc0 LIKE '%$s3%' AND effect3Id = 0;
SELECT COUNT(*) AS bp_nonzero_in_dead FROM aowow.dbc_spell
 WHERE id IN (SELECT spell FROM aowow.aowow_talents)
   AND ((description_loc0 LIKE '%$s2%' AND effect2Id = 0 AND effect2BasePoints <> 0)
     OR (description_loc0 LIKE '%$s3%' AND effect3Id = 0 AND effect3BasePoints <> 0));
SELECT id, name_loc0, effect1Id, effect1BasePoints, effect2Id, effect2BasePoints,
       effect3Id, effect3BasePoints
  FROM aowow.dbc_spell WHERE id IN (20911, 17003, 16190);
-- research: 16, 19, 34.

-- 3. $d/$D: dbc_spell.durationId -> dbc_spellduration.baseTime, milliseconds, NO offset
-- (Improved Counterspell silence 18469 -> 2000 = "for 2 sec"). There is no id 0 row in
-- dbc_spellduration (instant spells simply carry durationId 0), so the read is a LEFT JOIN
-- and the API answers 0; baseTime can also be 2147483647 ("Until cancelled" - the client
-- sentinel) or negative (-600000 minimum in the table).
SELECT COUNT(*) AS duration_id0_rows FROM aowow.dbc_spellduration WHERE id = 0;
SELECT id, name_loc0, durationId FROM aowow.dbc_spell WHERE id = 18469;
SELECT id, baseTime FROM aowow.dbc_spellduration WHERE id = 39;
-- research: 0 rows for id 0; 18469 -> durationId 39 -> baseTime 2000.

-- 4. The smaller families, all on the same columns:
--   $h/$h1/$b1  dbc_spell.procChance ("Gives you a $h% chance ...")
--   $n          dbc_spell.procCharges (Holy Shield: "$n charges")
--   $a1/$a2/$a3 effect radius: effectNRadiusId -> dbc_spellradius.radiusMin/radiusMax,
--               yards; no id 0 row here either (Piercing Howl 12323 -> radiusId 13 -> 10)
--   $tN         effectNPeriode (milliseconds; Bladestorm "every $t1 sec")
--   $oN         the periodic effect's value (same basePoints read of the DoT effect)
--   $mN/$MN     effectNMiscValue / effectNMiscValueB
--   $xN         effectNChainTarget
SELECT s.id, s.name_loc0, s.effect1RadiusId, r.radiusMin, r.radiusMax
  FROM aowow.dbc_spell s LEFT JOIN aowow.dbc_spellradius r ON r.id = s.effect1RadiusId
 WHERE s.id = 12323;
SELECT COUNT(*) AS radius_id0_rows FROM aowow.dbc_spellradius WHERE id = 0;
-- research: 12323 -> 13 -> 10/10; 0 rows for id 0.

-- 5. Spell-qualified tokens ($67s1, $7001d, $53817s1, ${$7001m1*3*$<mult>}) reference OTHER
-- spells - usually the trigger aura or silence spell of the talent's proc. One hop of
-- closure over the rank descriptions answers the whole set (referenced spells' own
-- descriptions are never shown, only their effect columns):
WITH RECURSIVE refs AS (
  SELECT s.id AS sid, s.description_loc0 AS descr, 1 AS pos,
         REGEXP_SUBSTR(s.description_loc0, '\\$[0-9]+', 1, 1) AS tok
    FROM aowow.dbc_spell s
   WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
  UNION ALL
  SELECT sid, descr, pos + 1, REGEXP_SUBSTR(descr, '\\$[0-9]+', 1, pos + 1) FROM refs WHERE tok IS NOT NULL
)
SELECT COUNT(DISTINCT CAST(SUBSTRING(tok, 2) AS UNSIGNED)) AS ref_ids,
       COUNT(DISTINCT CASE WHEN CAST(SUBSTRING(tok, 2) AS UNSIGNED) IN
             (SELECT spell FROM aowow.aowow_talents)
             THEN CAST(SUBSTRING(tok, 2) AS UNSIGNED) END) AS refs_already_rank
  FROM refs WHERE tok IS NOT NULL;
-- research: 433 distinct ids, 48 already rank spells - 385 extra spells join the spell
-- fixture. One id is shorter than four digits ($67, the stun spell Vindication points at);
-- the regex catches no false positives (no bare $1/$1000 anywhere: the other dollar forms
-- start with a letter, '<', '{' or '/'). Every referenced id exists in dbc_spell.

-- 6. Fixture sizes after this change (scripts/make-seed.sh computes the closure with the
-- same regex): 27-aowow-spell-talent.sql 2310 -> 2695 rows, 28-aowow-spellduration.sql
-- 29 rows (durationIds of those spells, 717 spells reference them),
-- 29-aowow-spellradius.sql 12 rows.

-- 7. The API read (db/queries/talenttrees/talenttrees.sql, ListSpellData) is an IN-list on
-- the PRIMARY of dbc_spell plus three LEFT JOINs to the two one-thousand-row DBC mirrors;
-- the service adds the closure ids parsed from the tree's rank descriptions (Go regexp
-- `\$[0-9]+`, same set as section 5) and answers one spellData map per tree: every rank
-- spell of the tree plus every id its descriptions reference. The +1 offsets and the
-- sentinels travel UNAPPLIED - rules for the front, spelled out in openapi.yaml.
