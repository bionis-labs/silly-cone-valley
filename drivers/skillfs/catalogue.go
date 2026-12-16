package skillfs

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

//go:embed catalogue.json
var embeddedCatalogue []byte

type catalogueFile struct {
	Skills []catalogueDTO `json:"skills"`
}

type catalogueDTO struct {
	Name        string `json:"name"`
	Source      string `json:"source"`
	Path        string `json:"path"`
	Commit      string `json:"commit"`
	UserRun     bool   `json:"user_run"`
	Description string `json:"description"`
}

func Catalogue() ([]domain.CatalogueSkill, error) {
	return parseCatalogue(embeddedCatalogue)
}

func parseCatalogue(data []byte) ([]domain.CatalogueSkill, error) {
	var file catalogueFile
	if err := json.Unmarshal(data, &file, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("skillfs: read the catalogue: %w", err)
	}
	out := make([]domain.CatalogueSkill, 0, len(file.Skills))
	seen := map[domain.SkillID]bool{}
	for _, dto := range file.Skills {
		ref, err := domain.ParseSkillRef(dto.Name, dto.Source, dto.Path, dto.Commit)
		if err != nil {
			return nil, fmt.Errorf("skillfs: catalogue entry %q: %w", dto.Name, err)
		}
		if seen[ref.Name()] {
			return nil, fmt.Errorf("skillfs: catalogue entry %q is listed twice", dto.Name)
		}
		seen[ref.Name()] = true
		entry, err := domain.NewCatalogueSkill(ref, dto.UserRun, dto.Description)
		if err != nil {
			return nil, fmt.Errorf("skillfs: catalogue entry %q: %w", dto.Name, err)
		}
		out = append(out, entry)
	}
	return out, nil
}
