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

-- name: ListTalentTreeNodes :many
SELECT tt.id            AS tree_id,
       tt.classMask     AS class_mask,
       tt.tabNumber     AS tab_number,
       tt.name_loc0     AS tree_name,
       LOWER(SUBSTRING_INDEX(si0.iconPath, CHAR(92), -1)) AS tree_icon,
       d.id             AS talent_id,
       d.`row`          AS talent_row,
       d.`column`       AS talent_col,
       d.reqTalent      AS req_talent,
       d.reqRank        AS req_rank,
       s1.name_loc0     AS talent_name,
       LOWER(COALESCE(SUBSTRING_INDEX(si1.iconPath, CHAR(92), -1), '')) AS talent_icon,
       d.rank1, d.rank2, d.rank3, d.rank4, d.rank5,
       s1.description_loc0 AS description1,
       s2.description_loc0 AS description2,
       s3.description_loc0 AS description3,
       s4.description_loc0 AS description4,
       s5.description_loc0 AS description5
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
