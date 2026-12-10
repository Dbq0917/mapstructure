package mapstructure

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type taskValidationRow struct {
	ID   int    `mapstructure:"id,required"`
	Name string `mapstructure:"name,required"`
	Code string `mapstructure:"code,required"`
}

type taskValidationForm struct {
	Rows []taskValidationRow `mapstructure:"rows"`
}

func taskValidationAggregate(t *testing.T, err error) *Error {
	t.Helper()
	if err == nil {
		t.Fatal("expected a decoding error")
	}

	var aggregate *Error
	if !errors.As(err, &aggregate) {
		t.Fatalf("expected *mapstructure.Error, got %T: %v", err, err)
	}
	return aggregate
}

func taskValidationInput(rows []interface{}) map[string]interface{} {
	return map[string]interface{}{"rows": rows}
}

func TestTaskValidationCollectsAllRowsAndFields(t *testing.T) {
	t.Parallel()

	input := taskValidationInput([]interface{}{
		map[string]interface{}{"id": "bad0", "name": 123},
		map[string]interface{}{"id": 2, "name": "ok", "code": 456},
		map[string]interface{}{"id": "bad2", "name": 789, "code": ""},
		map[string]interface{}{"id": 4, "name": "ok", "code": "x"},
	})

	var form taskValidationForm
	err := Decode(input, &form)
	aggregate := taskValidationAggregate(t, err)

	want := []string{
		"'rows[0].id' expected type 'int', got unconvertible type 'string', value: 'bad0'",
		"'rows[0].name' expected type 'string', got unconvertible type 'int', value: '123'",
		"'rows[0].code' is required",
		"'rows[1].code' expected type 'string', got unconvertible type 'int', value: '456'",
		"'rows[2].id' expected type 'int', got unconvertible type 'string', value: 'bad2'",
		"'rows[2].name' expected type 'string', got unconvertible type 'int', value: '789'",
		"'rows[2].code' is required",
	}

	if len(aggregate.Errors) != len(want) {
		t.Fatalf("expected %d ordered errors, got %d: %#v", len(want), len(aggregate.Errors), aggregate.Errors)
	}
	for i := range want {
		if aggregate.Errors[i] != want[i] {
			t.Errorf("error %d mismatch:\nwant: %s\ngot:  %s", i, want[i], aggregate.Errors[i])
		}
	}

	rendered := err.Error()
	for _, location := range []string{
		"rows[0].id", "rows[0].name", "rows[0].code",
		"rows[1].code",
		"rows[2].id", "rows[2].name", "rows[2].code",
	} {
		if !strings.Contains(rendered, location) {
			t.Errorf("rendered error does not identify %s:\n%s", location, rendered)
		}
	}
	if bullets := strings.Count(rendered, "\n* "); bullets != len(want) {
		t.Errorf("expected %d rendered bullets, got %d:\n%s", len(want), bullets, rendered)
	}

	if form.Rows[1].ID != 2 || form.Rows[1].Name != "ok" {
		t.Errorf("valid fields in row 1 were not decoded: %#v", form.Rows[1])
	}
	if form.Rows[3].ID != 4 || form.Rows[3].Name != "ok" || form.Rows[3].Code != "x" {
		t.Errorf("valid row 3 was not decoded completely: %#v", form.Rows[3])
	}
}

func TestTaskValidationReportsEveryMissingRequiredColumn(t *testing.T) {
	t.Parallel()

	type row struct {
		ID   int    `mapstructure:"id,required"`
		Name string `mapstructure:"name,required"`
		Code string `mapstructure:"code,required"`
	}
	type form struct {
		Rows []row `mapstructure:"rows"`
	}

	input := taskValidationInput([]interface{}{
		map[string]interface{}{"id": 1},
		map[string]interface{}{"name": "Ada", "code": "C-1"},
		map[string]interface{}{},
	})

	var result form
	err := Decode(input, &result)
	aggregate := taskValidationAggregate(t, err)

	want := []string{
		"'rows[0].name' is required",
		"'rows[0].code' is required",
		"'rows[1].id' is required",
		"'rows[2].id' is required",
		"'rows[2].name' is required",
		"'rows[2].code' is required",
	}
	if !reflect.DeepEqual(aggregate.Errors, want) {
		t.Fatalf("missing required errors mismatch:\nwant: %#v\ngot:  %#v", want, aggregate.Errors)
	}
}

func TestTaskValidationAcceptsCompleteFormWithExplicitZeroValues(t *testing.T) {
	t.Parallel()

	input := taskValidationInput([]interface{}{
		map[string]interface{}{"id": 0, "name": "zero", "code": "000"},
		map[string]interface{}{"id": -1, "name": "Ada", "code": "C-1"},
	})

	var form taskValidationForm
	if err := Decode(input, &form); err != nil {
		t.Fatalf("complete required form should decode: %v", err)
	}

	want := []taskValidationRow{
		{ID: 0, Name: "zero", Code: "000"},
		{ID: -1, Name: "Ada", Code: "C-1"},
	}
	if !reflect.DeepEqual(form.Rows, want) {
		t.Fatalf("decoded rows mismatch:\nwant: %#v\ngot:  %#v", want, form.Rows)
	}
}

