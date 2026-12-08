-- GET /api/v1/characters/{id} and GET /api/v1/characters/by-name/{name} - the card
-- queries (stage 9). Every statement is the measured shape from
-- discovery/endpoint/api/v1/characters/07-card.sql (its PREPARE blocks are these
-- statements, so the timings and EXPLAINs there apply as written; where a later file
-- changed a statement, that file is the record of the new shape):
-- the card is seven small queries, not one joined monster, because the blocks are
-- one-to-many (teams, brackets, skills, talents) and each one is a PRIMARY-key lookup
-- costing ~0.2 ms. The full card was measured at 15-17 ms wall on the research server.
--
-- Two decisions from that file are load bearing here:
--
--   * creation_date is a TIMESTAMP column whose text form follows the session time
--     zone, while the API DSN pins none (config.DSNParams) and the research server
--     runs +07. UNIX_TIMESTAMP always gives the true instant, so the card reads it as
--     an epoch and the service formats RFC3339 in Go (07-card.sql, 8.1).
--   * the by-name card matches the whole name case insensitively, LOWER = LOWER, not
--     the LIKE of the list search: the names are unique even ignoring case (2507
--     distinct over 2507), and a LIKE would answer rows that merely contain the word.
--     The route validates ^[A-Za-z]{1,12}$ before these run, so an unknown name is a
--     plain :one miss, i.e. 404.
--
-- achievements and talent points are the only blocks that read the aowow reference,
-- and they read numbers only (points, tab, rank) - the texts of the card come from the
-- Go dictionaries in internal/catalog (08-dictionaries.sql). The aowow achievement join
-- is LEFT so an id the reference does not know still counts towards the total. The
-- talent join splits the rank sum over the two talent group bits of specMask instead of
-- grouping by its value: one row can belong to both builds (the engine ORs the group bit
-- into the existing row), so mask 3 is not a third spec
-- (discovery/endpoint/api/v1/characters/10-talent-points.sql, 3 and 7).
--
-- The two talent group columns of characters come along in the base row for the same block:
-- talentGroupsCount says whether a second build exists at all, activeTalentGroup is the
-- 0-based index of the one the character stands in, and the spec numbering of the block is
-- the bit 1 << activeTalentGroup. Both columns are NOT NULL with defaults 1 and 0, so
-- neither needs a nullable type in the generated Go
-- (discovery/endpoint/api/v1/characters/11-active-spec.sql).
--
-- Two places where the text here is wider than the prepared statements of 07-card.sql,
-- both only so that the generated Go can name the column:
--
--   * SUM returns DECIMAL, which sqlc cannot name and the driver reads as bytes, so the
--     aggregate is cast to an integer. The value is unchanged - 300 points for guid 2507
--     either way (09-verify-card-fixtures.sql).
--   * the leader flag of a guild-less character is NULL, not 0, because the whole guild
--     half of the SELECT comes from LEFT JOINs. The generated model would carry a
--     nullable boolean for it and the row would not scan at all, so the comparison is
--     wrapped in COALESCE(..., 0) and cast: a card without a guild answers the field as
--     false, and the service drops the guild block anyway.
--
-- skills are every row of character_skills (07-card.sql, 6): weapon, language and
-- class lines belong to the card too, so even a level 1 character has skills. SQL
-- orders by skill id; the service regroups by the dictionary category afterwards,
-- because the category is not a column of character_skills.
--
-- guild_member.rank is written qualified (gm.`rank`): RANK became a reserved word in
-- MySQL 8.0, and a qualified column reference is the context where the backtick is
-- not needed but the bare name in an unqualified position would fail - the backtick
-- here keeps the text identical to what runs on any server.

-- name: GetCharacterCardByID :one
SELECT c.guid                        AS id,
       c.name, c.level, c.gender, c.race, c.class,
       c.skin, c.face, c.hairStyle, c.hairColor, c.facialStyle,
       UNIX_TIMESTAMP(c.creation_date) AS creation_ts,
       c.online, c.logout_time, c.totaltime, c.leveltime, c.money,
       c.totalHonorPoints, c.todayHonorPoints, c.totalKills, c.todayKills,
       c.talentGroupsCount, c.activeTalentGroup,
       (a.username LIKE 'rndbot%')  AS is_bot,
       pat.account_type               AS bot_type,
       gm.guildid                     AS guild_id,
       g.name                         AS guild_name,
       gm.`rank`                      AS guild_rank,
       gr.rname                       AS guild_rank_name,
       CAST(COALESCE(g.leaderguid = c.guid, 0) AS SIGNED) AS guild_is_leader
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  LEFT JOIN acore_playerbots.playerbots_account_type AS pat ON pat.account_id = c.account
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
  LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.`rank`
 WHERE c.guid = ?;

-- name: GetCharacterCardByName :one
SELECT c.guid                        AS id,
       c.name, c.level, c.gender, c.race, c.class,
       c.skin, c.face, c.hairStyle, c.hairColor, c.facialStyle,
       UNIX_TIMESTAMP(c.creation_date) AS creation_ts,
       c.online, c.logout_time, c.totaltime, c.leveltime, c.money,
       c.totalHonorPoints, c.todayHonorPoints, c.totalKills, c.todayKills,
       c.talentGroupsCount, c.activeTalentGroup,
       (a.username LIKE 'rndbot%')  AS is_bot,
       pat.account_type               AS bot_type,
       gm.guildid                     AS guild_id,
       g.name                         AS guild_name,
       gm.`rank`                      AS guild_rank,
       gr.rname                       AS guild_rank_name,
       CAST(COALESCE(g.leaderguid = c.guid, 0) AS SIGNED) AS guild_is_leader
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  LEFT JOIN acore_playerbots.playerbots_account_type AS pat ON pat.account_id = c.account
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
  LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.`rank`
 WHERE LOWER(c.name) = LOWER(?);

-- name: ListCharacterArenaTeams :many
SELECT t.arenaTeamId                 AS id,
       t.name, t.type, t.rating,
       CASE WHEN t.captainGuid = m.guid THEN 1 ELSE 0 END AS is_captain
  FROM acore_characters.arena_team_member AS m
  INNER JOIN acore_characters.arena_team AS t ON t.arenaTeamId = m.arenaTeamId
 WHERE m.guid = ?
 ORDER BY t.type, t.arenaTeamId;

-- name: ListCharacterArenaBrackets :many
SELECT s.slot, s.matchMakerRating AS mmr, s.maxMMR
  FROM acore_characters.character_arena_stats AS s
 WHERE s.guid = ?
 ORDER BY s.slot;

-- name: GetCharacterAchievements :one
SELECT COUNT(*) AS total, CAST(COALESCE(SUM(a.points), 0) AS SIGNED) AS points
  FROM acore_characters.character_achievement AS ca
  LEFT JOIN aowow.aowow_achievement AS a ON a.id = ca.achievement
 WHERE ca.guid = ?;

-- name: ListCharacterSkills :many
SELECT s.skill, s.value, s.max
  FROM acore_characters.character_skills AS s
 WHERE s.guid = ?
 ORDER BY s.skill;

-- name: ListCharacterTalentPoints :many
SELECT a.tab,
       CAST(COALESCE(SUM(CASE WHEN t.specMask & 1 THEN a.`rank` END), 0) AS SIGNED) AS spec1_points,
       CAST(COALESCE(SUM(CASE WHEN t.specMask & 2 THEN a.`rank` END), 0) AS SIGNED) AS spec2_points
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
 WHERE t.guid = ?
 GROUP BY a.tab
 ORDER BY a.tab;
