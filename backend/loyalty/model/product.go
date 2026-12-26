package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"

	"github.com/jackc/pgx/v5"
)

var ErrBarcodeTaken = errors.New("barcode belongs to another product")

type Category struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
}

type PackSize struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	QuantityOrGrams int64  `json:"quantity_or_grams"`
}

type Barcode struct {
	GTIN     string  `json:"gtin"`
	PackName *string `json:"pack_name"`
}

type Product struct {
	ID            int64            `json:"id"`
	SKU           string           `json:"sku"`
	Name          string           `json:"name"`
	CategoryID    int64            `json:"category_id"`
	Category      string           `json:"category"`
	UnitType      pricing.UnitType `json:"unit_type"`
	UnitPriceKobo int64            `json:"unit_price_kobo"`
	PLU           *string          `json:"plu"`
	IsActive      bool             `json:"is_active"`
	UpdatedAt     time.Time        `json:"updated_at"`
	Barcodes      []Barcode        `json:"barcodes"`
	PackSizes     []PackSize       `json:"pack_sizes"`
	// Promotions are current and upcoming sale prices, so a till can apply them offline at the right time.
	Promotions []Promotion `json:"promotions"`
}

const productColumns = `p.id, p.sku, p.name, p.category_id, c.name, p.unit_type, p.unit_price_kobo, p.plu, p.is_active, p.updated_at`
const productFrom = ` FROM products p JOIN categories c ON c.id = p.category_id `

func scanProduct(row pgx.Row, p *Product) error {
	return row.Scan(&p.ID, &p.SKU, &p.Name, &p.CategoryID, &p.Category, &p.UnitType, &p.UnitPriceKobo, &p.PLU, &p.IsActive, &p.UpdatedAt)
}

// GetProductsBySKUs includes inactive products: a till may sell an item offline after it was delisted.
func (p *Product) GetProductsBySKUs(ctx context.Context, db db.DBTX, skus []string) (map[string]Product, error) {
	rows, err := db.Query(ctx, "SELECT "+productColumns+productFrom+"WHERE p.sku = ANY($1)", skus)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make(map[string]Product)
	for rows.Next() {
		var product Product
		if err := scanProduct(rows, &product); err != nil {
			return nil, err
		}
		products[product.SKU] = product
	}
	return products, rows.Err()
}

func (p *Product) GetProductBySKU(ctx context.Context, db db.DBTX) error {
	if err := scanProduct(db.QueryRow(ctx, "SELECT "+productColumns+productFrom+"WHERE p.sku = $1", p.SKU), p); err != nil {
		return err
	}
	return p.loadChildren(ctx, db)
}

func (p *Product) GetProductByBarcode(ctx context.Context, db db.DBTX, gtin string) (*PackSize, error) {
	var packID *int64
	err := db.QueryRow(ctx, "SELECT p.sku, b.pack_size_id FROM product_barcodes b JOIN products p ON p.id = b.product_id WHERE b.gtin = $1", gtin).Scan(&p.SKU, &packID)
	if err != nil {
		return nil, err
	}
	if err := p.GetProductBySKU(ctx, db); err != nil {
		return nil, err
	}
	if packID == nil {
		return nil, nil
	}
	for _, pack := range p.PackSizes {
		if pack.ID == *packID {
			return &pack, nil
		}
	}
	return nil, nil
}

func (p *Product) GetProductByPLU(ctx context.Context, db db.DBTX, plu string) error {
	if err := db.QueryRow(ctx, "SELECT sku FROM products WHERE plu = $1", plu).Scan(&p.SKU); err != nil {
		return err
	}
	return p.GetProductBySKU(ctx, db)
}

