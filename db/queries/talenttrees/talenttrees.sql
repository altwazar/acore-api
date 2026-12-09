-- GET /api/v1/catalog/talent-trees - the full talent tree of a class (stage 10,
-- discovery/endpoint/api/v1/talents/02-tree-catalog.sql). One flat statement, one row
-- per tree node: the tree repeats on its nodes and the service folds it back into the
-- tree object, exactly like the equipment answer folds rows into items. The measured
-- EXPLAIN (02, 5) is full scans with a hash join - 33 tab rows, 892 node rows,
-- sub-millisecond, nothing to index.
--
-- The five rank spells of a node live in one dbc_talent row (rank1..rank5, filled
-- head-first), and their texts are read by five joins to dbc_spell - rank 1 is always
-- filled (INNER), ranks 2..5 may be 0 (LEFT, with the rankN <> 0 guard so spell id 0
-- cannot match a row). 117 of the 892 talents change their description between ranks
-- while name and icon never change (02, 4), hence name/icon on the node and the texts
-- per rank.
--
-- classMask is a single class bit or 0 for the three hunter pet trees (02, 2): pet trees
-- never appear in character_talent (08-dictionaries.sql, 2) and are excluded
-- unconditionally. The optional ?class= filter is the second condition - the same
-- parameter twice, so sqlc generates one argument; 0 means "all thirty trees".
--
-- The prerequisite pair (reqTalent, reqRank) travels raw: 139 of the 892 nodes carry
-- one, 137 targets resolve and all are inside the same tree, reqRank 0 always points at
-- a one-rank talent and the service normalizes it to 1 (02, 3). The two dangling
-- targets are answered as-is - the front must tolerate a requires entry naming a node
-- the catalog does not contain.
--
-- Texts are selected by locale from the aowow loc columns: ELT picks
-- name/description_loc{0,2,3,4,6,8} by the position the service computed with
-- catalog.AowowLocIndex, and COALESCE/NULLIF fall an empty or missing cell back to
-- loc0 - the AGENTS rule "text and its localization from one source, fallback to
-- enUS", now applied to aowow the way item_template_locale does it for acore_world.
-- The loc columns of dbc_spell/dbc_talenttab are empty in every row of this server
-- (discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql), so today the
-- answer is the loc0 text for every locale; the selection is laid for the day the
-- translations arrive.

-- name: ListTalentTreeNodes :many
SELECT tt.id            AS tree_id,
       tt.classMask     AS class_mask,
       tt.tabNumber     AS tab_number,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), tt.name_loc0, tt.name_loc2, tt.name_loc3,
                            tt.name_loc4, tt.name_loc6, tt.name_loc8), ''), tt.name_loc0) AS tree_name,
       LOWER(SUBSTRING_INDEX(si0.iconPath, CHAR(92), -1)) AS tree_icon,
       d.id             AS talent_id,
       d.`row`          AS talent_row,
       d.`column`       AS talent_col,
       d.reqTalent      AS req_talent,
       d.reqRank        AS req_rank,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s1.name_loc0, s1.name_loc2, s1.name_loc3,
                            s1.name_loc4, s1.name_loc6, s1.name_loc8), ''), s1.name_loc0) AS talent_name,
       LOWER(COALESCE(SUBSTRING_INDEX(si1.iconPath, CHAR(92), -1), '')) AS talent_icon,
       d.rank1, d.rank2, d.rank3, d.rank4, d.rank5,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s1.description_loc0, s1.description_loc2,
                            s1.description_loc3, s1.description_loc4, s1.description_loc6,
                            s1.description_loc8), ''), s1.description_loc0) AS description1,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s2.description_loc0, s2.description_loc2,
                            s2.description_loc3, s2.description_loc4, s2.description_loc6,
                            s2.description_loc8), ''), s2.description_loc0) AS description2,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s3.description_loc0, s3.description_loc2,
                            s3.description_loc3, s3.description_loc4, s3.description_loc6,
                            s3.description_loc8), ''), s3.description_loc0) AS description3,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s4.description_loc0, s4.description_loc2,
                            s4.description_loc3, s4.description_loc4, s4.description_loc6,
                            s4.description_loc8), ''), s4.description_loc0) AS description4,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s5.description_loc0, s5.description_loc2,
                            s5.description_loc3, s5.description_loc4, s5.description_loc6,
                            s5.description_loc8), ''), s5.description_loc0) AS description5
  FROM aowow.dbc_talent AS d
  INNER JOIN aowow.dbc_talenttab AS tt ON tt.id = d.tabId
  INNER JOIN aowow.dbc_spell AS s1 ON s1.id = d.rank1
  INNER JOIN aowow.dbc_spellicon AS si0 ON si0.id = tt.iconId
  LEFT JOIN aowow.dbc_spellicon AS si1 ON si1.id = s1.iconId
  LEFT JOIN aowow.dbc_spell AS s2 ON s2.id = d.rank2 AND d.rank2 <> 0
  LEFT JOIN aowow.dbc_spell AS s3 ON s3.id = d.rank3 AND d.rank3 <> 0
  LEFT JOIN aowow.dbc_spell AS s4 ON s4.id = d.rank4 AND d.rank4 <> 0
  LEFT JOIN aowow.dbc_spell AS s5 ON s5.id = d.rank5 AND d.rank5 <> 0
 WHERE tt.classMask <> 0
   AND (sqlc.arg(class_mask) = 0 OR tt.classMask = sqlc.arg(class_mask))
 ORDER BY tt.classMask, tt.tabNumber, d.`row`, d.`column`;

