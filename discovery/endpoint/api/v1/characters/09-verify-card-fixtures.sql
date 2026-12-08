-- GET /api/v1/characters/{id} - checks over the fixtures in testdata/seed (stage 9).
--
-- Runs against the test database (the read only user is enough):
--
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/characters/09-verify-card-fixtures.sql
--
-- 04-verify-fixtures.sql checks the tables the list endpoint reads; this file checks the
-- tables the card adds: achievements, skills, arena, bot types and the aowow reference
-- rows. Every statement also runs on the research database, but the expected numbers in
-- the comments are the fixtures. Section 8 of 07-card.sql has the same checks measured
-- on the research roster.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Size of the card fixtures. Expected on the test database:
--      characters 58, character_achievement 1351, character_skills 1926,
--      character_arena_stats 28, arena_team 15, arena_team_member 23,
--      playerbots_account_type 36, aowow_achievement 78, aowow_talents 504
--    (character_talent is 985 rows, 7 of them synthesized in 06-character-talent.sql)
SELECT 'characters' AS fixture_table, COUNT(*) AS rows_loaded FROM acore_characters.characters
UNION ALL SELECT 'character_achievement', COUNT(*) FROM acore_characters.character_achievement
UNION ALL SELECT 'character_skills', COUNT(*) FROM acore_characters.character_skills
UNION ALL SELECT 'character_arena_stats', COUNT(*) FROM acore_characters.character_arena_stats
UNION ALL SELECT 'arena_team', COUNT(*) FROM acore_characters.arena_team
UNION ALL SELECT 'arena_team_member', COUNT(*) FROM acore_characters.arena_team_member
UNION ALL SELECT 'playerbots_account_type', COUNT(*) FROM acore_playerbots.playerbots_account_type
UNION ALL SELECT 'aowow_achievement', COUNT(*) FROM aowow.aowow_achievement
UNION ALL SELECT 'aowow_talents', COUNT(*) FROM aowow.aowow_talents;

-- 2. Referential integrity of the closure. Every count must be 0: the manifest closes
--    under team captains (scripts/make-seed.sh), so a team never points outside the
--    fixtures, and every achievement and talent row finds its character and its aowow
--    reference row. The aowow joins matter: the card gets achievement points and the
--    talent tab through them, and the Go talent dictionary is keyed by the class and tab
--    columns of aowow_talents, so an unresolved spell loses the whole tree, not a name.
SELECT 'team captains outside the fixtures' AS check_name, COUNT(*) AS bad
  FROM acore_characters.arena_team AS t
  LEFT JOIN acore_characters.characters AS c ON c.guid = t.captainGuid WHERE c.guid IS NULL
UNION ALL
SELECT 'memberships without a character', COUNT(*)
  FROM acore_characters.arena_team_member AS m
  LEFT JOIN acore_characters.characters AS c ON c.guid = m.guid WHERE c.guid IS NULL
UNION ALL
SELECT 'memberships without a team', COUNT(*)
  FROM acore_characters.arena_team_member AS m
  LEFT JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId WHERE t.arenaTeamId IS NULL
UNION ALL
SELECT 'arena stats without a character', COUNT(*)
  FROM acore_characters.character_arena_stats AS s
  LEFT JOIN acore_characters.characters AS c ON c.guid = s.guid WHERE c.guid IS NULL
UNION ALL
SELECT 'achievements without a character', COUNT(*)
  FROM acore_characters.character_achievement AS ca
  LEFT JOIN acore_characters.characters AS c ON c.guid = ca.guid WHERE c.guid IS NULL
UNION ALL
SELECT 'achievements without aowow row', COUNT(*)
  FROM acore_characters.character_achievement AS ca
  LEFT JOIN aowow.aowow_achievement AS a ON a.id = ca.achievement WHERE a.id IS NULL
UNION ALL
SELECT 'skills without a character', COUNT(*)
  FROM acore_characters.character_skills AS sk
  LEFT JOIN acore_characters.characters AS c ON c.guid = sk.guid WHERE c.guid IS NULL
