package structured

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
)

type collection[T any] struct {
	table     string
	selectSQL string
	deleteSQL string
	insertSQL string
	scan      func(*T) []any
	values    func(T) []any
}

func (c collection[T]) read(ctx context.Context, tx pgx.Tx, ids []int64, target func(int64) *[]T) error {
	rows, err := tx.Query(ctx, c.selectSQL, ids)
	if err != nil {
		return fmt.Errorf("load %s: %w", c.table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var item T
		if err := rows.Scan(append([]any{&id}, c.scan(&item)...)...); err != nil {
			return fmt.Errorf("scan %s: %w", c.table, err)
		}
		items := target(id)
		*items = append(*items, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("load %s: %w", c.table, err)
	}
	return nil
}

func (c collection[T]) queueReplace(batch *pgx.Batch, id int, items []T) {
	if items == nil {
		return
	}
	batch.Queue(c.deleteSQL, id)
	for i, item := range items {
		batch.Queue(c.insertSQL, append([]any{id, i + 1}, c.values(item)...)...)
	}
}

func save(ctx context.Context, tx pgx.Tx, batch *pgx.Batch) error {
	if batch.Len() == 0 {
		return nil
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("replace structured records: %w", err)
	}
	return nil
}

func ReadTransaction(ctx context.Context, pool interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{
		IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly,
	}, fn)
}

func newExperienceCollection(table, selectSQL, deleteSQL, insertSQL string) collection[models.ExperienceItem] {
	return collection[models.ExperienceItem]{table: table, selectSQL: selectSQL, deleteSQL: deleteSQL, insertSQL: insertSQL,
		scan: func(item *models.ExperienceItem) []any {
			return []any{&item.CompanyName, &item.PositionTitle, &item.StartedOn, &item.EndedOn, &item.IsCurrent, &item.Achievements}
		},
		values: func(item models.ExperienceItem) []any {
			return []any{item.CompanyName, item.PositionTitle, item.StartedOn, item.EndedOn, item.IsCurrent, item.Achievements}
		},
	}
}

func newEducationCollection(table, selectSQL, deleteSQL, insertSQL string) collection[models.EducationItem] {
	return collection[models.EducationItem]{table: table, selectSQL: selectSQL, deleteSQL: deleteSQL, insertSQL: insertSQL,
		scan: func(item *models.EducationItem) []any {
			return []any{&item.RecordType, &item.Institution, &item.CompletionYear, &item.Specialization}
		},
		values: func(item models.EducationItem) []any {
			return []any{item.RecordType, item.Institution, item.CompletionYear, item.Specialization}
		},
	}
}

func newNamedCollection(table, selectSQL, deleteSQL, insertSQL string) collection[models.NamedItem] {
	return collection[models.NamedItem]{table: table, selectSQL: selectSQL, deleteSQL: deleteSQL, insertSQL: insertSQL,
		scan: func(item *models.NamedItem) []any {
			return []any{&item.Name}
		},
		values: func(item models.NamedItem) []any {
			return []any{strings.TrimSpace(item.Name)}
		},
	}
}

func newProjectCollection(table, selectSQL, deleteSQL, insertSQL string) collection[models.ProjectItem] {
	return collection[models.ProjectItem]{table: table, selectSQL: selectSQL, deleteSQL: deleteSQL, insertSQL: insertSQL,
		scan: func(item *models.ProjectItem) []any {
			return []any{&item.Title, &item.URL, &item.Description}
		},
		values: func(item models.ProjectItem) []any {
			return []any{item.Title, item.URL, item.Description}
		},
	}
}

func newCultureCollection(table, selectSQL, deleteSQL, insertSQL string) collection[models.CultureItem] {
	return collection[models.CultureItem]{table: table, selectSQL: selectSQL, deleteSQL: deleteSQL, insertSQL: insertSQL,
		scan: func(item *models.CultureItem) []any {
			return []any{&item.Title, &item.ShortDescription, &item.Description}
		},
		values: func(item models.CultureItem) []any {
			return []any{item.Title, item.ShortDescription, item.Description}
		},
	}
}

type CareerCollections struct {
	experience collection[models.ExperienceItem]
	education  collection[models.EducationItem]
	skills     collection[models.NamedItem]
	projects   collection[models.ProjectItem]
}

var (
	Seeker = CareerCollections{
		experience: newExperienceCollection("seeker_experience",
			`SELECT seeker_id, company_name, position_title, to_char(started_on, 'YYYY-MM-DD'), to_char(ended_on, 'YYYY-MM-DD'), is_current, achievements
 FROM seeker_experience WHERE seeker_id = ANY($1::bigint[]) ORDER BY seeker_id, position`,
			`DELETE FROM seeker_experience WHERE seeker_id = $1`,
			`INSERT INTO seeker_experience (seeker_id, position, company_name, position_title, started_on, ended_on, is_current, achievements)
 VALUES ($1, $2, $3, $4, $5::text::date, $6::text::date, $7, $8)`,
		),
		education: newEducationCollection("seeker_education",
			`SELECT seeker_id, record_type, institution, completion_year, specialization
 FROM seeker_education WHERE seeker_id = ANY($1::bigint[]) ORDER BY seeker_id, position`,
			`DELETE FROM seeker_education WHERE seeker_id = $1`,
			`INSERT INTO seeker_education (seeker_id, position, record_type, institution, completion_year, specialization)
 VALUES ($1, $2, $3, $4, $5, $6)`,
		),
		skills: newNamedCollection("seeker_skill",
			`SELECT seeker_id, name
 FROM seeker_skill WHERE seeker_id = ANY($1::bigint[]) ORDER BY seeker_id, position`,
			`DELETE FROM seeker_skill WHERE seeker_id = $1`,
			`INSERT INTO seeker_skill (seeker_id, position, name)
 VALUES ($1, $2, $3)`,
		),
		projects: newProjectCollection("seeker_project",
			`SELECT seeker_id, title, url, description
 FROM seeker_project WHERE seeker_id = ANY($1::bigint[]) ORDER BY seeker_id, position`,
			`DELETE FROM seeker_project WHERE seeker_id = $1`,
			`INSERT INTO seeker_project (seeker_id, position, title, url, description)
 VALUES ($1, $2, $3, $4, $5)`,
		),
	}
	Resume = CareerCollections{
		experience: newExperienceCollection("resume_experience",
			`SELECT resume_id, company_name, position_title, to_char(started_on, 'YYYY-MM-DD'), to_char(ended_on, 'YYYY-MM-DD'), is_current, achievements
 FROM resume_experience WHERE resume_id = ANY($1::bigint[]) ORDER BY resume_id, position`,
			`DELETE FROM resume_experience WHERE resume_id = $1`,
			`INSERT INTO resume_experience (resume_id, position, company_name, position_title, started_on, ended_on, is_current, achievements)
 VALUES ($1, $2, $3, $4, $5::text::date, $6::text::date, $7, $8)`,
		),
		education: newEducationCollection("resume_education",
			`SELECT resume_id, record_type, institution, completion_year, specialization
 FROM resume_education WHERE resume_id = ANY($1::bigint[]) ORDER BY resume_id, position`,
			`DELETE FROM resume_education WHERE resume_id = $1`,
			`INSERT INTO resume_education (resume_id, position, record_type, institution, completion_year, specialization)
 VALUES ($1, $2, $3, $4, $5, $6)`,
		),
		skills: newNamedCollection("resume_skill",
			`SELECT resume_id, name
 FROM resume_skill WHERE resume_id = ANY($1::bigint[]) ORDER BY resume_id, position`,
			`DELETE FROM resume_skill WHERE resume_id = $1`,
			`INSERT INTO resume_skill (resume_id, position, name)
 VALUES ($1, $2, $3)`,
		),
		projects: newProjectCollection("resume_project",
			`SELECT resume_id, title, url, description
 FROM resume_project WHERE resume_id = ANY($1::bigint[]) ORDER BY resume_id, position`,
			`DELETE FROM resume_project WHERE resume_id = $1`,
			`INSERT INTO resume_project (resume_id, position, title, url, description)
 VALUES ($1, $2, $3, $4, $5)`,
		),
	}
	applicationSnapshot = CareerCollections{
		experience: newExperienceCollection("application_snapshot_experience",
			`SELECT application_id, company_name, position_title, to_char(started_on, 'YYYY-MM-DD'), to_char(ended_on, 'YYYY-MM-DD'), is_current, achievements
 FROM application_snapshot_experience WHERE application_id = ANY($1::bigint[]) ORDER BY application_id, position`,
			"",
			"",
		),
		education: newEducationCollection("application_snapshot_education",
			`SELECT application_id, record_type, institution, completion_year, specialization
 FROM application_snapshot_education WHERE application_id = ANY($1::bigint[]) ORDER BY application_id, position`,
			"",
			"",
		),
		skills: newNamedCollection("application_snapshot_skill",
			`SELECT application_id, name
 FROM application_snapshot_skill WHERE application_id = ANY($1::bigint[]) ORDER BY application_id, position`,
			"",
			"",
		),
		projects: newProjectCollection("application_snapshot_project",
			`SELECT application_id, title, url, description
 FROM application_snapshot_project WHERE application_id = ANY($1::bigint[]) ORDER BY application_id, position`,
			"",
			"",
		),
	}
	technology = newNamedCollection("employer_technology",
		`SELECT employer_id, name
 FROM employer_technology WHERE employer_id = ANY($1::bigint[]) ORDER BY employer_id, position`,
		`DELETE FROM employer_technology WHERE employer_id = $1`,
		`INSERT INTO employer_technology (employer_id, position, name)
 VALUES ($1, $2, $3)`,
	)
	culture = newCultureCollection("employer_culture",
		`SELECT employer_id, title, short_description, description
 FROM employer_culture WHERE employer_id = ANY($1::bigint[]) ORDER BY employer_id, position`,
		`DELETE FROM employer_culture WHERE employer_id = $1`,
		`INSERT INTO employer_culture (employer_id, position, title, short_description, description)
 VALUES ($1, $2, $3, $4, $5)`,
	)
)

func (c CareerCollections) Load(ctx context.Context, tx pgx.Tx, targets map[int64]*models.CareerDetails) error {
	if len(targets) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(targets))
	for id, target := range targets {
		ids = append(ids, id)
		*target = models.CareerDetails{
			ExperienceItems: []models.ExperienceItem{},
			EducationItems:  []models.EducationItem{},
			Skills:          []models.NamedItem{},
			Projects:        []models.ProjectItem{},
		}
	}
	if err := c.experience.read(ctx, tx, ids, func(id int64) *[]models.ExperienceItem { return &targets[id].ExperienceItems }); err != nil {
		return err
	}
	if err := c.education.read(ctx, tx, ids, func(id int64) *[]models.EducationItem { return &targets[id].EducationItems }); err != nil {
		return err
	}
	if err := c.skills.read(ctx, tx, ids, func(id int64) *[]models.NamedItem { return &targets[id].Skills }); err != nil {
		return err
	}
	return c.projects.read(ctx, tx, ids, func(id int64) *[]models.ProjectItem { return &targets[id].Projects })
}