// GetProductsUpdatedSince pages through products by (updated_at, id), delisted ones included.
func (p *Product) GetProductsUpdatedSince(ctx context.Context, db db.DBTX, since time.Time, afterID int64, limit int) ([]Product, error) {
	rows, err := db.Query(ctx, "SELECT "+productColumns+productFrom+`
		WHERE (p.updated_at, p.id) > ($1, $2)
		ORDER BY p.updated_at, p.id
		LIMIT $3`, since, afterID, limit)
	if err != nil {
		return nil, err
	}
	products := []Product{}
	for rows.Next() {
		var product Product
		if err := scanProduct(rows, &product); err != nil {
			rows.Close()
			return nil, err
		}
		products = append(products, product)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range products {
		if err := products[i].loadChildren(ctx, db); err != nil {
			return nil, err
		}
	}
	return products, nil
}

func (p *Product) loadChildren(ctx context.Context, db db.DBTX) error {
	promos, err := loadPromotions(ctx, db, p.ID)
	if err != nil {
		return err
	}
	p.Promotions = promos
	p.PackSizes = []PackSize{}
	rows, err := db.Query(ctx, "SELECT id, name, quantity_or_grams FROM pack_sizes WHERE product_id = $1 ORDER BY quantity_or_grams, name", p.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pack PackSize
		if err := rows.Scan(&pack.ID, &pack.Name, &pack.QuantityOrGrams); err != nil {
			rows.Close()
			return err
		}
		p.PackSizes = append(p.PackSizes, pack)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	p.Barcodes = []Barcode{}
	rows, err = db.Query(ctx, `
		SELECT b.gtin, ps.name
		FROM product_barcodes b
		LEFT JOIN pack_sizes ps ON ps.id = b.pack_size_id
		WHERE b.product_id = $1
		ORDER BY b.gtin`, p.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b Barcode
		if err := rows.Scan(&b.GTIN, &b.PackName); err != nil {
			return err
		}
		p.Barcodes = append(p.Barcodes, b)
	}
	return rows.Err()
}

func (p *Product) CreateProduct(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, `
		INSERT INTO products (sku, name, category_id, unit_type, unit_price_kobo, plu, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		p.SKU, p.Name, p.CategoryID, p.UnitType, p.UnitPriceKobo, p.PLU, p.IsActive,
	).Scan(&p.ID)
}

func (p *Product) UpdateProduct(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, `
		UPDATE products
		SET name = $2, category_id = $3, unit_price_kobo = $4, plu = $5, is_active = $6, updated_at = now()
		WHERE id = $1`,
		p.ID, p.Name, p.CategoryID, p.UnitPriceKobo, p.PLU, p.IsActive,
	)
	return err
}

// ReplacePackSizes makes the product's pack sizes exactly the given set, keyed by name.
func (p *Product) ReplacePackSizes(ctx context.Context, db db.DBTX, packs []PackSize) error {
	names := make([]string, len(packs))
	for i, pack := range packs {
		names[i] = pack.Name
		_, err := db.Exec(ctx, `
			INSERT INTO pack_sizes (product_id, name, quantity_or_grams) VALUES ($1, $2, $3)
			ON CONFLICT (product_id, name) DO UPDATE SET quantity_or_grams = EXCLUDED.quantity_or_grams`,
			p.ID, pack.Name, pack.QuantityOrGrams)
		if err != nil {
			return err
		}
	}
	_, err := db.Exec(ctx, "DELETE FROM pack_sizes WHERE product_id = $1 AND NOT (name = ANY($2))", p.ID, names)
	return err
}

// ReplaceBarcodes makes the product's barcodes exactly the given set. Barcodes are already normalised.
func (p *Product) ReplaceBarcodes(ctx context.Context, db db.DBTX, barcodes []Barcode) error {
	gtins := make([]string, len(barcodes))
	for i, b := range barcodes {
		gtins[i] = b.GTIN
		tag, err := db.Exec(ctx, `
			INSERT INTO product_barcodes (gtin, product_id, pack_size_id)
			VALUES ($1, $2, (SELECT id FROM pack_sizes WHERE product_id = $2 AND name = $3))
			ON CONFLICT (gtin) DO UPDATE SET pack_size_id = EXCLUDED.pack_size_id
			WHERE product_barcodes.product_id = EXCLUDED.product_id`,
			b.GTIN, p.ID, b.PackName)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBarcodeTaken
		}
	}
	_, err := db.Exec(ctx, "DELETE FROM product_barcodes WHERE product_id = $1 AND NOT (gtin = ANY($2))", p.ID, gtins)
	return err
}

// CataloguePricesAt returns each product's catalogue price at the given time, with any sale price then running applied.
func CataloguePricesAt(ctx context.Context, db db.DBTX, productIDs []int64, at time.Time) (map[int64]int64, error) {
	rows, err := db.Query(ctx, `
		SELECT      pp.product_id,
		            CASE WHEN pr.id IS NULL THEN pp.unit_price_kobo ELSE `+fmt.Sprintf(promoPriceSQL, "pp.unit_price_kobo")+` END
		FROM        product_prices pp
		LEFT JOIN   LATERAL (
		                SELECT      id, kind, value
		                FROM        product_promotions
		                WHERE       product_id  = pp.product_id
		                    AND     starts_at   <= $2
		                    AND     ends_at     > $2
		                    AND     (cancelled_at IS NULL OR cancelled_at > $2)
		                ORDER BY    id DESC
		                LIMIT       1
		            ) pr
		    ON      TRUE
		WHERE       pp.product_id   = ANY($1)
		    AND     pp.starts_at    <= $2
		    AND     (pp.ends_at IS NULL OR pp.ends_at > $2)`,
		productIDs,
		at,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	prices := make(map[int64]int64)
	for rows.Next() {
		var id, price int64
		if err := rows.Scan(&id, &price); err != nil {
			return nil, err
		}
		prices[id] = price
	}
	return prices, rows.Err()
}

func (c *Category) GetCategories(ctx context.Context, db db.DBTX) ([]Category, error) {
	rows, err := db.Query(ctx, "SELECT id, name, parent_id FROM categories ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := []Category{}
	for rows.Next() {
		var cat Category
		if err := rows.Scan(&cat.ID, &cat.Name, &cat.ParentID); err != nil {
			return nil, err
		}
		categories = append(categories, cat)
	}
	return categories, rows.Err()
}

func (c *Category) CreateCategory(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, "INSERT INTO categories (name, parent_id) VALUES ($1, $2) RETURNING id", c.Name, c.ParentID).Scan(&c.ID)
}

// FindOrCreateCategory returns the category with this name, creating it if needed.
func (c *Category) FindOrCreateCategory(ctx context.Context, db db.DBTX) error {
	err := db.QueryRow(ctx, "INSERT INTO categories (name) VALUES ($1) ON CONFLICT (name) DO NOTHING RETURNING id", c.Name).Scan(&c.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.QueryRow(ctx, "SELECT id FROM categories WHERE name = $1", c.Name).Scan(&c.ID)
	}
	return err
}
