package guilds

import "context"

// Service answers the directory: one repository call, mapped onto the DTOs. Thin
// on purpose - the rows carry no numeric codes to translate through
// internal/catalog, and a later stage (the guild card) builds here.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// List returns every guild in the directory's one order (name, guildid). The
// empty guild table still answers a JSON array, not null - the same rule the
// empty character selection follows.
func (s *Service) List(ctx context.Context) ([]Guild, error) {
	rows, err := s.repo.ListNames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Guild, 0, len(rows))
	for _, row := range rows {
		out = append(out, Guild{ID: row.ID, Name: row.Name})
	}
	return out, nil
}
