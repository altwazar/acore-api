-- GET /api/v1/characters/{id} and GET /api/v1/characters/by-name/{name} - the character card (stage 9).
--
-- What the card is made of, which columns each block reads and what every block costs. The file
-- runs on both the research database and the test database (the schema names are the same there);
-- the counts quoted below are the research database, the fixture numbers are in section 11 and in
-- 09-verify-card-fixtures.sql.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/characters/07-card.sql
--
-- The statements use PREPARE + EXECUTE ... USING on purpose: the text matches what sqlc takes
-- from db/queries/characters/card.sql (parameters `?`), and EXECUTE supplies the parameter
-- values, so the query runs exactly as the Go code will run it.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Lookup by name is an exact match without case, not a substring.
-- A card is opened by a name the user has in front of them (they come from the list), unlike the
-- ?name= search box of stage 7, so the predicate is equality. characters.name is varchar(12) with
-- COLLATE utf8mb4_bin, which is why LOWER is needed on both sides (05-name-filter.sql, 1-3).
SELECT COUNT(*) AS names, COUNT(DISTINCT name) AS distinct_names,
       COUNT(DISTINCT LOWER(name)) AS distinct_ci_names,
       MIN(CHAR_LENGTH(name)) AS min_len, MAX(CHAR_LENGTH(name)) AS max_len,
       SUM(name REGEXP '[^A-Za-z]') AS non_letters
  FROM acore_characters.characters;
-- 2507 names, 2507 distinct, 2507 distinct ignoring case, 3..11 characters long, none but ASCII
-- letters. So `LOWER(name) = LOWER(?)` can never return more than one row, and the Go route
-- validates the path segment as ^[A-Za-z]{1,12}$: 400 for garbage, 404 for an unknown name.

PREPARE character_by_name FROM
  'SELECT c.guid AS id, c.name
     FROM acore_characters.characters AS c
    WHERE LOWER(c.name) = LOWER(?)';
SET @n_exact = 'Keles', @n_other_case = 'kELES', @n_missing = 'Kelesss';
EXECUTE character_by_name USING @n_exact;
EXECUTE character_by_name USING @n_other_case;
EXECUTE character_by_name USING @n_missing;
-- 2507, 2507 and no row: the case of the typed name does not matter.

-- The same shape against a substring search, which is what the list endpoint does: a LIKE would
-- also find names that merely contain the word, so the card route must not use it.
SELECT COUNT(*) AS substr_rows FROM acore_characters.characters WHERE LOWER(name) LIKE LOWER('%eles%');
-- 4 rows contain 'eles'; one of them is the whole name.

-- 2. One query for the card base: identity, appearance, economy, time, pvp counters, bot type and
-- the guild block. characters ⋈ account is required (isBot), everything else is a LEFT JOIN:
-- 2162 of the 2507 characters have no guild and 7 have no playerbots_account_type row (8.4).
PREPARE character_card_base FROM
  'SELECT c.guid                        AS id,
          c.name, c.level, c.gender, c.race, c.class,
          c.skin, c.face, c.hairStyle, c.hairColor, c.facialStyle,
          UNIX_TIMESTAMP(c.creation_date) AS creation_ts,
          c.online, c.logout_time, c.totaltime, c.leveltime, c.money,
          c.totalHonorPoints, c.todayHonorPoints, c.totalKills, c.todayKills,
          (a.username LIKE ''rndbot%'')  AS is_bot,
          pat.account_type               AS bot_type,
          gm.guildid                     AS guild_id,
          g.name                         AS guild_name,
          gm.rank                        AS guild_rank,
          gr.rname                       AS guild_rank_name,
          CAST(COALESCE(g.leaderguid = c.guid, 0) AS SIGNED) AS guild_is_leader
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_playerbots.playerbots_account_type AS pat ON pat.account_id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
    WHERE c.guid = ?';
