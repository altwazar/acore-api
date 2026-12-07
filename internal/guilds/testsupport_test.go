package guilds

import (
	"context"
	"errors"
)

// fakeRepository is the test double of Repository: it answers a canned row set
// or a canned error and counts the calls, so the tests can also assert that a
// rejected request never reaches the data layer.
type fakeRepository struct {
	rows  []Row
	err   error
	calls int
}

func (f *fakeRepository) ListNames(_ context.Context) ([]Row, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.rows == nil {
		return []Row{}, nil
	}
	return f.rows, nil
}

var errFakeDB = errors.New("error 1146: table doesn't exist")
