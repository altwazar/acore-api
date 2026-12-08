package characters

// GuildRef is the guild block of a card. A character without a guild carries a nil
// pointer, so "guild" is absent from the JSON, not null (AGENTS.md).
type GuildRef struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// Card is one row of the list. The code fields (race, class, gender) are the numbers
// from the database, the *Name fields come from internal/catalog. The catalog covers
// every code an existing character can carry, so the names are always present; if a
// future server introduces a code the dictionary does not know, the code is still
// reported and only the name is omitted.
type Card struct {
	ID         int32     `json:"id"`
	Name       string    `json:"name"`
	Level      int       `json:"level"`
	Gender     int       `json:"gender"`
	GenderName *string   `json:"genderName,omitempty"`
	Race       int       `json:"race"`
	RaceName   *string   `json:"raceName,omitempty"`
	Faction    *string   `json:"faction,omitempty"`
	Class      int       `json:"class"`
	ClassName  *string   `json:"className,omitempty"`
	IsBot      bool      `json:"isBot"`
	Guild      *GuildRef `json:"guild,omitempty"`
}

// Detail is one character card, the answer of GET /api/v1/characters/{id} and
// GET /api/v1/characters/by-name/{name} (stage 9). It repeats the list card's fields
// and adds the blocks measured in discovery/endpoint/api/v1/characters/07-card.sql.
// A block with no data is absent from the JSON, not null (AGENTS.md): guild for a
// guild-less character, achievements for a character without a single row, arena when
// neither teams nor bracket ratings exist, talents when none were learned, botType
// when the account has no playerbots_account_type row. skills is always present -
// every character including level 1 ones holds their weapon and language lines.
// lastSeenAt is the one exception to the omission rule: the unix-zero convention
// writes it as null (logout_time = 0).
//
// The appearance fields are raw display numbers (creature model, hair style ids);
// turning them into names is a client-side concern, the database only counts them.
// All durations are seconds as stored by the server, all money is copper.
type Detail struct {
	ID         int32   `json:"id"`
	Name       string  `json:"name"`
	Level      int     `json:"level"`
	Gender     int     `json:"gender"`
	GenderName *string `json:"genderName,omitempty"`
	Race       int     `json:"race"`
	RaceName   *string `json:"raceName,omitempty"`
	Faction    *string `json:"faction,omitempty"`
	Class      int     `json:"class"`
	ClassName  *string `json:"className,omitempty"`

	Skin        int `json:"skin"`
	Face        int `json:"face"`
	HairStyle   int `json:"hairStyle"`
	HairColor   int `json:"hairColor"`
	FacialStyle int `json:"facialStyle"`

	CreationDate      string  `json:"creationDate"`
	Online            bool    `json:"online"`
	LastSeenAt        *string `json:"lastSeenAt"`
	TimePlayedSeconds int64   `json:"timePlayedSeconds"`
	LevelTimeSeconds  int64   `json:"levelTimeSeconds"`

	MoneyCopper int64       `json:"moneyCopper"`
	PvP         PvPCounters `json:"pvp"`

	Achievements *Achievements `json:"achievements,omitempty"`
	Guild        *GuildCard    `json:"guild,omitempty"`
	Arena        *ArenaCard    `json:"arena,omitempty"`
	Skills       []Skill       `json:"skills"`
	Talents      *Talents      `json:"talents,omitempty"`

	// hasSecondBuild and activeSpec are about the talent groups, not about the talents
	// block, so they live on the card and not inside "talents": the two columns of
	// characters exist for every character, including one without a single learned
	// talent, while the block is absent for those. activeSpec is the group the
	// character stands in, in the numbering of talents.specs[].spec (the bit, so 1
	// for the first group and 2 for the second), and it is present only when a second
	// group exists at all - with one group the answer is the same for every character
	// of this roster and says nothing about the character
	// (discovery/endpoint/api/v1/characters/11-active-spec.sql, 5).
	HasSecondBuild bool `json:"hasSecondBuild"`
	ActiveSpec     *int `json:"activeSpec,omitempty"`

	IsBot       bool    `json:"isBot"`
	BotType     *int    `json:"botType,omitempty"`
	BotTypeName *string `json:"botTypeName,omitempty"`
}

