-- Dictionaries the character card needs (stage 9): arena brackets, talent trees, skills, bot types.
--
-- The card has to label four things the server database does not label: what an arena bracket is
-- called, what a talent tree is called, what a skill is called, and what a bot type code means.
-- This file shows where each dictionary comes from and why it lives in Go instead of being read by
-- a query. The statements run on both the research database and the test database.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/characters/08-dictionaries.sql
--
-- Text policy: names shown by the API come from the acore_* schemas, aowow is a numeric reference
-- only. acore_world has no skillline or talenttab tables at all, its achievement_dbc has 4 rows and
-- only item_template(_locale) is filled, so there is nothing there to read these names from. The
-- dictionaries are therefore built once from aowow and live in internal/catalog; the card's queries
-- read only numbers from aowow (achievement points, the talent tree number), never text.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Arena brackets: character_arena_stats.slot and arena_team.type are the same three-way split
-- written down twice. The rating of a character per bracket lives in character_arena_stats.slot
-- 0/1/2, the size of a team lives in arena_team.type 2/3/5. There is no arithmetic between the
-- two numberings - the correspondence is a table: 2v2 is slot 0 and type 2, 3v3 is slot 1 and
-- type 3, 5v5 is slot 2 and type 5 (so type 5 does not become slot 3). It is proved by the
-- personal rating of a membership: arena_team_member.personalRating equals
-- character_arena_stats.matchMakerRating in the stats row of the bracket the team plays in, and
-- in no other row -
-- 84/84 for 2v2, 123/123 for 3v3, 120/120 for 5v5, and no match in any of the other pairs.
SELECT t.type, s.slot, COUNT(*) AS pairs, SUM(m.personalRating = s.matchMakerRating) AS equal
  FROM acore_characters.arena_team_member AS m
  INNER JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId
  INNER JOIN acore_characters.character_arena_stats AS s ON s.guid = m.guid
 GROUP BY t.type, s.slot
 ORDER BY t.type, s.slot;

-- Only slots 0/1/2 exist and no rating is zero; a character holds any subset of them, which is why
-- the card lists only the brackets that have a row.
SELECT slot, COUNT(*) AS rows_, COUNT(DISTINCT guid) AS chars, MIN(matchMakerRating) AS mmr_min,
       MAX(matchMakerRating) AS mmr_max, SUM(matchMakerRating = 0) AS mmr_zero, MAX(maxMMR) AS max_mmr
  FROM acore_characters.character_arena_stats
 GROUP BY slot ORDER BY slot;
SELECT slots, COUNT(*) AS chars FROM (
  SELECT guid, GROUP_CONCAT(slot ORDER BY slot) AS slots
    FROM acore_characters.character_arena_stats GROUP BY guid) AS per_character
 GROUP BY slots ORDER BY slots;
-- 105/168/124 rows in slots 0/1/2, MMR 1011..2000, no zeros; the sets of slots a character has:
-- only 0 - 85 characters, only 1 - 136, only 2 - 100, 0+1 - 12, 0+2 - 4, 1+2 - 16, all three - 4.

-- Team types are the same three values, team names are ASCII (fixtures and sorting both care).
SELECT type, COUNT(*) AS teams, MIN(rating) AS rating_min, MAX(rating) AS rating_max,
       MIN(CHAR_LENGTH(name)) AS name_min, MAX(CHAR_LENGTH(name)) AS name_max,
       SUM(name REGEXP '[^ -~]') AS name_non_ascii
  FROM acore_characters.arena_team
 GROUP BY type ORDER BY type;
-- 42 teams of 2v2, 41 of 3v3, 24 of 5v5; team ratings 1011..2000; names 4..22 characters, ASCII only.

-- The Go dictionary: internal/catalog/brackets.go holds the table from both sides - the team
-- type (2, 3, 5) and the stats slot (0, 1, 2) both map to the bracket key "2v2", "3v3", "5v5".
-- Like the other enums the response carries both the code and the key (`type: 3`,
-- `bracket: "3v3"`).

-- 2. Talent trees: aowow.aowow_talents gives the tree number, aowow.dbc_talenttab gives its name.
-- A row of aowow_talents has tab = 0/1/2, the number of the tree inside a class; the name of that
-- tree exists only in dbc_talenttab. It has 33 rows: 30 are the three trees of the ten classes
-- (classMask = 2^(class-1)) and 3 are hunter pet families with classMask = 0 (creatureFamilyMask
-- 1/2/4 = Ferocity, Tenacity, Cunning). tabNumber is counted from 0, exactly like tab.
SELECT id, classMask, creatureFamilyMask, tabNumber, name_loc0, iconId,
       CHAR_LENGTH(IFNULL(name_loc8, '')) AS ru_len
  FROM aowow.dbc_talenttab
 ORDER BY classMask, tabNumber;
-- name_loc8 is empty in all 33 rows, so the dictionary has one variant and `?locale=` does not
-- change the card.
-- The class of a tab is its bit: POW(2, class - 1) & classMask.
SELECT class, tab, COUNT(*) AS spells FROM aowow.aowow_talents GROUP BY class, tab ORDER BY class, tab;
-- class 0 (the 115 pet rows) never appears in the card: pet spells are absent from character_talent
-- on the roster and in the fixtures, and the reference class always equals the character class.
SELECT SUM(a.class = 0) AS pet_rows, SUM(a.class <> 0 AND a.class <> c.class) AS class_mismatch,
       COUNT(*) AS joined_rows
  FROM acore_characters.character_talent AS t
  INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
  INNER JOIN acore_characters.characters AS c ON c.guid = t.guid;
