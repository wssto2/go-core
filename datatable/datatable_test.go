package datatable_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wssto2/go-core/datatable"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// testDB returns an in-memory SQLite DB seeded with sample rows.
func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Article{}))
	articles := []Article{
		{ID: 1, Title: "Alpha post", Status: 1},
		{ID: 2, Title: "Beta post", Status: 0},
		{ID: 3, Title: "Gamma article", Status: 1},
		{ID: 4, Title: "Delta article", Status: 0},
		{ID: 5, Title: "Epsilon entry", Status: 1},
	}
	require.NoError(t, db.Create(&articles).Error)
	return db
}

type Article struct {
	ID     int    `gorm:"primaryKey"`
	Title  string `gorm:"column:title"`
	Status int    `gorm:"column:status"`
}

// --- QueryParams helpers ---

func TestQueryParams_GetPage_Defaults(t *testing.T) {
	p := datatable.QueryParams{Page: 0}
	assert.Equal(t, 1, p.GetPage())
}

func TestQueryParams_GetPerPage_Defaults(t *testing.T) {
	p := datatable.QueryParams{PerPage: 0}
	assert.Equal(t, 10, p.GetPerPage())

	p2 := datatable.QueryParams{PerPage: 999}
	assert.Equal(t, 10, p2.GetPerPage())
}

func TestQueryParams_GetPerPage_Valid(t *testing.T) {
	p := datatable.QueryParams{PerPage: 25}
	assert.Equal(t, 25, p.GetPerPage())
}

func TestDefaultParams(t *testing.T) {
	p := datatable.DefaultParams()
	assert.Equal(t, 1, p.GetPage())
	assert.Equal(t, 10, p.GetPerPage())
	assert.Equal(t, "id", p.OrderCol)
	assert.Equal(t, "asc", p.OrderDir)
	assert.NotNil(t, p.Filters)
}

// --- Datatable.Get(context.Background()) ---

func TestGet_ReturnsPaginatedResults(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{Page: 1, PerPage: 2, OrderCol: "id", OrderDir: "asc", Filters: map[string]string{}}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(5), result.Total)
	assert.Len(t, result.Data, 2)
	assert.Equal(t, 3, result.LastPage)
	assert.Equal(t, 1, result.From)
	assert.Equal(t, 2, result.To)
}

func TestGet_Page2(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{Page: 2, PerPage: 2, OrderCol: "id", OrderDir: "asc", Filters: map[string]string{}}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Len(t, result.Data, 2)
	assert.Equal(t, 3, result.From)
	assert.Equal(t, 4, result.To)
}

func TestGet_OrderDesc(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{Page: 1, PerPage: 5, OrderCol: "id", OrderDir: "desc", Filters: map[string]string{}}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	require.Len(t, result.Data, 5)
	assert.Equal(t, 5, result.Data[0].ID)
	assert.Equal(t, 1, result.Data[4].ID)
}

func TestGet_OrderColNotInWhitelistFallsBackToID(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 5,
		OrderCol: "../../malicious", OrderDir: "desc",
		Filters: map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"})

	// Should not error — falls back to id column
	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Len(t, result.Data, 5)
}

func TestGet_WithColumnAliases_TranslatesOrderColumn(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page:     1,
		PerPage:  5,
		OrderCol: "headline",
		OrderDir: "asc",
		Filters:  map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithColumnAliases(map[string]string{"headline": "title"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	require.Len(t, result.Data, 5)
	assert.Equal(t, "Alpha post", result.Data[0].Title)
	assert.Equal(t, "Beta post", result.Data[1].Title)
	assert.Equal(t, "Delta article", result.Data[2].Title)
}

func TestGet_WithColumnAliases_InvalidTargetFallsBackToID(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page:     1,
		PerPage:  5,
		OrderCol: "headline",
		OrderDir: "desc",
		Filters:  map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithColumnAliases(map[string]string{"headline": "missing_column"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	require.Len(t, result.Data, 5)
	assert.Equal(t, 5, result.Data[0].ID)
	assert.Equal(t, 1, result.Data[4].ID)
}

func TestGet_SearchFiltersResults(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10,
		Search: "article", OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithSearchableFields([]string{"title"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(2), result.Total)
	for _, a := range result.Data {
		assert.Contains(t, a.Title, "article")
	}
}

func TestGet_WithStatusFilter_ViaWithFilter(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{"status": "active"},
	}

	// WithStatusFilter is deprecated. Use WithFilter with explicit logic instead.
	activeFilter := datatable.NewFilter("status", func(q *gorm.DB, val, tbl string) *gorm.DB {
		switch val {
		case "active":
			return q.Where(tbl+".status = ?", 1)
		case "inactive":
			return q.Where(tbl+".status = ?", 0)
		}
		return q
	})

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithFilter(activeFilter)

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(3), result.Total)
	for _, a := range result.Data {
		assert.Equal(t, 1, a.Status)
	}
}

func TestGet_WithCustomFilter(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{"title_prefix": "Alpha"},
	}

	f := datatable.NewFilter("title_prefix", func(q *gorm.DB, val, tbl string) *gorm.DB {
		return q.Where(tbl+".title LIKE ?", val+"%")
	})

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithFilter(f)

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), result.Total)
	assert.Equal(t, "Alpha post", result.Data[0].Title)
}

