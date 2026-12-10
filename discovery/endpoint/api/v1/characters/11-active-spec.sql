-- The active talent group of a character: where it is stored and what the card can say.
--
-- The card reports the builds of a character as talents.specs[] (10-talent-points.sql);
-- this file measures whether it can also say which build the character is standing in
-- right now, and whether a character has a second build at all. It runs on both the
-- research database and the test database (the schema names are the same there); the
-- numbers in the comments are labelled per database.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/characters/11-active-spec.sql
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/characters/11-active-spec.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Every column of the five API schemas that mentions a talent group or a spec. The
--    list matters because the natural guesses (a "current spec" flag in character_talent,
--    a spec column in the equipment or spell caches) do not exist.
SELECT table_schema, table_name, column_name, column_type
  FROM information_schema.columns
 WHERE table_schema IN ('acore_auth', 'acore_characters', 'acore_playerbots', 'acore_world')
   AND (column_name LIKE '%spec%' OR column_name LIKE '%talent%')
 ORDER BY table_schema, table_name, column_name;
-- research database, the rows that are about talent groups at all:
--   acore_characters.character_action.spec          - the action bar of one group, 0-based
--   acore_characters.character_glyphs.talentGroup   - glyphs of one group, 0-based
--   acore_characters.character_spell.specMask       - the groups a spell belongs to, bitmask
--   acore_characters.character_talent.specMask      - the groups a talent belongs to, bitmask
--   acore_characters.characters.activeTalentGroup   - the group the character is standing in
--   acore_characters.characters.talentGroupsCount   - how many groups the character has
-- Everything else is noise: pet talent masks, loot template groups, playerbots' own bis
-- tables (playerbots_bis_gear.spec_name is a recommendation list, not a character state).
-- Both characters columns are NOT NULL with defaults 1 and 0, so neither needs a NULL path
-- in the generated Go.

-- 2. What the two characters columns hold over the whole roster, and the invariant the
--    engine keeps between them (activeTalentGroup < talentGroupsCount).
SELECT COUNT(*) AS characters,
       MIN(talentGroupsCount) AS min_groups, MAX(talentGroupsCount) AS max_groups,
       MIN(activeTalentGroup) AS min_active, MAX(activeTalentGroup) AS max_active,
       SUM(activeTalentGroup >= talentGroupsCount) AS active_out_of_range
  FROM acore_characters.characters;
-- research: 2507 characters, groups 1..1, active 0..0, 0 rows out of range. The fixtures
-- keep the invariant too (58 characters), with 2507 as their two-group case of section 6.
--
-- So on this server the flag carries no information today: every character has exactly one
-- group and the active one is group 0. That is the state of the roster, not of the storage -
-- the columns exist because the engine keeps two groups side by side, and the rest of this
-- file measures that the second group is really absent everywhere, not merely unused by the
-- flag.

-- 3. The second group is absent from every table that could materialize it. A character with
--    two groups would have rows on the other side of each of these indexes.
SELECT (SELECT COUNT(*) FROM acore_characters.character_talent WHERE specMask & 2) AS talent_rows_of_group_2,
       (SELECT COUNT(*) FROM acore_characters.character_glyphs WHERE talentGroup = 1) AS glyph_rows_of_group_1,
       (SELECT COUNT(*) FROM acore_characters.character_action WHERE spec = 1) AS action_rows_of_spec_1;
-- research: 0, 0, 0. The same three counts in the fixtures are 7, 0, 0: only the synthesized
-- talent rows of 2507 (10-talent-points.sql, 9) live on the second side.
SELECT specMask, COUNT(*) AS rows_count
  FROM acore_characters.character_spell
 GROUP BY specMask ORDER BY specMask;
-- research: 17647 rows with mask 0, 8970 with mask 1, 266184 with mask 255 (TAB_ALL: the
-- spells of no particular group), and no mask 2 or 3 at all.