SET @g_leader = 2507, @g_noguild = 506, @g_member = 2;
EXECUTE character_card_base USING @g_leader;
EXECUTE character_card_base USING @g_noguild;
EXECUTE character_card_base USING @g_member;
-- 2507 Keles: guild 21 'Restless Fools', rank 0, rname 'Guild Master', guild_is_leader 1, bot_type
-- NULL (the account ALTWAZAR is not a bot account). 506 Amaneia: no guild columns at all,
-- bot_type 2. 2 Tatasia: guild 4 'Brotherhood of Twilight', rank 2, rname 'Veteran', leader 0.
-- The leader flag of a guild-less character is NULL and not 0: the whole guild half of the SELECT
-- comes from LEFT JOINs, so the comparison runs against a NULL leaderguid. Written as
-- CAST(COALESCE(...,0) AS SIGNED), as in the query text of db/queries/characters/card.sql, the
-- column is a plain integer: 0 for the guild-less card, and the values above unchanged.

-- The same query by name: only the predicate differs, which is why the Go code keeps one list of
-- columns and two predicates.
PREPARE character_card_base_by_name FROM
  'SELECT c.guid                        AS id,
          c.name, c.level, c.gender, c.race, c.class,
          c.skin, c.face, c.hairStyle, c.hairColor, c.facialStyle,
          UNIX_TIMESTAMP(c.creation_date) AS creation_ts,
          c.online, c.logout_time, c.totaltime, c.leveltime, c.money,
          c.totalHonorPoints, c.todayHonorPoints, c.totalKills, c.todayKills,
          (a.username LIKE ''rndbot%'')  AS is_bot,
          pat.account_type               AS bot_type,
          gm.guildid                     AS guild_id,
          g.name                         AS guild_name,
          gm.rank                        AS guild_rank,
          gr.rname                       AS guild_rank_name,
          CAST(COALESCE(g.leaderguid = c.guid, 0) AS SIGNED) AS guild_is_leader
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_playerbots.playerbots_account_type AS pat ON pat.account_id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
    WHERE LOWER(c.name) = LOWER(?)';
EXECUTE character_card_base_by_name USING @n_exact;

-- None of the LEFT JOINs multiplies rows: guild_member has UNIQUE guid_key, guild_rank has PRIMARY
-- (guildid, rid) and playerbots_account_type has PRIMARY (account_id). Measured over the whole
-- roster, the query returns exactly one row per character.
SELECT MAX(rows_per_character) AS max_rows_per_character, MIN(rows_per_character) AS min_rows_per_character
  FROM (
  SELECT c.guid, COUNT(*) AS rows_per_character
    FROM acore_characters.characters AS c
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    LEFT JOIN acore_playerbots.playerbots_account_type AS pat ON pat.account_id = c.account
    LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
   GROUP BY c.guid) AS per_character;
-- 1 and 1.

-- 3. Arena teams of the character. is_captain comes from arena_team.captainGuid, which is a
-- character guid and not necessarily the one being asked about.
PREPARE character_arena_teams FROM
  'SELECT t.arenaTeamId                 AS id,
          t.name, t.type, t.rating,
          CASE WHEN t.captainGuid = m.guid THEN 1 ELSE 0 END AS is_captain
     FROM acore_characters.arena_team_member AS m
     INNER JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId
    WHERE m.guid = ?
    ORDER BY t.type, t.arenaTeamId';
SET @g_three = 346, @g_two = 392, @g_one = 3, @g_none = 2507;
EXECUTE character_arena_teams USING @g_three;
EXECUTE character_arena_teams USING @g_two;
EXECUTE character_arena_teams USING @g_one;
EXECUTE character_arena_teams USING @g_none;
-- 346 Zanlatha has three teams (2v2 35 as captain, 3v3 11, 5v5 49 as captain), 392 two (2v2 73,
-- 5v5 93 as captain), 3 one (5v5 46 as captain) and 2507 none - the ORDER BY puts the brackets in
-- the order 2v2, 3v3, 5v5, which is the order the response shows.

-- 4. Per bracket ratings (character_arena_stats). slot 0/1/2 is 2v2/3v3/5v5, proved in
-- 08-dictionaries.sql, 1. A character has one row per bracket they have a rating in, so the
-- response lists only those brackets.
PREPARE character_arena_brackets FROM
  'SELECT s.slot, s.matchMakerRating AS mmr, s.maxMMR
     FROM acore_characters.character_arena_stats AS s
    WHERE s.guid = ?
    ORDER BY s.slot';