func TestGet_WithView(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc",
		View:    "active_only",
		Filters: map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithView("active_only", func(q *gorm.DB, tbl string) *gorm.DB {
			return q.Where(tbl+".status = ?", 1)
		})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(3), result.Total)
}

func TestGet_ErrorWhenColumnsNotSet(t *testing.T) {
	db := testDB(t)
	params := datatable.DefaultParams()

	dt := datatable.New[Article](db, params)
	_, err := dt.Get(context.Background())
	assert.Error(t, err)
}

func TestGet_EmptyResultIsEmpty(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc",
		Search:  "nonexistent_xyz_123",
		Filters: map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithSearchableFields([]string{"title"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.True(t, result.IsEmpty())
	assert.Equal(t, int64(0), result.Total)
	assert.Equal(t, 0, result.From)
	assert.Equal(t, 0, result.To)
}

// A page past the end is empty, but last_page still describes the result set.
func TestGet_PagePastEndKeepsLastPage(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{Page: 25, PerPage: 2, OrderCol: "id", OrderDir: "asc", Filters: map[string]string{}}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	assert.Empty(t, result.Data)
	assert.Equal(t, int64(5), result.Total)
	assert.Equal(t, 3, result.LastPage)
	assert.Equal(t, 0, result.From)
	assert.Equal(t, 0, result.To)
}

// TestGet_WithMapper_Deprecated verifies that the deprecated WithMapper no-op
// compiles and does not panic. Callers should transform rows in the handler.
func TestGet_WithMapper_Deprecated(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc", Filters: map[string]string{}}

	result, err := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithMapper(func(a *Article) Article { return *a }). // no-op
		Get(context.Background())

	require.NoError(t, err)
	assert.Len(t, result.Data, 5)
}

// articleWithAuthor is used by the WithAuthors tests.
type articleWithAuthor struct {
	ID        int `gorm:"primaryKey"`
	CreatedBy int `gorm:"column:created_by"`
	UpdatedBy int `gorm:"column:updated_by"`
}

type articleAuthor struct {
	ID   int    `gorm:"primaryKey"`
	Name string `gorm:"column:name"`
}

func authorTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&articleWithAuthor{}, &articleAuthor{}))

	require.NoError(t, db.Create(&[]articleAuthor{
		{ID: 1, Name: "Alice"},
		{ID: 2, Name: "Bob"},
	}).Error)
	require.NoError(t, db.Create(&[]articleWithAuthor{
		{ID: 1, CreatedBy: 1, UpdatedBy: 2},
		{ID: 2, CreatedBy: 2, UpdatedBy: 2},
	}).Error)
	return db
}

func TestGet_WithAuthors_PopulatesMetaAuthors(t *testing.T) {
	db := authorTestDB(t)
	params := datatable.QueryParams{Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc", Filters: map[string]string{}}

	result, err := datatable.New[articleWithAuthor](db, params).
		WithColumns([]string{"id", "created_by", "updated_by"}).
		WithAuthors(
			func(row articleWithAuthor) []int {
				return []int{row.CreatedBy, row.UpdatedBy}
			},
			func(db *gorm.DB, ids []int) (any, error) {
				var users []articleAuthor
				return users, db.Where("id IN ?", ids).Find(&users).Error
			},
		).
		Get(context.Background())

	require.NoError(t, err)
	require.NotNil(t, result.Meta)
	authors, ok := result.Meta["authors"]
	require.True(t, ok, "meta should contain 'authors' key")

	authorSlice, ok := authors.([]articleAuthor)
	require.True(t, ok)
	assert.Len(t, authorSlice, 2, "should have fetched Alice and Bob (deduplicated)")
}

func TestGet_WithAuthors_EmptyRows_NoMetaKey(t *testing.T) {
	db := authorTestDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc",
		Search: "nonexistent", Filters: map[string]string{},
	}

	result, err := datatable.New[articleWithAuthor](db, params).
		WithColumns([]string{"id", "created_by", "updated_by"}).
		WithSearchableFields([]string{"id"}).
		WithAuthors(
			func(row articleWithAuthor) []int { return []int{row.CreatedBy} },
			func(db *gorm.DB, ids []int) (any, error) {
				var users []articleAuthor
				return users, db.Where("id IN ?", ids).Find(&users).Error
			},
		).
		Get(context.Background())

	require.NoError(t, err)
	assert.True(t, result.IsEmpty())
	// When no rows are fetched, authors batch query must not run — Meta stays nil.
	assert.Nil(t, result.Meta)
}

