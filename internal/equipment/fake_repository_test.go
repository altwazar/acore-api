package equipment

import (
	"context"
	"errors"
)

// fakeRepository is the unit-test stand-in for the sqlc repository. The rows it
// returns are the shapes the integration tests measure against the real database; the
// fake only lets the handler and service tests run without one.
type fakeRepository struct {
	owner    Owner
	found    bool
	err      error // errors the character lookup answers
	itemsErr error // errors the equipment query answers
	items    []ItemRow

	calls       int
	lastLocale  string
	lastGetID   int32
	lastGetName string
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
	f.lastGetName = name
	if f.err != nil {
		return Owner{}, false, f.err
	}
	if !f.found {
		return Owner{}, false, nil
	}
	return f.owner, true, nil
}

func (f *fakeRepository) Items(_ context.Context, characterID int32, locale string) ([]ItemRow, error) {
	f.calls++
	f.lastLocale = locale
	if f.itemsErr != nil {
		return nil, f.itemsErr
	}
	if characterID != f.owner.ID {
		return nil, errors.New("equipment read for a character the lookup did not answer")
	}
	return f.items, nil
}
