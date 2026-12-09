-- GET /api/v1/characters/{id}/talents and GET /api/v1/characters/by-name/{name}/talents
-- (stage 10, discovery/endpoint/api/v1/talents/). The statements are the measured shapes
-- of 01-character-talents.sql: its PREPARE blocks are these queries, and the EXPLAIN
-- recorded there (character_talent ref on PRIMARY, aowow_talents ref on the spell index,
-- the maxRank grouping materialized from the (id, rank) PRIMARY, one short sort) applies
-- as written.
--
-- One row of character_talent is one learned talent at its highest rank and costs
-- aowow_talents.rank points (01, 1): the service does not sum anything, it groups the
-- rows by the TAB_1 = 1 / TAB_2 = 2 bits of specMask and counts rank as the cost
-- (discovery/endpoint/api/v1/characters/10-talent-points.sql, 3). specMask = 3 means the
-- spell belongs to both builds, and the service copies such a row into both.
--
-- max_rank is COUNT(*) per talent id over the whole reference: the fixtures export
-- aowow_talents whole (scripts/make-seed.sh, 14), so the count is never cut short by the
-- fixture selection.
--
-- The two character lookups mirror the card and equipment routes: a miss is :one no-rows
-- (404) and the by-name route validates the name shape before running; the columns answer
-- class/className and hasSecondBuild/activeSpec exactly as the card reads them
-- (11-active-spec.sql). The talent list being empty is a valid answer (a level 1
-- character), so only the owner lookup decides 404.

-- name: GetTalentCharacterByID :one
SELECT c.guid AS id, c.name, c.class, c.talentGroupsCount, c.activeTalentGroup
  FROM acore_characters.characters AS c
 WHERE c.guid = ?;

-- name: GetTalentCharacterByName :one
SELECT c.guid AS id, c.name, c.class, c.talentGroupsCount, c.activeTalentGroup
  FROM acore_characters.characters AS c
 WHERE LOWER(c.name) = LOWER(?);

-- name: ListCharacterTalents :many
SELECT t.spell,
       t.specMask,
       a.id                                        AS talent_id,
       a.tab,
       a.`row`                                     AS talent_row,
       a.col                                       AS talent_col,
       a.`rank`                                    AS talent_rank,
       m.max_rank                                  AS max_rank
  FROM acore_characters.character_talent AS t
  INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
  INNER JOIN (SELECT id, COUNT(*) AS max_rank FROM aowow.aowow_talents GROUP BY id) AS m
          ON m.id = a.id
 WHERE t.guid = ?
 ORDER BY a.tab, a.`row`, a.col, a.`rank`;
