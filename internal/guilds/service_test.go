package guilds

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceListMapsRows(t *testing.T) {
	repo := &fakeRepository{rows: []Row{
		{ID: 8, Name: "Apocalyptic Lament"},
		{ID: 6, Name: "Border Knights"},
	}}

	got, err := NewService(repo).List(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []Guild{{ID: 8, Name: "Apocalyptic Lament"}, {ID: 6, Name: "Border Knights"}}, got)
	assert.Equal(t, 1, repo.calls, "one directory read per request")
}

// An empty guild table is a valid empty directory: the service answers an empty
// slice, so the handler marshals [] not null.
func TestServiceListEmptyTable(t *testing.T) {
	got, err := NewService(&fakeRepository{rows: nil}).List(context.Background())
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Empty(t, got)
}

func TestServiceListPropagatesRepositoryError(t *testing.T) {
	repo := &fakeRepository{err: errFakeDB}
	got, err := NewService(repo).List(context.Background())
	assert.Nil(t, got)
	assert.ErrorIs(t, err, errFakeDB)
}
