package plugin

import skillspec "github.com/Tangerg/scope/skills"

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s Skill) name() string { return s.Name }

func (s *Skill) admit() error {
	return skillspec.Summary{Name: s.Name, Description: s.Description}.Validate()
}