-- 0 and 0 out of 29 055, so a dictionary keyed by (class, tab) covers every talent of every card.

-- 3. Skills: aowow.aowow_skillline (150 rows) gives the names, and its categoryId is also what the
-- response groups and sorts by.
SELECT COUNT(*) AS rows_, SUM(name_loc0 IS NULL OR name_loc0 = '') AS name_en_empty,
       SUM(name_loc8 IS NULL OR name_loc8 = '') AS name_ru_empty,
       SUM(name_loc0 REGEXP '[^ -~]') AS name_non_ascii
  FROM aowow.aowow_skillline;
-- 150 rows, the English name filled in every row, no Russian name anywhere (name_loc8 is empty),
-- ASCII only.

-- categoryId is a number and no table maps it to a name - neither in aowow (it has category tables
-- for achievements, item limits and totems only) nor in acore_world. The labels below are ours,
-- chosen from what the category contains, and the listing shows that choice.
SELECT categoryId, COUNT(*) AS skills, MIN(Id) AS id_min, MAX(Id) AS id_max,
       GROUP_CONCAT(CONCAT(Id, '=', name_loc0) ORDER BY Id SEPARATOR ', ') AS members
  FROM aowow.aowow_skillline
 GROUP BY categoryId ORDER BY categoryId;
-- 6  weapons, 18 lines: 43 Swords, 44 Axes, 45 Bows, 46 Guns, 54 Maces, 55 Two-Handed Swords,
--    95 Defense, 118 Dual Wield, 136 Staves, 160 Two-Handed Maces, 162 Unarmed, 172 Two-Handed
--    Axes, 173 Daggers, 176 Thrown, 226 Crossbows, 228 Wands, 229 Polearms, 473 Fist Weapons
-- 7  class, 77 lines: the specializations of the classes (26 Arms, 6 Frost, 613 Discipline, ...)
--    and the pet skill lines (188 Pet - Imp, 270 Pet - Generic Hunter, ...), plus 633 Lockpicking
-- 8  armor, 5 lines: 293 Plate Mail, 413 Mail, 414 Leather, 415 Cloth, 433 Shield
-- 9  secondary, 24 lines: racial lines (101 Dwarven Racial, ...), 129 First Aid, 356 Fishing,
--    185 Cooking, 155 Swimming, 142 Survival and the riding lines (762 Riding, 148 Horse Riding)
-- 10 languages, 14 lines: 98 Language: Common ... 759 Language: Draenei
-- 11 professions, 11 lines: 164 Blacksmithing, 165 Leatherworking, 171 Alchemy, 182 Herbalism,
--    186 Mining, 197 Tailoring, 202 Engineering, 333 Enchanting, 393 Skinning, 755 Jewelcrafting,
--    773 Inscription
-- 12 generic, 1 line: 183 GENERIC (DND), a placeholder of the DBC that characters really have as a
--    skill, so it still needs a label

-- Every skill of every character resolves in the reference, and the whole reference is only 150
-- rows, which is what makes a Go dictionary cheap.
SELECT COUNT(DISTINCT sk.skill) AS skills_in_roster, SUM(l.Id IS NULL) AS unresolved,
       COUNT(*) AS rows_
  FROM acore_characters.character_skills AS sk
  LEFT JOIN aowow.aowow_skillline AS l ON l.Id = sk.skill;
-- 93 distinct skills, 0 unresolved, 76 285 rows.

-- aowow also has the DBC copy of the same table (dbc_skillline, also 150 rows, categoryId without
-- names). It disagrees with aowow_skillline on two category assignments and one name out of 150, so
-- the dictionary uses aowow_skillline - the table the server's aowow module actually uses.
SELECT COUNT(*) AS joined, SUM(d.categoryId <> s.categoryId) AS category_differs,
       SUM(IFNULL(d.name_loc0, '') <> IFNULL(s.name_loc0, '')) AS name_differs
  FROM aowow.dbc_skillline AS d
  INNER JOIN aowow.aowow_skillline AS s ON s.Id = d.id;

-- 4. Bot types: the code lives in acore_playerbots.playerbots_account_type and its meaning is in
-- the column comment of db/schema (0 = unassigned, 1 = RNDbot, 2 = AddClass); no table holds it.
SELECT account_type, COUNT(*) AS accounts
  FROM acore_playerbots.playerbots_account_type
 GROUP BY account_type ORDER BY account_type;
-- 200 accounts of type 1 (RNDbot) and 50 of type 2 (AddClass); the default 0 has no rows.
-- The Go dictionary: internal/catalog/bottypes.go maps 0 unassigned, 1 RNDbot, 2 AddClass.

-- 5. What is not a dictionary: guild names, guild rank names (guild.name, guild_rank.rname) and
-- arena team names belong to the server itself and come from the database with the row. The rank
-- names of this server are these:
SELECT DISTINCT rname FROM acore_characters.guild_rank ORDER BY rname;

-- 6. The dictionaries as Go gets them. Both are maps keyed by the database numbers, the values are
-- the English texts because they are the only texts in the database:
--   internal/catalog/skilllines.go  <- SELECT Id, categoryId, name_loc0 FROM aowow.aowow_skillline ORDER BY Id
--   internal/catalog/talenttrees.go <- SELECT classMask, tabNumber, name_loc0 FROM aowow.dbc_talenttab
--                                       WHERE classMask <> 0 ORDER BY classMask, tabNumber
-- The keys (skill id, categoryId, class, tab, slot, type, account_type) are server numbers, the
-- texts are aowow reference text. Rebuilding the reference changes the maps only: no card query
-- touches the skillline or talenttab tables.