UNION ALL
SELECT 'talent rows without an aowow row', COUNT(*)
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell WHERE a.id IS NULL
UNION ALL
SELECT 'bot types without an account', COUNT(*)
  FROM acore_playerbots.playerbots_account_type AS p
  LEFT JOIN acore_auth.account AS a ON a.id = p.account_id WHERE a.id IS NULL
UNION ALL
SELECT 'bot characters without a bot type', COUNT(*)
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  WHERE a.username LIKE 'rndbot%'
    AND NOT EXISTS (SELECT 1 FROM acore_playerbots.playerbots_account_type AS p
                     WHERE p.account_id = c.account);
-- aowow_talents also answers the multi-rank question here: the reference keeps one row
-- per (spell, rank) and a handful of spells have two rank rows. The talent join of the
-- card must not multiply the rows of the character. Expected: 985 joined rows for 985
-- rows of character_talent - the fixture spells all resolve to exactly one row.
SELECT COUNT(*) AS talent_rows,
       (SELECT COUNT(*) FROM acore_characters.character_talent AS t
          INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell) AS joined_rows
  FROM acore_characters.character_talent;

-- 3. The bracket table of 08-dictionaries.sql, 1 - 2v2 is slot 0 and type 2, 3v3 is slot 1
--    and type 3, 5v5 is slot 2 and type 5 - holds on the fixtures too, so the local
--    database proves it the same way the research database does. Expected: the grid has
--    43 membership/stats pairs, the 23 pairs on the diagonal - every membership has the
--    stats row of its own bracket, the arithmetic `slot = type - 2` would have lost all
--    8 of the 5v5 ones - all have personalRating = matchMakerRating, and the 20
--    off-bracket pairs never do. Team types: 7/3/5 teams; stats rows 11/8/9 in slots 0/1/2.
PREPARE bracket_pairs FROM
  'SELECT t.type, s.slot, COUNT(*) AS pairs, SUM(m.personalRating = s.matchMakerRating) AS equal
     FROM acore_characters.arena_team_member AS m
     INNER JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId
     INNER JOIN acore_characters.character_arena_stats AS s ON s.guid = m.guid
    GROUP BY t.type, s.slot ORDER BY t.type, s.slot';
EXECUTE bracket_pairs;
SELECT type, COUNT(*) AS teams FROM acore_characters.arena_team GROUP BY type ORDER BY type;
SELECT slot, COUNT(*) AS rows_ FROM acore_characters.character_arena_stats GROUP BY slot ORDER BY slot;

-- 4. Block coverage of the fixtures: which card blocks are absent for which characters,
--    so the response knows every shape. Expected: of 58 characters 10 have no guild,
--    3 no achievements (2501 Auction, 2503 Testlure, 2505 Lurleen), 8 no talents
--    (15, 150, 328, 506, 2501, 2503, 2504, 2505), 0 no skills - even the level 1
--    characters hold their weapon and language lines - 40 no arena stats, 41 no team,
--    1 character has a rating without any team (9 Merinna: a 2v2 rating of 1082, the team
--    was disbanded), and 7 characters sit on accounts without a playerbots_account_type
--    row (the players of ALTWAZAR, IDIEALOT and AHBOT).
SELECT COUNT(*) AS characters,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.guild_member AS gm WHERE gm.guid = c.guid)) AS without_guild,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_achievement AS x WHERE x.guid = c.guid)) AS without_achievements,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_talent AS t WHERE t.guid = c.guid)) AS without_talents,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_skills AS sk WHERE sk.guid = c.guid)) AS without_skills,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_arena_stats AS s WHERE s.guid = c.guid)) AS without_arena_stats,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.arena_team_member AS m WHERE m.guid = c.guid)) AS without_team,
       SUM(NOT EXISTS (SELECT 1 FROM acore_playerbots.playerbots_account_type AS p WHERE p.account_id = c.account)) AS without_bot_type
  FROM acore_characters.characters AS c;
