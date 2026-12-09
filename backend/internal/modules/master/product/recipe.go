package product

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/master/uomconv"
)

// DBTX is the minimal executor contract so recipe mutations and their audit
// history can be committed inside one transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type RecipeItem struct {
	ID             string  `json:"id"`
	ProductID      int     `json:"product_id"`
	IngredientID   int     `json:"ingredient_id"`
	IngredientCode *string `json:"ingredient_code,omitempty"`
	IngredientName *string `json:"ingredient_name,omitempty"`
	Quantity       float64 `json:"quantity"`
	UnitID         *int    `json:"unit_id"`
	UnitCode       *string `json:"unit_code,omitempty"`
	UnitName       *string `json:"unit_name,omitempty"`
	WastagePercent float64 `json:"wastage_percent"`
	IsMandatory    bool    `json:"is_mandatory"`
	Notes          *string `json:"notes"`
	LineNumber     int     `json:"line_number"`
}

type RecipeDetail struct {
	ProductID     int          `json:"product_id"`
	ProductCode   string       `json:"product_code"`
	ProductName   string       `json:"product_name"`
	RecipeVersion int          `json:"recipe_version"`
	IsRecipe      bool         `json:"is_recipe"`
	Items         []RecipeItem `json:"items"`
}

type RecipeItemInput struct {
	IngredientID   int     `json:"ingredient_id" validate:"required,gt=0"`
	Quantity       float64 `json:"quantity" validate:"required,gt=0"`
	UnitID         *int    `json:"unit_id" validate:"omitempty,gt=0"`
	WastagePercent float64 `json:"wastage_percent" validate:"omitempty,gte=0"`
	IsMandatory    bool    `json:"is_mandatory"`
	Notes          *string `json:"notes"`
	LineNumber     int     `json:"line_number" validate:"omitempty,gt=0"`
}

type SaveRecipeRequest struct {
	Reason *string           `json:"reason" validate:"omitempty,max=500"`
	Items  []RecipeItemInput `json:"items" validate:"required,dive"`
}

type RecipeHistory struct {
	ID                int64           `json:"id"`
	ProductID         int             `json:"product_id"`
	RecipeVersion     int             `json:"recipe_version"`
	Action            string          `json:"action"`
	ChangedByUserID   *uuid.UUID      `json:"changed_by_user_id"`
	ChangedByUserName *string         `json:"changed_by_user_name,omitempty"`
	Reason            *string         `json:"reason"`
	OldItems          json.RawMessage `json:"old_items"`
	NewItems          json.RawMessage `json:"new_items"`
	CreatedAt         string          `json:"created_at"`
}

type recipeRepository struct {
	db *pgxpool.Pool
}

func newRecipeRepository(db *pgxpool.Pool) *recipeRepository {
	return &recipeRepository{db: db}
}

const recipeSelectColumns = `r."id"::text, r."product_id", r."ingredient_id", i."code", i."name", r."quantity", r."unit_id", u."code", u."name", r."wastage_percent", r."is_mandatory", r."notes", r."line_number"`

