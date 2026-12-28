package registration

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Templates lists the built-in templates followed by the saved ones.
func (s *Store) Templates(ctx context.Context) ([]Template, error) {
	out := BuiltinTemplates()
	rows, err := s.pool.Query(ctx, `SELECT spec FROM event_templates WHERE tenant_id = $1 ORDER BY key`, s.tenant)
	if err != nil {
		return nil, err
	}
	saved, err := pgx.CollectRows(rows, pgx.RowTo[Template])
	if err != nil {
		return nil, err
	}
	return append(out, saved...), nil
}

// SaveTemplate creates or replaces a saved template. Events already created
// from it keep their own rules.
func (s *Store) SaveTemplate(ctx context.Context, t Template) (Template, error) {
	tenant, err := s.owner()
	if err != nil {
		return Template{}, err
	}
	t, err = validateTemplate(t)
	if err != nil {
		return Template{}, err
	}
	if err := s.checkLook(ctx, s.pool, t.Look); err != nil {
		return Template{}, err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO event_templates (tenant_id, key, spec) VALUES ($1, $2, $3)
		ON CONFLICT (tenant_id, key) DO UPDATE SET spec = EXCLUDED.spec, updated_at = now()`, tenant, t.Key, t)
	return t, err
}

// DeleteTemplate removes a saved template.
func (s *Store) DeleteTemplate(ctx context.Context, key string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM event_templates WHERE tenant_id = $1 AND key = $2`, s.tenant, key)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrTemplateNotFound
	}
	return err
}

// template finds a template by key; an empty key is the custom one.
func (s *Store) template(ctx context.Context, key string) (Template, error) {
	if key == "" {
		key = CustomTemplate
	}
	for _, t := range BuiltinTemplates() {
		if t.Key == key {
			return t, nil
		}
	}
	var t Template
	err := s.pool.QueryRow(ctx, `SELECT spec FROM event_templates WHERE tenant_id = $1 AND key = $2`, s.tenant, key).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, fmt.Errorf("%w: there is no template %q", ErrInvalidInput, key)
	}
	return t, err
}