SELECT c.guid, c.name
  FROM acore_characters.characters AS c
 WHERE EXISTS (SELECT 1 FROM acore_characters.character_arena_stats AS s WHERE s.guid = c.guid)
   AND NOT EXISTS (SELECT 1 FROM acore_characters.arena_team_member AS m WHERE m.guid = c.guid);

--    The talent group columns of characters, which the card answers as hasSecondBuild and
--    activeSpec. Expected on the test database: 1 character with two groups (2507, and he
--    stands in the second one), 57 with one group standing in the first, 0 rows that break
--    the engine invariant activeTalentGroup < talentGroupsCount. On the research database
--    the same four counts are 0, 2507, 0, 0 (11-active-spec.sql, 2 and 7).
SELECT SUM(talentGroupsCount > 1) AS with_second_build,
       SUM(talentGroupsCount = 1) AS one_group,
       SUM(activeTalentGroup >= talentGroupsCount) AS active_out_of_range,
       SUM(activeTalentGroup > 0) AS standing_in_second_group
  FROM acore_characters.characters;

--    botType: 35 accounts of type 1 (RNDbot) and 1 of type 2 (AddClass, account 51 of
--    506 Amaneia). Expected: 50 characters with botType 1, 1 with botType 2; the 7 player
--    characters get NULL through the LEFT JOIN although isBot is false.
SELECT p.account_type, COUNT(*) AS characters
  FROM acore_characters.characters AS c
  INNER JOIN acore_playerbots.playerbots_account_type AS p ON p.account_id = c.account
 GROUP BY p.account_type ORDER BY p.account_type;

-- 5. The card of the fixtures, character by character. These are the values the
--    integration tests assert against.
--    2507 Keles: leader of guild 21 (rank 0, "Guild Master", guild_is_leader 1), bot_type
--    NULL, 30 achievements / 300 points, 34 skills, talents in three trees of two builds
--    (build 1: Holy 7, Protection 5, Retribution 16 = 28 points; build 2: 10, 2, 1 = 13;
--    the shape and its synthetic rows are 10-talent-points.sql, 9), and his row is the one
--    fixture with talentGroupsCount 2 / activeTalentGroup 1, so his card answers
--    hasSecondBuild true and activeSpec 2 (11-active-spec.sql, 6), no arena at all, honor
--    815 (393 today), kills 46 (17 today), money 134289 copper, creation epoch
--    1774535324 = 2026-03-26T14:28:44Z.
PREPARE card_base FROM
  'SELECT c.guid AS id, c.name, c.level, c.race, c.class, UNIX_TIMESTAMP(c.creation_date) AS creation_ts,
          c.online, c.logout_time, c.money, c.totalHonorPoints, c.todayHonorPoints,
          c.totalKills, c.todayKills,
          c.talentGroupsCount, c.activeTalentGroup,
          (a.username LIKE ''rndbot%'') AS is_bot, p.account_type AS bot_type,
          gm.guildid, g.name AS guild_name, gm.rank, gr.rname, (g.leaderguid = c.guid) AS is_leader
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_playerbots.playerbots_account_type AS p ON p.account_id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
    WHERE c.guid = ?';
--    506 Amaneia: no guild columns, bot_type 2, 8 achievements / 80 points, 22 skills,
--    no talent rows, all pvp counters zero, money 2000.
SET @g_leader = 2507, @g_addclass = 506;
EXECUTE card_base USING @g_leader;
EXECUTE card_base USING @g_addclass;

PREPARE card_achievements FROM
  'SELECT COUNT(*) AS total, COALESCE(SUM(a.points), 0) AS points
     FROM acore_characters.character_achievement AS ca
     LEFT JOIN aowow.aowow_achievement AS a ON a.id = ca.achievement
    WHERE ca.guid = ?';
EXECUTE card_achievements USING @g_leader;
EXECUTE card_achievements USING @g_addclass;
--    15 Ylivoris proves that a character can have achievements without talents: 8/80.
SET @g_low = 15;
EXECUTE card_achievements USING @g_low;

