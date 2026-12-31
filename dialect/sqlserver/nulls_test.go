package sqlserver

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant/schema"
)

// A unique key takes one row with no value on SQL Server, so a plan that makes
// one on a nullable column says so, and how to allow more (#847).
func TestNullWarning(t *testing.T) {
	d := Dialect.(schema.Provider).Migrations()

	table := func(change func(*schema.Table)) *schema.Schema {
		users := &schema.Table{
			Name: "users",
			Columns: []*schema.Column{
				{Name: "id", Type: "bigint"},
				{Name: "name", Type: "nvarchar(100)"},
				{Name: "phone", Type: "nvarchar(100)", Nullable: true},
				{Name: "fax", Type: "nvarchar(100)", Nullable: true},
			},
		}

		if change != nil {
			change(users)
		}

		return &schema.Schema{Format: schema.Format, Tables: []*schema.Table{users}}
	}

	constraint := func(columns ...string) *schema.Schema {
		return table(func(t *schema.Table) {
			t.Uniques = []*schema.Key{{Name: "users_key", Columns: columns}}
		})
	}

	index := func(unique bool, where string) *schema.Schema {
		return table(func(t *schema.Table) {
			t.Indexes = []*schema.Index{{
				Name:   "users_idx",
				Parts:  []schema.IndexPart{{Column: "phone"}},
				Unique: unique,
				Where:  where,
			}}
		})
	}

	const phone = `with no phone can break it. To allow them, use b.Index(...).Unique().Where("phone IS NOT NULL")`

	for name, c := range map[string]struct {
		to   *schema.Schema
		want string
	}{
		"a constraint": {constraint("phone"), phone},
		"a constraint on two columns": {
			constraint("name", "phone", "fax"),
			`with no phone or fax can break it. To allow them, use b.Index(...).Unique().Where("phone IS NOT NULL AND fax IS NOT NULL")`,
		},
		"a constraint on a required column": {constraint("name"), ""},
		"an index":                          {index(true, ""), phone},
		"an index that is not unique":       {index(false, ""), ""},
		"an index without the NULLs":        {index(true, "phone IS NOT NULL"), ""},
		"an index without them, quoted":     {index(true, "name <> '' AND [phone] is not null"), ""},
		"an index with another filter": {
			index(true, "cellphone IS NOT NULL"),
			`Where("cellphone IS NOT NULL AND phone IS NOT NULL")`,
		},
	} {
		for from, s := range map[string]*schema.Schema{
			"a table that is there": table(nil),
			"a new table":           {Format: schema.Format},
		} {
			t.Run(name+" on "+from, func(t *testing.T) {
				plan, err := schema.Diff(s, c.to)
				require.NoError(t, err)

				var warnings []string

				for _, change := range plan.Changes {
					warnings = append(warnings, d.Warning(change))
				}

				got := strings.Join(warnings, "\n")

				if c.want == "" {
					require.NotContains(t, got, "NULL as a value")

					return
				}

				require.Contains(t, got, c.want)
			})
		}
	}
}