-- 4. character_spell.specMask cannot be read as "the active group": the two tables are not a
--    mirror of each other. Most talent spells are passive and are rebuilt from
--    character_talent at load, so they never reach character_spell.
SELECT COUNT(*) AS talent_rows,
       SUM(s.spell IS NULL) AS with_no_character_spell_row
  FROM acore_characters.character_talent AS t
  LEFT JOIN acore_characters.character_spell AS s ON s.guid = t.guid AND s.spell = t.spell;
SELECT t.guid, COUNT(*) AS talents, COUNT(s.spell) AS also_in_character_spell
  FROM acore_characters.character_talent AS t
  LEFT JOIN acore_characters.character_spell AS s ON s.guid = t.guid AND s.spell = t.spell
 WHERE t.guid IN (2507, 346, 112)
 GROUP BY t.guid ORDER BY t.guid;
-- research: 29055 talent rows, 24736 of them have no character_spell row; of the talents that
-- do, all carry specMask 1 (the only group that exists). Per character it is a small part:
-- 2507 9 talents of which 1, 346 26 of which 3, 112 25 of which 5. A derived "active spec"
-- from this table would be guessing, so the card reads characters.activeTalentGroup instead.

-- 5. The numbering, which is the trap in these two fields. The engine counts groups 0 and 1
--    (activeTalentGroup, character_action.spec, character_glyphs.talentGroup); the bitmask
--    columns store the group as a bit, so group n is bit 1 << n; the card's talents.specs[].spec
--    is that bit, because a bit is the only identifier shared with character_talent
--    (10-talent-points.sql, 3). Hence the rule the service implements:
--
--   hasSecondBuild = talentGroupsCount > 1                      - characters.talentGroupsCount
--   activeSpec     = activeTalentGroup + 1                       - only when hasSecondBuild
--
-- activeSpec is absent for a one group character rather than 1: with one build the answer is
-- constant and says nothing, and writing it would present a fixture of this server as a fact
-- about the character. hasSecondBuild is a real column of every row, so it is always present,
-- false included.
--
-- The two are not the same statement as len(specs): talentGroupsCount > 1 says the character
-- has a second group, and that group can still hold no points at all, in which case specs
-- lists one entry while activeSpec names the empty second one. The contract says so instead
-- of dropping the field: which group is active is a fact about the character, and which
-- groups hold points is a fact about the talents.
--
-- Switching groups does not move or renumber the talent rows: specMask is a set and the
-- engine ORs the group bit into the row the other group already has, so a build keeps its
-- bit forever (10-talent-points.sql, 3). Nothing here is "always spec1 and they swap places".

-- 6. The fixtures make one character a real two group case, because the synthesized second
--    build of 2507 could not exist otherwise: scripts/make-seed.sh exports his two columns as
--    talentGroupsCount = 2 and activeTalentGroup = 1 (an expression in the SELECT list, every
--    other character keeps the exported value). His card therefore answers hasSecondBuild
--    true and activeSpec 2, and 2 is also a member of his specs, whose second entry has the
--    13 points of that build.
SELECT guid, name, level, talentGroupsCount, activeTalentGroup,
       talentGroupsCount > 1 AS has_second_build, activeTalentGroup + 1 AS active_spec
  FROM acore_characters.characters
 WHERE guid IN (2507, 346, 506);
-- test database: 2507 Keles 2 / 1, 346 Zanlatha and 506 Amaneia 1 / 0. Over all 58 fixture
-- characters: one with has_second_build, 57 without.

-- 7. The same over the whole roster, for the record of what the field answers in practice:
SELECT talentGroupsCount > 1 AS has_second_build, COUNT(*) AS characters
  FROM acore_characters.characters GROUP BY 1 ORDER BY 1 DESC;
-- research: 0 characters with two groups, 2507 with one; the test database answers 1 and 57.
-- Adding the two fields to the card costs nothing on top of the base query: both columns
-- belong to the same row of characters the card already reads, so no query and no index
-- change (07-card.sql, 9 keeps the timings).