func TestGet_WithAuthors_ZeroIDsIgnored(t *testing.T) {
	db := authorTestDB(t)
	params := datatable.QueryParams{Page: 1, PerPage: 10, OrderCol: "id", OrderDir: "asc", Filters: map[string]string{}}

	// UpdatedBy is 0 for this row — should be ignored.
	require.NoError(t, db.Create(&articleWithAuthor{ID: 99, CreatedBy: 1, UpdatedBy: 0}).Error)

	result, err := datatable.New[articleWithAuthor](db, params).
		WithColumns([]string{"id", "created_by", "updated_by"}).
		WithScope(func(q *gorm.DB, tbl string) *gorm.DB {
			return q.Where(tbl+".id = ?", 99)
		}).
		WithAuthors(
			func(row articleWithAuthor) []int {
				return []int{row.CreatedBy, row.UpdatedBy}
			},
			func(db *gorm.DB, ids []int) (any, error) {
				var users []articleAuthor
				return users, db.Where("id IN ?", ids).Find(&users).Error
			},
		).
		Get(context.Background())

	require.NoError(t, err)
	authors := result.Meta["authors"].([]articleAuthor)
	assert.Len(t, authors, 1, "only CreatedBy=1 (Alice) should be fetched; zero UpdatedBy ignored")
}

// --- dialect-aware search (concat: / concatws:) ---

type product struct {
	ID        int    `gorm:"primaryKey"`
	FirstName string `gorm:"column:first_name"`
	LastName  string `gorm:"column:last_name"`
	Code      string `gorm:"column:code"`
	Year      string `gorm:"column:year"`
}

func searchDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&product{}))
	require.NoError(t, db.Create(&[]product{
		{ID: 1, FirstName: "John", LastName: "Smith", Code: "INV", Year: "2024"},
		{ID: 2, FirstName: "Jane", LastName: "Doe", Code: "ORD", Year: "2023"},
		{ID: 3, FirstName: "Bob", LastName: "Builder", Code: "INV", Year: "2023"},
	}).Error)
	return db
}

func TestGet_ConcatSearch_MultiColumn(t *testing.T) {
	db := searchDB(t)
	params := datatable.QueryParams{
		Page:     1,
		PerPage:  10,
		Search:   "John Smith",
		OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{},
	}

	result, err := datatable.New[product](db, params).
		WithColumns([]string{"id", "first_name", "last_name", "code", "year"}).
		WithSearchableFields([]string{"concat:first_name,last_name"}).
		Get(context.Background())

	require.NoError(t, err)
	assert.Equal(t, int64(1), result.Total)
	assert.Equal(t, "John", result.Data[0].FirstName)
}

func TestGet_ConcatWSSearch(t *testing.T) {
	db := searchDB(t)
	params := datatable.QueryParams{
		Page:     1,
		PerPage:  10,
		Search:   "INV/2024",
		OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{},
	}

	result, err := datatable.New[product](db, params).
		WithColumns([]string{"id", "first_name", "last_name", "code", "year"}).
		WithSearchableFields([]string{"concatws:/,code,year"}).
		Get(context.Background())

	require.NoError(t, err)
	assert.Equal(t, int64(1), result.Total)
	assert.Equal(t, "INV", result.Data[0].Code)
	assert.Equal(t, "2024", result.Data[0].Year)
}

func TestGet_ConcatWSSearch_MultipleMatches(t *testing.T) {
	db := searchDB(t)
	params := datatable.QueryParams{
		Page:     1,
		PerPage:  10,
		Search:   "INV",
		OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{},
	}

	result, err := datatable.New[product](db, params).
		WithColumns([]string{"id", "first_name", "last_name", "code", "year"}).
		WithSearchableFields([]string{"concatws:/,code,year"}).
		Get(context.Background())

	require.NoError(t, err)
	assert.Equal(t, int64(2), result.Total) // INV/2024 and INV/2023
}

func TestGet_SearchConditionIsORedWithTheFields(t *testing.T) {
	db := testDB(t)
	params := datatable.QueryParams{
		Page: 1, PerPage: 10,
		Search: "zzz-no-title", OrderCol: "id", OrderDir: "asc",
		Filters: map[string]string{},
	}

	dt := datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithSearchableFields([]string{"title"}).
		WithSearchCondition(func(word string) (string, []any) {
			if word != "zzz-no-title" {
				return "", nil
			}

			return "articles.id = ?", []any{1}
		})

	result, err := dt.Get(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	assert.Equal(t, 1, int(result.Data[0].ID))

	params.Search = "article"
	result, err = datatable.New[Article](db, params).
		WithColumns([]string{"id", "title", "status"}).
		WithSearchableFields([]string{"title"}).
		WithSearchCondition(func(string) (string, []any) { return "", nil }).
		Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(2), result.Total, "a skipped condition leaves the fields' search as it was")
}