func LoadApplicationSnapshotCareer(ctx context.Context, tx pgx.Tx, targets map[int64]*models.CareerDetails) error {
	return applicationSnapshot.Load(ctx, tx, targets)
}

func (c CareerCollections) Replace(ctx context.Context, tx pgx.Tx, id int, details models.CareerDetails) error {
	batch := &pgx.Batch{}
	c.experience.queueReplace(batch, id, details.ExperienceItems)
	c.education.queueReplace(batch, id, details.EducationItems)
	c.skills.queueReplace(batch, id, details.Skills)
	c.projects.queueReplace(batch, id, details.Projects)
	return save(ctx, tx, batch)
}

func LoadCompany(ctx context.Context, tx pgx.Tx, id int, target *models.CompanyDetails) error {
	target.Technologies = []models.NamedItem{}
	target.Culture = []models.CultureItem{}
	ids := []int64{int64(id)}
	if err := technology.read(ctx, tx, ids, func(int64) *[]models.NamedItem { return &target.Technologies }); err != nil {
		return err
	}
	return culture.read(ctx, tx, ids, func(int64) *[]models.CultureItem { return &target.Culture })
}

func ReplaceCompany(ctx context.Context, tx pgx.Tx, id int, details models.CompanyDetails) error {
	batch := &pgx.Batch{}
	technology.queueReplace(batch, id, details.Technologies)
	culture.queueReplace(batch, id, details.Culture)
	return save(ctx, tx, batch)
}