-- spellData: the substitution data the rank tooltip templates reference (05-spelldata.sql).
-- One read by the IN-list of spell ids the service collected: every rank spell of the
-- answered trees plus every id those descriptions name in a $NNNN token (closure -
-- 05, 5). The columns are the raw Spell.dbc storage: basePoints/procChance hold the
-- display value minus one, baseTime is plain milliseconds, and no offset is applied here
-- - the rules are the contract, spelled out in openapi.yaml.
--
-- dbc_spellduration and dbc_spellradius have no id 0 row (instant spells and spells with
-- no radius store durationId/radiusId 0), so the three joins are LEFT and the service
-- answers 0/absent when no row matched (05, 3 and 4). The tables are 29 and 12 rows in
-- the fixtures, the join cost is noise next to the IN-list.

-- name: ListSpellData :many
SELECT s.id,
       COALESCE(d.baseTime, 0) AS duration_ms,
       s.procChance, s.procCharges,
       s.effect1Id, s.effect1AuraId, s.effect1BasePoints, s.effect1DieSides,
       s.effect1Periode, s.effect1MiscValue, s.effect1MiscValueB,
       s.effect1TriggerSpell, s.effect1ChainTarget,
       r1.radiusMin AS radius1_min, r1.radiusMax AS radius1_max,
       s.effect2Id, s.effect2AuraId, s.effect2BasePoints, s.effect2DieSides,
       s.effect2Periode, s.effect2MiscValue, s.effect2MiscValueB,
       s.effect2TriggerSpell, s.effect2ChainTarget,
       r2.radiusMin AS radius2_min, r2.radiusMax AS radius2_max,
       s.effect3Id, s.effect3AuraId, s.effect3BasePoints, s.effect3DieSides,
       s.effect3Periode, s.effect3MiscValue, s.effect3MiscValueB,
       s.effect3TriggerSpell, s.effect3ChainTarget,
       r3.radiusMin AS radius3_min, r3.radiusMax AS radius3_max
  FROM aowow.dbc_spell AS s
  LEFT JOIN aowow.dbc_spellduration AS d ON d.id = s.durationId
  LEFT JOIN aowow.dbc_spellradius AS r1 ON r1.id = s.effect1RadiusId
  LEFT JOIN aowow.dbc_spellradius AS r2 ON r2.id = s.effect2RadiusId
  LEFT JOIN aowow.dbc_spellradius AS r3 ON r3.id = s.effect3RadiusId
 WHERE s.id IN (sqlc.slice('ids'))
 ORDER BY s.id;