EXECUTE character_arena_brackets USING @g_three;
EXECUTE character_arena_brackets USING @g_two;
EXECUTE character_arena_brackets USING @g_one;
-- 346: 0/1614, 1/1276, 2/1976. 392: 0/1168, 2/1894 - no 3v3 row at all. 3: 2/1041.

-- 5. Achievements: a counter and the points. Points exist only in the aowow reference
-- (acore_world.achievement_dbc has 4 rows), so achievements and talents are the only card blocks
-- that read aowow, and both read numbers only - name_loc8 of aowow_achievement is empty, so no
-- text comes from there (the aowow policy of 08-dictionaries.sql).
PREPARE character_achievements FROM
  'SELECT COUNT(*) AS total, COALESCE(SUM(a.points), 0) AS points
     FROM acore_characters.character_achievement AS ca
     LEFT JOIN aowow.aowow_achievement AS a ON a.id = ca.achievement
    WHERE ca.guid = ?';
EXECUTE character_achievements USING @g_leader;
EXECUTE character_achievements USING @g_noguild;
-- 30 achievements / 300 points, and 8 / 80. LEFT JOIN, not INNER: an achievement id the
-- reference does not know still counts towards the total.

-- 6. Skills: every row of character_skills, not only professions. The name and the category come
-- from the Go dictionary (08-dictionaries.sql, 3), so the query reads one table.
PREPARE character_skills FROM
  'SELECT s.skill, s.value, s.max
     FROM acore_characters.character_skills AS s
    WHERE s.guid = ?
    ORDER BY s.skill';
EXECUTE character_skills USING @g_leader;
EXECUTE character_skills USING @g_noguild;
-- 34 skills for 2507, 22 for 506. The response groups them by the dictionary category and sorts by
-- category then skill, which SQL cannot do: the category is not in character_skills. It could be
-- read from the reference, and that is the variant that was rejected - one more table in a query
-- that runs per character, for a table of 150 rows that the card already needs for the names:
SELECT l.categoryId, s.skill, s.value, s.max
  FROM acore_characters.character_skills AS s
  INNER JOIN aowow.aowow_skillline AS l ON l.Id = s.skill
 WHERE s.guid = 2507
 ORDER BY l.categoryId, s.skill;

-- 7. Talents per tree: the aowow reference gives the tree number (tab 0/1/2), the Go dictionary
-- gives its name (08-dictionaries.sql, 2). The LEFT JOIN is deliberate: a spell the reference
-- does not know joins the total but no tree. COUNT(DISTINCT t.spell) guards against a duplicate
-- spell row in the reference; measured, the join never duplicates (29055 rows in, 29055 out).
-- Superseded: the block now reports points per tree inside each talent build, and the query
-- with its own measurements is 10-talent-points.sql. The numbers below stay as the stage 9 record.
PREPARE character_talent_trees FROM
  'SELECT a.tab, COUNT(DISTINCT t.spell) AS total
     FROM acore_characters.character_talent AS t
     LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
    WHERE t.guid = ?
    GROUP BY a.tab
    ORDER BY a.tab';
EXECUTE character_talent_trees USING @g_leader;
EXECUTE character_talent_trees USING @g_three;
EXECUTE character_talent_trees USING @g_noguild;
-- 2507 (Paladin): tab 1 - 1 spell, tab 2 - 8. 346 (Shaman): tab 1 - 20, tab 2 - 6. 506: no rows,
-- the block is absent from the response.
SELECT (SELECT COUNT(*) FROM acore_characters.character_talent) AS talent_rows,
       (SELECT COUNT(*) FROM acore_characters.character_talent AS t
          INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell) AS joined_rows;
SELECT COUNT(*) AS unresolved_spells
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
 WHERE a.id IS NULL;
-- 29055 and 29055, and 0 spells without a reference row.
-- Every talent row has specMask = 1 and every character has one talent group
-- (03-spec.sql), so the card counts all rows of the character. Splitting the two talent groups
-- is the future talents endpoint - it is what the current block does, see 10-talent-points.sql.
SELECT MIN(specMask) AS min_spec_mask, MAX(specMask) AS max_spec_mask
  FROM acore_characters.character_talent;
