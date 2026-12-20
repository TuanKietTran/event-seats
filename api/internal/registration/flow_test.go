package registration

import "testing"

// oneStep is a minimal valid choice step.
func oneStep() FlowStep {
	return FlowStep{
		Key:   "snacks",
		Title: "Snacks",
		Kind:  FlowChoice,
		Options: []FlowOption{
			{ID: "popcorn", Label: "Popcorn"},
		},
	}
}

func clone(s FlowStep) []FlowStep { return []FlowStep{s} }

func TestValidateFlowSteps(t *testing.T) {
	valid := oneStep()
	if _, err := ValidateFlowSteps(clone(valid)); err != nil {
		t.Fatalf("valid step rejected: %v", err)
	}

	tests := []struct {
		name  string
		steps []FlowStep
	}{
		{"too many steps", []FlowStep{valid, valid, valid, valid, valid}},
		{"empty key", []FlowStep{FlowStep{Key: "", Title: "T", Kind: FlowText}}},
		{"bad key chars", []FlowStep{FlowStep{Key: "My Key!", Title: "T", Kind: FlowText}}},
		{"duplicate key", []FlowStep{valid, valid}},
		{"empty title", []FlowStep{FlowStep{Key: "a", Title: "", Kind: FlowText}}},
		{"title too long", []FlowStep{FlowStep{Key: "a", Title: string(make([]byte, maxFlowTitleLen+1)), Kind: FlowText}}},
		{"unknown kind", []FlowStep{FlowStep{Key: "a", Title: "T", Kind: "slider"}}},
		{"choice without options", []FlowStep{FlowStep{Key: "a", Title: "T", Kind: FlowChoice}}},
		{"multi without options", []FlowStep{FlowStep{Key: "a", Title: "T", Kind: FlowMulti}}},
		{"too many options", []FlowStep{FlowStep{
			Key: "a", Title: "T", Kind: FlowChoice,
			Options: make([]FlowOption, maxFlowOptions+1),
		}}},
		{"option without label", []FlowStep{FlowStep{
			Key: "a", Title: "T", Kind: FlowChoice, Options: []FlowOption{{ID: "x", Label: ""}},
		}}},
		{"duplicate option id", []FlowStep{FlowStep{
			Key: "a", Title: "T", Kind: FlowChoice,
			Options: []FlowOption{{ID: "x", Label: "X"}, {ID: "x", Label: "Y"}},
		}}},
		{"text step with options", []FlowStep{FlowStep{
			Key: "a", Title: "T", Kind: FlowText,
			Options: []FlowOption{{ID: "x", Label: "X"}},
		}}},
	}
	for _, tt := range tests {
		if _, err := ValidateFlowSteps(tt.steps); err == nil {
			t.Errorf("%s: expected error, got none", tt.name)
		}
	}
}

func TestValidateFlowStepsTrimAndAcceptsFour(t *testing.T) {
	steps := make([]FlowStep, 0, 4)
	for i := range 4 {
		s := FlowStep{Key: "step", Title: " T ", Kind: FlowText}
		s.Key = string(rune('a'+i)) + "-key"
		s.Title = " Title "
		steps = append(steps, s)
	}
	got, err := ValidateFlowSteps(steps)
	if err != nil {
		t.Fatalf("4 text steps rejected: %v", err)
	}
	if got[0].Title != "Title" || got[0].Options != nil {
		t.Fatalf("steps not normalized: %+v", got[0])
	}
}
