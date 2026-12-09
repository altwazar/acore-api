// Package talenttrees answers GET /api/v1/catalog/talent-trees: the full talent tree
// of a class - the thirty class trees with their nodes, positions, prerequisites and
// rank texts - the reference the front draws a talent calculator from (stage 10,
// discovery/endpoint/api/v1/talents/).
//
// Like the guild directory this is a database-backed directory under /api/v1/catalog
// (the prefix is in the public allowlist), so it carries the usual handler -> service
// -> repository layers and can answer 500. Unlike the guild directory its data is the
// aowow reference: dbc_talent (the 892 nodes), dbc_talenttab (the 33 trees) and the
// texts and icons of the rank spells in dbc_spell and dbc_spellicon.
//
// The three hunter pet trees (classMask = 0) are excluded: pet talents never appear in
// character_talent (discovery/endpoint/api/v1/characters/08-dictionaries.sql, 2) and a
// calculator for them is out of scope. Tree and node texts are enUS-only on this
// server, so ?locale= is validated and echoed but selects nothing.
//
// Two data shapes the client must know (02-tree-catalog.sql, 3): the rank descriptions
// are tooltip templates with substitution codes ($s1%, ${0.36*$mw}) - the numbers are
// NOT substituted, this is what the live client renders - and two nodes reference a
// prerequisite talent the catalog itself does not contain (1409, 1994): requires names
// the id without a resolvable node.
package talenttrees

// Response is a tree of the catalog: its identity, its dictionaries, and the nodes
// laid out on the grid. Trees are ordered by class and tab number, nodes by (row,
// col) - a fixed order, so there is no pagination and no sort parameter; a filtered
// answer holds three trees at most.
type TreeDTO struct {
	TreeID int32 `json:"treeId"`
	Class  int   `json:"class"`
	// ClassName is the dictionary key of internal/catalog; the class bit of
	// classMask decodes to it (02-tree-catalog.sql, 2).
	ClassName string `json:"className,omitempty"`
	// Tab is the tree number inside the class, 0/1/2 - the same number the card's
	// talents block and internal/catalog.TalentTreeName use.
	Tab  int    `json:"tab"`
	Name string `json:"name"`
	// Icon is the tree icon (the spell icon of dbc_talenttab.iconId, lowercased last
	// path part) and Image the stem of the tree art files: the front composes
	// /images/wow/talents/{backgrounds,icons}/<image>.jpg and
	// /images/wow/talents/trees/<image>.gif from it (03-tree-art.sql).
	Icon    string    `json:"icon"`
	Image   string    `json:"image"`
	Talents []NodeDTO `json:"talents"`
}

// NodeDTO is one talent of the tree, at its grid position. id is aowow_talents.id -
// the same key the character talents endpoint reports as talentId - so the two
// answers join on it.
type NodeDTO struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
	Row  int    `json:"row"`
	Col  int    `json:"col"`
	// MaxRank is the number of ranks the talent has (1/2/3/5 in WotLK, never 4 -
	// 02-tree-catalog.sql, 1); ranks carries exactly that many entries.
	MaxRank  int          `json:"maxRank"`
	Requires []RequireDTO `json:"requires,omitempty"`
	Ranks    []RankDTO    `json:"ranks"`
}

// RequireDTO is one prerequisite: the talent node that must be learned and how many
// of its ranks. reqRank 0 in the data always points at a one-rank talent and is
// normalized to 1 (02-tree-catalog.sql, 3); the target id can be a node the catalog
// does not contain (two such links exist), the front must tolerate that.
type RequireDTO struct {
	TalentID int32 `json:"talentId"`
	Rank     int   `json:"rank"`
}

// RankDTO is one rank of a node: the spell of that rank and its tooltip text. Name
// and icon are the same for every rank of a talent (117 of the 892 talents change
// only the description between ranks, 02-tree-catalog.sql, 4), so they live on the
// node, not on the rank. The description is a template with substitution codes, not
// expanded.
type RankDTO struct {
	Rank        int    `json:"rank"`
	SpellID     int32  `json:"spellId"`
	Description string `json:"description,omitempty"`
}

// Meta is the meta block of the directory: the tree count and the echoed locale,
// like the guild directory - no pagination, the answer is always complete.
type Meta struct {
	Total  int    `json:"total"`
	Locale string `json:"locale"`
}