SELECT MIN(talentGroupsCount) AS min_groups, MAX(talentGroupsCount) AS max_groups,
       MIN(activeTalentGroup) AS min_active, MAX(activeTalentGroup) AS max_active
  FROM acore_characters.characters;

-- 8. Coverage over the roster: which fields are missing, which are dead.
-- 8.1 creation_date is a `timestamp` column: its text form follows the session time zone, while
-- UNIX_TIMESTAMP always gives the true instant. The research server runs in SYSTEM = +07 and the
-- API connection does not pin a time zone (config.DSNParams has none), so the card reads
-- UNIX_TIMESTAMP and formats it in Go; reading the column itself would shift the date by seven
-- hours. No other card column is a timestamp column.
SET SESSION time_zone = '+07:00';
SELECT creation_date AS text_in_plus_7, UNIX_TIMESTAMP(creation_date) AS epoch
  FROM acore_characters.characters WHERE guid = 2507;
SET SESSION time_zone = '+00:00';
SELECT creation_date AS text_in_utc, UNIX_TIMESTAMP(creation_date) AS epoch
  FROM acore_characters.characters WHERE guid = 2507;
SET SESSION time_zone = '-05:00';
SELECT creation_date AS text_in_minus_5, UNIX_TIMESTAMP(creation_date) AS epoch
  FROM acore_characters.characters WHERE guid = 2507;
-- 21:28:44 / 14:28:44 / 09:28:44, and 1774535324 in all three.
SET SESSION time_zone = '+00:00';

-- 8.2 Time and economy. online = 1 and logout_time = 0 never occur, so `online: true` and
-- `lastSeenAt: null` cannot be covered by fixtures and are covered by the unit test over a fake
-- repository instead. totaltime/leveltime = 0 do occur.
SELECT COUNT(*) AS characters,
       SUM(online = 1) AS online_1, SUM(online = 0) AS online_0,
       SUM(logout_time = 0) AS logout_0, SUM(logout_time > 0) AS logout_set,
       SUM(totaltime = 0) AS totaltime_0, MIN(totaltime) AS totaltime_min, MAX(totaltime) AS totaltime_max,
       SUM(leveltime = 0) AS leveltime_0, MAX(leveltime) AS leveltime_max,
       SUM(money = 0) AS money_0, MIN(money) AS money_min, MAX(money) AS money_max,
       MIN(UNIX_TIMESTAMP(creation_date)) AS creation_min, MAX(UNIX_TIMESTAMP(creation_date)) AS creation_max
  FROM acore_characters.characters;
-- 2507 characters; online = 1 for 0; logout_time = 0 for 0; totaltime = 0 for 501 (max 388 970 s);
-- leveltime = 0 for 501 (max 365 490 s); money = 0 for 452 (max 39 981 278 copper); creation_date
-- from 1774233053 (2026-03-23T02:30:53Z) to 1774535327 (2026-03-26T14:28:47Z).

-- 8.3 pvp counters. The "yesterday" columns are zero over the whole roster, so they stay out of
-- the response; today's counters are live. chosenTitle and arenaPoints are dead too (03-spec.sql).
SELECT COUNT(*) AS characters,
       SUM(totalHonorPoints = 0) AS honor_0, MAX(totalHonorPoints) AS honor_max,
       SUM(todayHonorPoints <> 0) AS today_honor_nonzero,
       SUM(totalKills = 0) AS kills_0, MAX(totalKills) AS kills_max,
       SUM(todayKills <> 0) AS today_kills_nonzero,
       SUM(yesterdayHonorPoints <> 0 OR yesterdayKills <> 0) AS yesterday_nonzero,
       SUM(arenaPoints <> 0) AS arena_points_nonzero,
       SUM(chosenTitle <> 0) AS chosen_title_nonzero
  FROM acore_characters.characters;
-- honor = 0 for 637 (max 64 247), today's honor non zero for 1518, kills = 0 for 637 (max 551),
-- today's kills non zero for 369; yesterday, arenaPoints and chosenTitle are zero everywhere.

