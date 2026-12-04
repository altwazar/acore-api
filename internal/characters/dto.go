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
