package registration

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// FlowStepKind is the type of input a flow step asks the booker for.
type FlowStepKind string

const (
	// FlowChoice is a single choice out of a list of options.
	FlowChoice FlowStepKind = "choice"
	// FlowMulti allows picking several options.
	FlowMulti FlowStepKind = "multi"
	// FlowText is a free text field.
	FlowText FlowStepKind = "text"
)

// FlowOption is one pickable option of a choice or multi step.
type FlowOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// FlowStep is one panel of an event's booking flow between seat picking and
// checkout.
type FlowStep struct {
	Key      string       `json:"key"`
	Title    string       `json:"title"`
	Kind     FlowStepKind `json:"kind"`
	Required bool         `json:"required"`
	Options  []FlowOption `json:"options,omitempty"`
}

// FlowStep limits, kept small on purpose.
const (
	MaxFlowSteps       = 4
	maxFlowOptions     = 8
	maxFlowKeyLen      = 64
	maxFlowTitleLen    = 80
	maxFlowOptionIDLen = 64
	maxFlowLabelLen    = 80
)

var flowKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ValidateFlowSteps checks a flow definition against the limits and returns
// the steps as stored: options trimmed away for text steps.
func ValidateFlowSteps(steps []FlowStep) ([]FlowStep, error) {
	if len(steps) > MaxFlowSteps {
		return nil, fmt.Errorf("%w: at most %d flow steps are allowed", ErrInvalidInput, MaxFlowSteps)
	}

	seen := make(map[string]bool, len(steps))
	out := make([]FlowStep, 0, len(steps))
	for i, s := range steps {
		s.Key = strings.TrimSpace(s.Key)
		s.Title = strings.TrimSpace(s.Title)
		if !flowKeyRe.MatchString(s.Key) || len(s.Key) > maxFlowKeyLen {
			return nil, fmt.Errorf("%w: step %d key must be a short lowercase identifier", ErrInvalidInput, i+1)
		}
		if seen[s.Key] {
			return nil, fmt.Errorf("%w: step %d key %q is duplicated", ErrInvalidInput, i+1, s.Key)
		}
		seen[s.Key] = true
		if s.Title == "" || len(s.Title) > maxFlowTitleLen {
			return nil, fmt.Errorf("%w: step %d needs a title of 1-%d characters", ErrInvalidInput, i+1, maxFlowTitleLen)
		}

		switch s.Kind {
		case FlowChoice, FlowMulti:
			if len(s.Options) < 1 || len(s.Options) > maxFlowOptions {
				return nil, fmt.Errorf("%w: step %d needs 1-%d options", ErrInvalidInput, i+1, maxFlowOptions)
			}
			optionIDs := make(map[string]bool, len(s.Options))
			for j, o := range s.Options {
				o.ID = strings.TrimSpace(o.ID)
				o.Label = strings.TrimSpace(o.Label)
				if o.ID == "" || len(o.ID) > maxFlowOptionIDLen {
					return nil, fmt.Errorf("%w: step %d option %d needs an id of 1-%d characters", ErrInvalidInput, i+1, j+1, maxFlowOptionIDLen)
				}
				if optionIDs[o.ID] {
					return nil, fmt.Errorf("%w: step %d option %d id %q is duplicated", ErrInvalidInput, i+1, j+1, o.ID)
				}
				optionIDs[o.ID] = true
				if o.Label == "" || len(o.Label) > maxFlowLabelLen {
					return nil, fmt.Errorf("%w: step %d option %d needs a label of 1-%d characters", ErrInvalidInput, i+1, j+1, maxFlowLabelLen)
				}
				s.Options[j] = o
			}
		case FlowText:
			if len(s.Options) != 0 {
				return nil, fmt.Errorf("%w: step %d is a text step and must not have options", ErrInvalidInput, i+1)
			}
			s.Options = nil
		default:
			return nil, fmt.Errorf("%w: step %d kind must be %q, %q or %q", ErrInvalidInput, i+1, FlowChoice, FlowMulti, FlowText)
		}
		out = append(out, s)
	}
	return out, nil
}

// Answers maps a flow step key to what the booker chose: one option id for a
// choice step, any number for a multi step, one text for a text step.
type Answers map[string][]string

const maxAnswerLen = 500

// validateAnswers checks a booker's answers against the event's steps and drops
// empty ones.
func validateAnswers(steps []FlowStep, answers Answers) (Answers, error) {
	out := Answers{}
	known := make(map[string]bool, len(steps))
	for _, step := range steps {
		known[step.Key] = true
		var given []string
		for _, a := range answers[step.Key] {
			if a = strings.TrimSpace(a); a != "" {
				given = append(given, a)
			}
		}
		if len(given) == 0 {
			if step.Required {
				return nil, fmt.Errorf("%w: %q needs an answer", ErrInvalidInput, step.Title)
			}
			continue
		}
		if step.Kind != FlowMulti && len(given) > 1 {
			return nil, fmt.Errorf("%w: %q takes one answer", ErrInvalidInput, step.Title)
		}
		seen := map[string]bool{}
		for _, a := range given {
			if step.Kind == FlowText {
				if len(a) > maxAnswerLen {
					return nil, fmt.Errorf("%w: the answer to %q is too long", ErrInvalidInput, step.Title)
				}
				continue
			}
			isOption := slices.ContainsFunc(step.Options, func(o FlowOption) bool { return o.ID == a })
			if !isOption || seen[a] {
				return nil, fmt.Errorf("%w: %q is not a valid answer to %q", ErrInvalidInput, a, step.Title)
			}
			seen[a] = true
		}
		out[step.Key] = given
	}
	for key := range answers {
		if !known[key] {
			return nil, fmt.Errorf("%w: this event has no step %q", ErrInvalidInput, key)
		}
	}
	return out, nil
}

// flowStepsRaw scans a jsonb column without reflection magic: pgx hands the
// raw bytes over and encoding/json does the rest.
type flowStepsRaw []FlowStep

// Scan implements pgx's ValScanner so `rows.Scan(&raw)` works.
func (r *flowStepsRaw) Scan(src any) error {
	*r = nil
	if src == nil {
		return nil
	}
	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("flow_steps: unexpected source %T", src)
	}
	return json.Unmarshal(data, (*[]FlowStep)(r))
}

// flowStepsParam converts steps for use as a query parameter.
func flowStepsParam(steps []FlowStep) any {
	if len(steps) == 0 {
		return []byte("[]")
	}
	data, err := json.Marshal(steps)
	if err != nil {
		return []byte("[]") // validated before this point, cannot happen
	}
	return data
}