-- 8.4 Appearance: plain numbers, there is no reference table for them, so the response carries
-- the database numbers as they are.
SELECT MIN(skin) AS skin_min, MAX(skin) AS skin_max, MIN(face) AS face_min, MAX(face) AS face_max,
       MIN(hairStyle) AS hair_min, MAX(hairStyle) AS hair_max,
       MIN(hairColor) AS hair_color_min, MAX(hairColor) AS hair_color_max,
       MIN(facialStyle) AS facial_min, MAX(facialStyle) AS facial_max
  FROM acore_characters.characters;
-- skin 0..21, face 0..29, hairStyle 0..23, hairColor 0..12, facialStyle 0..16. The ranges depend
-- on race and gender, and the card does not validate them.

-- 8.5 How many characters have each block at all (a block without rows is absent from the
-- response, not null). EXISTS rather than LEFT JOIN: joining achievements, skills and talents
-- multiplies rows and COUNT(*) would then report a product.
SELECT COUNT(*) AS characters,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.guild_member AS gm WHERE gm.guid = c.guid)) AS without_guild,
       SUM(EXISTS (SELECT 1 FROM acore_characters.guild_member AS gm WHERE gm.guid = c.guid AND gm.rank = 0)) AS guild_leaders,
       SUM(EXISTS (SELECT 1 FROM acore_characters.guild_member AS gm WHERE gm.guid = c.guid)
         AND NOT EXISTS (SELECT 1 FROM acore_characters.guild AS g
                           JOIN acore_characters.guild_member AS gm ON gm.guildid = g.guildid
                          WHERE gm.guid = c.guid AND g.leaderguid = c.guid)) AS guild_member_not_leader,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_arena_stats AS s WHERE s.guid = c.guid)) AS without_arena_stats,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.arena_team_member AS m WHERE m.guid = c.guid)) AS without_team,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_achievement AS x WHERE x.guid = c.guid)) AS without_achievements,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_skills AS sk WHERE sk.guid = c.guid)) AS without_skills,
       SUM(NOT EXISTS (SELECT 1 FROM acore_characters.character_talent AS t WHERE t.guid = c.guid)) AS without_talents,
       SUM(NOT EXISTS (SELECT 1 FROM acore_playerbots.playerbots_account_type AS pat WHERE pat.account_id = c.account)) AS without_bot_type
  FROM acore_characters.characters AS c;
-- Of 2507 characters: 2162 without a guild, 21 with rank 0 (the leaders), 324 members who are not
-- the leader; 2150 without any MMR row, 2205 without a team, 453 without achievements, 0 without
-- skills, 700 without talents, 7 without a playerbots_account_type row (the characters of the
-- ALTWAZAR, IDIEALOT and AHBOT accounts, which are not bots).

-- Every guild membership has a row for its rank in guild_rank, otherwise guildRankName could not
-- be built: 345 memberships, 0 without a rank row.
SELECT COUNT(*) AS memberships, SUM(gr.rid IS NULL) AS membership_without_rank_row
  FROM acore_characters.guild_member AS gm
  LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank;

-- 8.6 A rating without a team is normal: the team was disbanded and the rating stayed. 55 of the
-- 357 characters with MMR have no team, so `arena` in the response must allow brackets without
-- teams, and one block is not enough for the other.
SELECT COUNT(DISTINCT s.guid) AS characters_with_mmr,
       COUNT(DISTINCT m.guid) AS characters_with_team,
       COUNT(DISTINCT CASE WHEN m.guid IS NULL THEN s.guid END) AS mmr_without_team
  FROM acore_characters.character_arena_stats AS s
  LEFT JOIN acore_characters.arena_team_member AS m ON m.guid = s.guid;
-- 357, 302 and 55.