PREPARE card_talent_points FROM
  'SELECT a.tab,
          CAST(COALESCE(SUM(CASE WHEN t.specMask & 1 THEN a.`rank` END), 0) AS SIGNED) AS spec1_points,
          CAST(COALESCE(SUM(CASE WHEN t.specMask & 2 THEN a.`rank` END), 0) AS SIGNED) AS spec2_points
     FROM acore_characters.character_talent AS t
     LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
    WHERE t.guid = ?
    GROUP BY a.tab ORDER BY a.tab';
EXECUTE card_talent_points USING @g_leader;
SET @g_one_build = 346, @g_no_talents = 506;
EXECUTE card_talent_points USING @g_one_build;
EXECUTE card_talent_points USING @g_no_talents;
-- 2507 has both sums non-zero in all three trees: tab 0 - 7 and 10, tab 1 - 5 and 2,
-- tab 2 - 16 and 1, which is the synthetic second build of section 9. 346 has the second
-- sum zero everywhere (tab 1 - 53 and 0, tab 2 - 18 and 0), so his card reports one build,
-- and the tree he spent nothing in is not in his rows at all. 506 answers no rows and the
-- block is absent from his card.

--    346 Zanlatha is the arena shape: teams 35 (2v2, captain), 11 (3v3, member) and
--    49 (5v5, captain), ratings in all three brackets (1614/1614, 1276/1500, 1976/1976).
--    112 Idonleron has two rating rows (3v3 1684, 5v5 1218) and one team (140 "A Team",
--    5v5, member, not captain). 2501 Auction is the empty card: no guild, no achievements,
--    no talents, no arena, 14 skills, and yet the response must be a normal 200.
PREPARE card_teams FROM
  'SELECT t.arenaTeamId AS id, t.name, t.type, t.rating,
          CASE WHEN t.captainGuid = m.guid THEN 1 ELSE 0 END AS is_captain
     FROM acore_characters.arena_team_member AS m
     INNER JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId
    WHERE m.guid = ?
    ORDER BY t.type, t.arenaTeamId';
SET @g_three = 346, @g_one = 112, @g_empty = 2501;
EXECUTE card_teams USING @g_three;
EXECUTE card_teams USING @g_one;
EXECUTE card_teams USING @g_empty;

PREPARE card_brackets FROM
  'SELECT s.slot, s.matchMakerRating AS mmr, s.maxMMR
     FROM acore_characters.character_arena_stats AS s
    WHERE s.guid = ?
    ORDER BY s.slot';
EXECUTE card_brackets USING @g_three;
EXECUTE card_brackets USING @g_one;
EXECUTE card_brackets USING @g_empty;
--    9 Merinna is the disband shape: a 2v2 rating and no membership anywhere.
SET @g_noteam = 9;
EXECUTE card_brackets USING @g_noteam;

PREPARE card_skills FROM
  'SELECT COUNT(*) AS skills FROM acore_characters.character_skills AS s WHERE s.guid = ?';
EXECUTE card_skills USING @g_leader;
EXECUTE card_skills USING @g_addclass;
EXECUTE card_skills USING @g_empty;

-- 6. What the fixtures cannot show, and where it is covered instead. online = 1 and
--    logout_time = 0 never occur in the fixtures (or on the roster), so `online: true`
--    and `lastSeenAt: null` are unit-test cases over a fake repository. The skill names
--    and category labels, the talent tree names and the bracket keys are Go dictionaries
--    (08-dictionaries.sql), not rows here - the 93 distinct skill ids of the fixtures are
--    the ids that all resolve in aowow_skillline on the research database.
SELECT SUM(c.online = 1) AS online_1, SUM(c.logout_time = 0) AS logout_0,
       COUNT(DISTINCT sk.skill) AS distinct_skills,
       MIN(UNIX_TIMESTAMP(c.creation_date)) AS creation_min,
       MAX(UNIX_TIMESTAMP(c.creation_date)) AS creation_max
  FROM acore_characters.characters AS c
  LEFT JOIN acore_characters.character_skills AS sk ON sk.guid = c.guid;
-- creation 1774233053..1774535327, the same window as on the research database, because
-- the fixtures carry the rows unmodified and the session pins UTC.
