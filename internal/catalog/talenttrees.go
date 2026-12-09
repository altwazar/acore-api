package catalog

import (
	"strconv"
	"strings"
)

// Talent trees: the name of a class's tree number (aowow_talents.tab, 0/1/2). The
// names exist only in aowow.dbc_talenttab, keyed by classMask = 2^(class-1) and
// tabNumber counted from exactly like tab; the 33 rows of that table include three
// hunter pet families with classMask = 0, which the card never asks about (pets are a
// future endpoint). The rebuild - 30 rows, one per class and tab - is written out in
// discovery/endpoint/api/v1/characters/08-dictionaries.sql, 2; name_loc8 is empty in
// all rows, so ?locale= does not change the card.

// talentTreeKey addresses a tree by the character class (characters.class, the
// classMask bit) and the tab number inside that class.
type talentTreeKey struct {
	class uint8
	tab   uint8
}

// talentTrees is keyed by (class, tab). A talent spell the aowow reference does not
// know has no tab at all and contributes to the total only - see the LEFT JOIN of
// ListCharacterTalentTrees.
var talentTrees = map[talentTreeKey]string{
	{1, 0}:  "Arms",
	{1, 1}:  "Fury",
	{1, 2}:  "Protection",
	{2, 0}:  "Holy",
	{2, 1}:  "Protection",
	{2, 2}:  "Retribution",
	{3, 0}:  "Beast Mastery",
	{3, 1}:  "Marksmanship",
	{3, 2}:  "Survival",
	{4, 0}:  "Assassination",
	{4, 1}:  "Combat",
	{4, 2}:  "Subtlety",
	{5, 0}:  "Discipline",
	{5, 1}:  "Holy",
	{5, 2}:  "Shadow",
	{6, 0}:  "Blood",
	{6, 1}:  "Frost",
	{6, 2}:  "Unholy",
	{7, 0}:  "Elemental",
	{7, 1}:  "Enhancement",
	{7, 2}:  "Restoration",
	{8, 0}:  "Arcane",
	{8, 1}:  "Fire",
	{8, 2}:  "Frost",
	{9, 0}:  "Affliction",
	{9, 1}:  "Demonology",
	{9, 2}:  "Destruction",
	{11, 0}: "Balance",
	{11, 1}: "Feral Combat",
	{11, 2}: "Restoration",
}

// TalentTreeName returns the name of a class's tree. class is characters.class and
// tab the aowow_talents.tab number.
func TalentTreeName(class uint8, tab uint8) (string, bool) {
	name, ok := talentTrees[talentTreeKey{class: class, tab: tab}]
	return name, ok
}

// TalentTreeImage is the stem of the tree's art files: the static tree of the web
// front names the backdrop, the tab icon and the node overlay
// <class file>_<tab number + 1> - paladin_1.jpg, paladin_1.gif - and the class file
// is the lowercased dictionary key of ClassName. The API answers the stem and the
// front composes the directory and the extension
// (discovery/endpoint/api/v1/talents/03-tree-art.sql checks that the 30 database
// trees map onto exactly these 30 stems).
func TalentTreeImage(class uint8, tab uint8) (string, bool) {
	if _, ok := talentTrees[talentTreeKey{class: class, tab: tab}]; !ok {
		return "", false
	}
	name, ok := ClassName(class)
	if !ok {
		return "", false
	}
	return strings.ToLower(name) + "_" + strconv.Itoa(int(tab)+1), true
}
