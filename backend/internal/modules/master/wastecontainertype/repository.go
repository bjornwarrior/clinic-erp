package wastecontainertype

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

var (
	ErrNotFound  = errors.New("data kemasan TPS tidak ditemukan")
	ErrDuplicate = errors.New("kode kemasan TPS sudah terdaftar (duplikat)")
)

const (
	selectColumnsSQL = `c."id", c."code", c."name", COALESCE(c."description", ''), c."is_active", c."created_at", c."updated_at"`
	fromClauseSQL    = `"master"."waste_container_types" c`
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, req CreateWasteContainerTypeRequest) (*WasteContainerType, error) {
	query := `
		INSERT INTO master.waste_container_types ("code", "name", "description", "is_active")
		VALUES ($1, $2, NULLIF($3, ''), $4)
		RETURNING id`

	var id int
	err := r.db.QueryRow(ctx, query, req.Code, req.Name, req.Description, req.IsActive).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, fmt.Errorf("create waste_container_types: %w", err)
	}
	return r.GetByID(ctx, id)
}

func (r *Repository) GetByID(ctx context.Context, id int) (*WasteContainerType, error) {
	query := fmt.Sprintf("SELECT %s FROM %s WHERE c.id = $1", selectColumnsSQL, fromClauseSQL)

	var item WasteContainerType
	err := r.db.QueryRow(ctx, query, id).Scan(
		&item.ID,
		&item.Code,
		&item.Name,
		&item.Description,
		&item.IsActive,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get waste_container_types by id: %w", err)
	}
	return &item, nil
}

func (r *Repository) List(ctx context.Context, filter ListWasteContainerTypeFilter) ([]WasteContainerType, int64, error) {
	conditions := []string{"1=1"}
	var args []interface{}
	argIdx := 1
	if strings.TrimSpace(filter.Search) != "" {
		escaped := queryutil.EscapeLikePattern(strings.TrimSpace(filter.Search))
		placeholder := "$" + strconv.Itoa(argIdx)
		searchParts := []string{
			`c."code" ILIKE '%' || ` + placeholder + ` || '%' ESCAPE '\'`,
			`c."name" ILIKE '%' || ` + placeholder + ` || '%' ESCAPE '\'`,
			`COALESCE(c."description", '') ILIKE '%' || ` + placeholder + ` || '%' ESCAPE '\'`,
		}
		conditions = append(conditions, "("+strings.Join(searchParts, " OR ")+")")
		args = append(args, escaped)
		argIdx++
	}
	if filter.IsActive != nil {
		conditions = append(conditions, `c.is_active = $`+strconv.Itoa(argIdx))
		args = append(args, *filter.IsActive)
		argIdx++
	}

	whereClause := "WHERE " + strings.Join(conditions, " AND ")

	var total int64
	countQuery := "SELECT COUNT(*) FROM " + fromClauseSQL + " " + whereClause
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count waste_container_types: %w", err)
	}

	allowedSort := map[string]string{
		"id":         `c."id"`,
		"code":       `c."code"`,
		"name":       `c."name"`,
		"is_active":  `c."is_active"`,
		"created_at": `c."created_at"`,
		"updated_at": `c."updated_at"`,
	}
	sortCol, sortDir := queryutil.SanitizeSort(filter.SortBy, filter.SortOrder, allowedSort, "c.created_at")

	limitPlaceholder := "$" + strconv.Itoa(argIdx)
	offsetPlaceholder := "$" + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, (filter.Page-1)*filter.Limit)

	listQuery := fmt.Sprintf("SELECT %s FROM %s %s ORDER BY %s %s LIMIT %s OFFSET %s",
		selectColumnsSQL, fromClauseSQL, whereClause, sortCol, sortDir, limitPlaceholder, offsetPlaceholder)

	rows, err := r.db.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list waste_container_types: %w", err)
	}
	defer rows.Close()

	items := make([]WasteContainerType, 0)
	for rows.Next() {
		var item WasteContainerType
		if err := rows.Scan(
			&item.ID,
			&item.Code,
			&item.Name,
			&item.Description,
			&item.IsActive,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *Repository) Update(ctx context.Context, id int, req UpdateWasteContainerTypeRequest) (*WasteContainerType, error) {
	query := `
		UPDATE master.waste_container_types
		SET "code" = $1, "name" = $2, "description" = NULLIF($3, ''), "is_active" = $4, updated_at = NOW()
		WHERE id = $5`

	tag, err := r.db.Exec(ctx, query, req.Code, req.Name, req.Description, req.IsActive, id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, fmt.Errorf("update waste_container_types: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.GetByID(ctx, id)
}

func (r *Repository) Delete(ctx context.Context, id int) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM master.waste_container_types WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete waste_container_types: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
