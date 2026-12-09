package talents

import (
	"context"
	"errors"
)

// fakeRepository is the unit-test stand-in for the sqlc repository. The rows it
// returns are the shapes the integration tests measure against the real database;
// the fake only lets the handler and service tests run without one.
type fakeRepository struct {
	owner      Owner
	found      bool
	err        error // errors the character lookup answers
	talentsErr error // errors the talents query answers
	talents    []TalentRow

	calls        int
	lastGetID    int32
	lastGetNameS string
}

func (f *fakeRepository) CharacterByID(_ context.Context, id int32) (Owner, bool, error) {
	f.calls++
	f.lastGetID = id
	if f.err != nil {
		return Owner{}, false, f.err
	}
	if !f.found {
		return Owner{}, false, nil
	}
	return f.owner, true, nil
}

func (f *fakeRepository) CharacterByName(_ context.Context, name string) (Owner, bool, error) {
	f.calls++
	f.lastGetNameS = name
	if f.err != nil {
		return Owner{}, false, f.err
	}
	if !f.found {
		return Owner{}, false, nil
	}
	return f.owner, true, nil
}

func (f *fakeRepository) Talents(_ context.Context, characterID int32) ([]TalentRow, error) {
	f.calls++
	if f.talentsErr != nil {
		return nil, f.talentsErr
	}
	if characterID != f.owner.ID {
		return nil, errors.New("talents read for a character the lookup did not answer")
	}
	return f.talents, nil
}