func TestTaskValidationLegacyMissingFieldsStayIgnored(t *testing.T) {
	t.Parallel()

	type legacyRow struct {
		ID   int
		Name string
	}
	type legacyForm struct {
		Rows []legacyRow `mapstructure:"rows"`
	}

	input := taskValidationInput([]interface{}{
		map[string]interface{}{"id": 1},
		map[string]interface{}{"name": "Ada"},
	})

	var form legacyForm
	if err := Decode(input, &form); err != nil {
		t.Fatalf("untagged fields must retain default optional behavior: %v", err)
	}

	want := []legacyRow{{ID: 1}, {Name: "Ada"}}
	if !reflect.DeepEqual(form.Rows, want) {
		t.Fatalf("legacy decode mismatch:\nwant: %#v\ngot:  %#v", want, form.Rows)
	}
}

func TestTaskValidationCustomTagNameAndNestedPaths(t *testing.T) {
	t.Parallel()

	type line struct {
		SKU string `form:"sku,required"`
		Qty int    `form:"qty,required"`
	}
	type order struct {
		OrderNo string `form:"order_no,required"`
		Lines   []line `form:"lines"`
	}
	type batch struct {
		Orders []order `form:"orders"`
	}

	input := map[string]interface{}{
		"orders": []interface{}{
			map[string]interface{}{
				"order_no": "O-1",
				"lines": []interface{}{
					map[string]interface{}{"qty": 2},
					map[string]interface{}{"sku": "A-1", "qty": "bad"},
				},
			},
			map[string]interface{}{
				"lines": []interface{}{
					map[string]interface{}{"sku": "B-9"},
				},
			},
		},
	}

	var result batch
	decoder, err := NewDecoder(&DecoderConfig{TagName: "form", Result: &result})
	if err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(input); err == nil {
		t.Fatal("expected nested validation errors")
	} else {
		aggregate := taskValidationAggregate(t, err)
		want := []string{
			"'orders[0].lines[0].sku' is required",
			"'orders[0].lines[1].qty' expected type 'int', got unconvertible type 'string', value: 'bad'",
			"'orders[1].order_no' is required",
			"'orders[1].lines[0].qty' is required",
		}
		if !reflect.DeepEqual(aggregate.Errors, want) {
			t.Fatalf("nested errors mismatch:\nwant: %#v\ngot:  %#v", want, aggregate.Errors)
		}
	}
}

func TestTaskAppendErrorsFlattensWrappedAggregate(t *testing.T) {
	t.Parallel()

	wrapped := fmt.Errorf("decode hook failed: %w", &Error{Errors: []string{"first", "second"}})
	got := appendErrors(nil, wrapped)
	want := []string{"first", "second"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("flattened wrapped aggregate mismatch: want %#v, got %#v", want, got)
	}
}

func TestTaskValidationReportsLargeErrorSetWithoutTruncation(t *testing.T) {
	t.Parallel()

	const rowCount = 5000
	rows := make([]interface{}, rowCount)
	for i := 0; i < rowCount; i++ {
		rows[i] = map[string]interface{}{
			"id":   fmt.Sprintf("bad-%d", i),
			"name": i,
		}
	}

	var form taskValidationForm
	err := Decode(taskValidationInput(rows), &form)
	aggregate := taskValidationAggregate(t, err)

	if want := 3 * rowCount; len(aggregate.Errors) != want {
		t.Fatalf("expected %d errors, got %d", want, len(aggregate.Errors))
	}
	for i := 0; i < rowCount; i++ {
		requiredIndex := 3*i + 2
		want := fmt.Sprintf("'rows[%d].code' is required", i)
		if aggregate.Errors[requiredIndex] != want {
			t.Fatalf("row %d required error mismatch: want %q, got %q", i, want, aggregate.Errors[requiredIndex])
		}
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d error(s) decoding:", 3*rowCount)) {
		t.Fatalf("rendered summary did not contain full count:\n%s", err.Error()[:minInt(500, len(err.Error()))])
	}
}

func TestTaskValidationRepeatedFormsRemainStable(t *testing.T) {
	t.Parallel()

	input := taskPerformanceInput(20, false)
	for i := 0; i < 1000; i++ {
		var form taskValidationForm
		if err := Decode(input, &form); err != nil {
			t.Fatalf("complete form %d should decode: %v", i, err)
		}
		if len(form.Rows) != 20 {
			t.Fatalf("form %d decoded %d rows, want 20", i, len(form.Rows))
		}
	}
}

func BenchmarkTaskFormValidation(b *testing.B) {
	input := taskPerformanceInput(20, false)
	var form taskValidationForm
	decoder, err := NewDecoder(&DecoderConfig{Result: &form})
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := decoder.Decode(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTaskFormValidationEndToEnd(b *testing.B) {
	input := taskPerformanceInput(20, false)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var form taskValidationForm
		if err := Decode(input, &form); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTaskFormValidationAggregateErrors(b *testing.B) {
	input := taskPerformanceInput(100, true)
	var form taskValidationForm
	decoder, err := NewDecoder(&DecoderConfig{Result: &form})
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := decoder.Decode(input); err == nil {
			b.Fatal("expected aggregate validation errors")
		}
	}
}

func taskPerformanceInput(rowCount int, invalid bool) map[string]interface{} {
	rows := make([]interface{}, rowCount)
	for i := 0; i < rowCount; i++ {
		if invalid {
			rows[i] = map[string]interface{}{
				"id":   fmt.Sprintf("bad-%d", i),
				"name": i,
			}
			continue
		}

		rows[i] = map[string]interface{}{
			"id":   i,
			"name": "item",
			"code": fmt.Sprintf("C-%d", i),
		}
	}
	return taskValidationInput(rows)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
