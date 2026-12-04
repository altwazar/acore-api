package catalog

// The two gender values of characters.gender.
const (
	GenderMale   uint8 = 0
	GenderFemale uint8 = 1

	MaxGenderValue = GenderFemale
)

// genders maps the gender codes to their keys.
var genders = map[uint8]string{
	GenderMale:   "Male",
	GenderFemale: "Female",
}

// GenderName returns the human readable key for a gender code.
func GenderName(gender uint8) (string, bool) {
	name, ok := genders[gender]
	return name, ok
}