func (r *recipeRepository) listItems(ctx context.Context, exec DBTX, productID int) ([]RecipeItem, error) {
	rows, err := exec.Query(ctx, fmt.Sprintf(`
		SELECT %s
		FROM master.product_recipe_items r
		JOIN master.ingredients i ON i.id = r.ingredient_id
		LEFT JOIN master.units u ON u.id = r.unit_id
		WHERE r.product_id = $1
		ORDER BY r.line_number, r.id`, recipeSelectColumns), productID)
	if err != nil {
		return nil, fmt.Errorf("list recipe items: %w", err)
	}
	defer rows.Close()

	items := make([]RecipeItem, 0)
	for rows.Next() {
		var item RecipeItem
		if err := rows.Scan(
			&item.ID, &item.ProductID, &item.IngredientID, &item.IngredientCode, &item.IngredientName,
			&item.Quantity, &item.UnitID, &item.UnitCode, &item.UnitName,
			&item.WastagePercent, &item.IsMandatory, &item.Notes, &item.LineNumber,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *recipeRepository) Get(ctx context.Context, productID int) (*RecipeDetail, error) {
	var detail RecipeDetail
	err := r.db.QueryRow(ctx, `SELECT id, sku, name, recipe_version, is_recipe FROM master.products WHERE id = $1`, productID).
		Scan(&detail.ProductID, &detail.ProductCode, &detail.ProductName, &detail.RecipeVersion, &detail.IsRecipe)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get product recipe: %w", err)
	}
	items, err := r.listItems(ctx, r.db, productID)
	if err != nil {
		return nil, err
	}
	detail.Items = items
	return &detail, nil
}

func (r *recipeRepository) Save(ctx context.Context, productID int, req SaveRecipeRequest, actorID *uuid.UUID) (*RecipeDetail, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin recipe tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var productName string
	err = tx.QueryRow(ctx, `SELECT name FROM master.products WHERE id = $1 FOR UPDATE`, productID).Scan(&productName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock product for recipe: %w", err)
	}

	oldItems, err := r.listItems(ctx, tx, productID)
	if err != nil {
		return nil, err
	}
	oldJSON, err := json.Marshal(oldItems)
	if err != nil {
		return nil, err
	}

	seen := make(map[int]struct{}, len(req.Items))
	for i := range req.Items {
		if req.Items[i].Quantity <= 0 {
			return nil, fmt.Errorf("kuantitas bahan harus lebih dari 0")
		}
		if _, exists := seen[req.Items[i].IngredientID]; exists {
			return nil, fmt.Errorf("bahan %d tercantum lebih dari satu kali", req.Items[i].IngredientID)
		}
		seen[req.Items[i].IngredientID] = struct{}{}
		if err := uomconv.ValidateUnit(ctx, tx, "INGREDIENT", req.Items[i].IngredientID, req.Items[i].UnitID); err != nil {
			return nil, fmt.Errorf("satuan bahan %d belum memiliki rasio konversi: %w", req.Items[i].IngredientID, err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM master.product_recipe_items WHERE product_id = $1`, productID); err != nil {
		return nil, fmt.Errorf("reset recipe items: %w", err)
	}

	for idx, item := range req.Items {
		line := item.LineNumber
		if line <= 0 {
			line = idx + 1
		}
		notes := item.Notes
		if notes != nil {
			trimmed := strings.TrimSpace(*notes)
			if trimmed == "" {
				notes = nil
			} else {
				notes = &trimmed
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO master.product_recipe_items
				(product_id, ingredient_id, quantity, unit_id, wastage_percent, is_mandatory, notes, line_number)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			productID, item.IngredientID, item.Quantity, item.UnitID, item.WastagePercent, item.IsMandatory, notes, line,
		); err != nil {
			if isUniqueViolation(err) {
				return nil, ErrDuplicate
			}
			return nil, fmt.Errorf("insert recipe item: %w", err)
		}
	}

	var newVersion int
	if err := tx.QueryRow(ctx, `
		UPDATE master.products
		   SET is_recipe = true,
		       recipe_version = recipe_version + 1,
		       updated_at = CURRENT_TIMESTAMP
		 WHERE id = $1
		 RETURNING recipe_version`, productID).Scan(&newVersion); err != nil {
		return nil, fmt.Errorf("increment recipe version: %w", err)
	}

	newItems, err := r.listItems(ctx, tx, productID)
	if err != nil {
		return nil, err
	}
	newJSON, err := json.Marshal(newItems)
	if err != nil {
		return nil, err
	}

	action := "UPDATED"
	if len(oldItems) == 0 {
		action = "CREATED"
	}
	var reason *string
	if req.Reason != nil {
		trimmed := strings.TrimSpace(*req.Reason)
		if trimmed != "" {
			reason = &trimmed
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO logs.product_recipe_histories
			(product_id, recipe_version, action, changed_by_user_id, reason, old_items, new_items)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb)`,
		productID, newVersion, action, actorID, reason, string(oldJSON), string(newJSON),
	); err != nil {
		return nil, fmt.Errorf("write recipe history: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit recipe tx: %w", err)
	}
	return r.Get(ctx, productID)
}

func (r *recipeRepository) History(ctx context.Context, productID int) ([]RecipeHistory, error) {
	rows, err := r.db.Query(ctx, `
		SELECT h.id, h.product_id, h.recipe_version, h.action, h.changed_by_user_id, u.full_name,
		       h.reason, COALESCE(h.old_items, '[]'::jsonb)::text, COALESCE(h.new_items, '[]'::jsonb)::text,
		       to_char(h.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM logs.product_recipe_histories h
		LEFT JOIN iam.users u ON u.id = h.changed_by_user_id
		WHERE h.product_id = $1
		ORDER BY h.id DESC
		LIMIT 100`, productID)
	if err != nil {
		return nil, fmt.Errorf("list recipe history: %w", err)
	}
	defer rows.Close()

	items := make([]RecipeHistory, 0)
	for rows.Next() {
		var h RecipeHistory
		var oldRaw, newRaw string
		if err := rows.Scan(&h.ID, &h.ProductID, &h.RecipeVersion, &h.Action, &h.ChangedByUserID, &h.ChangedByUserName, &h.Reason, &oldRaw, &newRaw, &h.CreatedAt); err != nil {
			return nil, err
		}
		h.OldItems = json.RawMessage(oldRaw)
		h.NewItems = json.RawMessage(newRaw)
		items = append(items, h)
	}
	return items, rows.Err()
}