// PvPCounters are the arena/battlefield counters of characters. arenaPoints and the
// yesterday columns are dead on this server and absent from the response
// (discovery/gaps is mirrored in openapi.yaml "Known data gaps").
type PvPCounters struct {
	HonorPoints      int64 `json:"honorPoints"`
	HonorPointsToday int64 `json:"honorPointsToday"`
	Kills            int64 `json:"kills"`
	KillsToday       int64 `json:"killsToday"`
}

// Achievements is the summary block: how many rows of character_achievement the
// character has and what they are worth. The points come from the aowow reference -
// acore_world has no usable achievement catalog (07-card.sql, 5).
type Achievements struct {
	Count  int64 `json:"count"`
	Points int64 `json:"points"`
}

// GuildCard is the list card's guild block plus the rank: the rid of guild_member
// with the label of guild_rank.rname, and whether the character is the guild leader
// (guild.leaderguid). rankName is omitted only when the member points at a rank row
// that does not exist, which the fixtures and the roster rule out (04-verify).
type GuildCard struct {
	ID       int32   `json:"id"`
	Name     string  `json:"name"`
	Rank     int     `json:"rank"`
	RankName *string `json:"rankName,omitempty"`
	IsLeader bool    `json:"isLeader"`
}

// ArenaTeamCard is one membership: the team with its bracket code (arena_team.type)
// and team rating, and whether the character is the captain (captainGuid).
type ArenaTeamCard struct {
	ID        int32   `json:"id"`
	Name      string  `json:"name"`
	Type      int     `json:"type"`
	Bracket   *string `json:"bracket,omitempty"`
	Rating    int     `json:"rating"`
	IsCaptain bool    `json:"isCaptain"`
}

// BracketRating is one character_arena_stats row: the slot code and the bracket key
// from the dictionary, the current and the best rating of that bracket.
type BracketRating struct {
	Slot    int     `json:"slot"`
	Bracket *string `json:"bracket,omitempty"`
	Mmr     int     `json:"mmr"`
	MaxMmr  int     `json:"maxMmr"`
}

// ArenaCard groups both arena blocks; the whole block is absent when both are empty,
// and each half is absent on its own - ratings without teams (the disband case,
// 09-verify-card-fixtures.sql, 4) and teams without ratings (new recruits) both exist.
type ArenaCard struct {
	Teams    []ArenaTeamCard `json:"teams,omitempty"`
	Brackets []BracketRating `json:"brackets,omitempty"`
}

// Skill is one character_skills row named through the aowow dictionary: the skill id
// and its category code, each paired with the dictionary label. Unknown ids keep the
// code and lose the labels (the dto.go rule). The list is grouped: ascending by the
// category code, ascending by skill id inside a category.
type Skill struct {
	Skill        int     `json:"skill"`
	SkillName    *string `json:"skillName,omitempty"`
	Category     *int    `json:"category,omitempty"`
	CategoryName *string `json:"categoryName,omitempty"`
	Value        int     `json:"value"`
	Max          int     `json:"max"`
}

// TalentTree is one tree of one specialization: the tab number inside the character's
// class, the dictionary name of that tree, and the points the specialization has spent
// in it. Trees where it spent nothing are left out.
type TalentTree struct {
	Tab      int     `json:"tab"`
	TreeName *string `json:"treeName,omitempty"`
	Points   int64   `json:"points"`
}

// TalentSpec is one talent group (build) of the character: its total spent points and
// the trees they stand in. spec is the bit of character_talent.specMask - 1 for the
// first group, 2 for the second. The roster stores no name for a group and the engine
// numbers them from 0 in character_action, so the bit is the only stable identifier;
// the same character's two builds are therefore spec 1 and spec 2.
type TalentSpec struct {
	Spec   int          `json:"spec"`
	Points int64        `json:"points"`
	Trees  []TalentTree `json:"trees,omitempty"`
}

// Talents is the talent block: the builds of the character and the points each has
// invested per tree. A build with no points, and the whole block for a character
// without talent rows, are absent rather than empty; unspent points are not reported,
// because the split of a remainder between two builds is undefined (and one build is
// all this roster stores anyway).
type Talents struct {
	Specs []TalentSpec `json:"specs"`
}