-- 9. Cost. Method: one form is executed 100 times in one connection, the time is divided by 100,
-- and the same is repeated for `PREPARE probe FROM 'SELECT 1'`, which is the client round trip
-- (1.46 ms) that is subtracted from every measurement. Research database, client on the same
-- host, best of three runs.
PREPARE probe FROM 'SELECT 1';
--
--   form                       wall, ms   minus the round trip
--   probe (SELECT 1)           1.46       -
--   base by guid               1.72-1.80  0.26
--   base by name               5.05-5.73  3.6   (full scan of idx_name, section 10)
--   teams                      1.67-1.74  0.2
--   bracket ratings            1.65       0.2
--   achievements + points      1.73       0.27
--   skills                     1.72       0.26
--   talent trees               1.68       0.22
--   card of 7 queries          15.1-16.7
--
-- The card by name costs 15-17 ms wall, of which about 10 ms are seven client round trips, so the
-- server does about 5 ms and almost all of it is the name lookup. By guid the seven blocks add up
-- to about 1.4 ms on the server. No new index is needed: the most expensive step is the scan of
-- the name index, which is covering and walks 2507 entries.

-- 10. Plans: every block uses an index, and the card needs none of its own.
-- characters.name has idx_name (not unique) and an exact match is a ref lookup of one row. A
-- function on the left side of the comparison costs that access: `LOWER(c.name) = LOWER(?)` walks
-- the whole idx_name (2507 entries, the plan estimates 2150) as a covering index scan, and that is
-- the 3.6 ms of section 9. No functional
-- index is added for it: the table has 2.5 thousand rows, and the same predicate is already what
-- the list endpoint's ?name= uses.
EXPLAIN SELECT c.guid AS id, c.name
  FROM acore_characters.characters AS c
 WHERE c.name = 'Keles';
EXPLAIN SELECT c.guid AS id, c.name
  FROM acore_characters.characters AS c
 WHERE LOWER(c.name) = LOWER('Keles');
EXPLAIN SELECT c.guid AS id, c.name
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  LEFT JOIN acore_playerbots.playerbots_account_type AS pat ON pat.account_id = c.account
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
  LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
 WHERE c.guid = 2507;
-- The base by guid resolves every table as `const` (PRIMARY, PRIMARY, guid_key, PRIMARY, PRIMARY):
-- one row lookup each, nothing to sort.
EXPLAIN SELECT t.arenaTeamId AS id, t.name, t.type, t.rating
  FROM acore_characters.arena_team_member AS m
  INNER JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId
 WHERE m.guid = 346;
EXPLAIN SELECT s.slot, s.matchMakerRating, s.maxMMR FROM acore_characters.character_arena_stats AS s WHERE s.guid = 346;
EXPLAIN SELECT COUNT(*) total, COALESCE(SUM(a.points), 0) points
  FROM acore_characters.character_achievement AS ca
  LEFT JOIN aowow.aowow_achievement AS a ON a.id = ca.achievement
 WHERE ca.guid = 2507;
EXPLAIN SELECT s.skill, s.value, s.max FROM acore_characters.character_skills AS s WHERE s.guid = 2507 ORDER BY s.skill;
EXPLAIN SELECT a.tab, COUNT(DISTINCT t.spell) total
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
 WHERE t.guid = 2507
 GROUP BY a.tab
 ORDER BY a.tab;
-- The teams query walks the whole PRIMARY of arena_team_member (`type: index`, 321 entries in the
-- estimate): guid is the second column of that PRIMARY KEY (arenaTeamId, guid) and there is no
-- index on guid, so the per-character lookup is an index scan. It is 327 rows, which is the 0.2 ms
-- of section 9, and db/schema is frozen - no index is added for the card. arena_team is then
-- reached by PRIMARY. Ratings, achievements, skills and talents are all `ref` on PRIMARY (guid,
-- ...): those four tables have guid as the leading column; the achievement and talent joins are
-- eq_ref/ref on the reference tables' own indexes (PRIMARY of aowow_achievement, `spell` of
-- aowow_talents), and the two aggregations sort at most a dozen rows.

-- 11. The test database numbers (after `make seed`), which 09-verify-card-fixtures.sql and the
-- integration tests check: 2507 Keles (leader of guild 21, 30 achievements, 34 skills, 9 talents),
-- 506 Amaneia (bot type 2, no guild, no talents, 8 achievements), 346 Zanlatha (three bracket
-- ratings, captain of teams 35 and 49, member of team 11), 112 Idonleron (ratings in two
-- brackets, member of one 5v5 team), 9 Merinna (a 2v2 rating and no team), 2501 Auction
-- (level 1, no achievements, no talents, no teams).
