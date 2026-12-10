package mapstructure_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mitchellh/mapstructure"
)

type taskOrder struct {
	OrderNo    string    `json:"order_no" mapstructure:"order_no,required"`
	Qty        int       `json:"qty" mapstructure:"qty,required"`
	PostalCode string    `json:"postal_code" mapstructure:"postal_code,required"`
	Tags       []string  `json:"tags" mapstructure:"tags,required"`
	CreatedAt  time.Time `json:"created_at" mapstructure:"created_at,required"`
	Customer   string    `json:"customer" mapstructure:"customer"`
	Amount     float64   `json:"amount" mapstructure:"amount"`
}

const taskOrderJSON = `{
  "order_no": "ORD-20261210-0001",
  "qty": 4,
  "postal_code": "200000",
  "tags": ["a", "b", "c", "d"],
  "created_at": "2026-12-10T08:30:00+08:00",
  "customer": "上海客户",
  "amount": 129.5
}`

func taskWantOrder() taskOrder {
	return taskOrder{
		OrderNo:    "ORD-20261210-0001",
		Qty:        4,
		PostalCode: "200000",
		Tags:       []string{"a", "b", "c", "d"},
		CreatedAt:  time.Date(2026, 12, 10, 8, 30, 0, 0, time.FixedZone("CST", 8*60*60)),
		Customer:   "上海客户",
		Amount:     129.5,
	}
}

func assertTaskOrdersEqual(t *testing.T, got, want taskOrder) {
	t.Helper()

	if got.OrderNo != want.OrderNo {
		t.Errorf("OrderNo = %q, want %q", got.OrderNo, want.OrderNo)
	}
	if got.Qty != want.Qty {
		t.Errorf("Qty = %d, want %d", got.Qty, want.Qty)
	}
	if got.PostalCode != want.PostalCode {
		t.Errorf("PostalCode = %q, want %q", got.PostalCode, want.PostalCode)
	}
	if !reflect.DeepEqual(got.Tags, want.Tags) {
		t.Errorf("Tags = %#v, want %#v", got.Tags, want.Tags)
	}
	if got.CreatedAt.IsZero() || !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("CreatedAt = %v, want instant %v", got.CreatedAt, want.CreatedAt)
	}
	if got.Customer != want.Customer {
		t.Errorf("Customer = %q, want %q", got.Customer, want.Customer)
	}
	if got.Amount != want.Amount {
		t.Errorf("Amount = %v, want %v", got.Amount, want.Amount)
	}
}

func taskGatewayOrder(want taskOrder) map[string]interface{} {
	return map[string]interface{}{
		"order_no":    want.OrderNo,
		"qty":         4,
		"postal_code": 200000,
		"tags":        "a,b,c,d",
		"created_at": map[string]interface{}{
			"seconds": float64(want.CreatedAt.Unix()),
			"nanos":   float64(0),
		},
		"customer": want.Customer,
		"amount":   want.Amount,
	}
}

func taskBatchOrder(want taskOrder) map[string]interface{} {
	return map[string]interface{}{
		"order_no":    want.OrderNo,
		"qty":         "4",
		"postal_code": int64(200000),
		"tags":        "a,b,c,d",
		"created_at":  "2026-12-10T08:30:00+08:00",
		"customer":    want.Customer,
		"amount":      "129.5",
	}
}

func TestTaskOrderThreeIngressPathsAreIdentical(t *testing.T) {
	t.Parallel()

	want := taskWantOrder()

	var direct taskOrder
	if err := json.Unmarshal([]byte(taskOrderJSON), &direct); err != nil {
		t.Fatalf("direct JSON decode failed: %v", err)
	}
	assertTaskOrdersEqual(t, direct, want)

	var viaJSONBoundary taskOrder
	if err := mapstructure.NormalizeJSON([]byte(taskOrderJSON), &viaJSONBoundary); err != nil {
		t.Fatalf("normalized JSON boundary failed: %v", err)
	}
	assertTaskOrdersEqual(t, viaJSONBoundary, want)

	var viaGateway taskOrder
	if err := mapstructure.NormalizeDecode(taskGatewayOrder(want), &viaGateway); err != nil {
		t.Fatalf("gateway map normalization failed: %v", err)
	}
	assertTaskOrdersEqual(t, viaGateway, want)

	var viaBatch taskOrder
	if err := mapstructure.NormalizeDecode(taskBatchOrder(want), &viaBatch); err != nil {
		t.Fatalf("batch weak normalization failed: %v", err)
	}
	assertTaskOrdersEqual(t, viaBatch, want)

	assertTaskOrdersEqual(t, viaJSONBoundary, direct)
	assertTaskOrdersEqual(t, viaGateway, direct)
	assertTaskOrdersEqual(t, viaBatch, direct)
}

func TestTaskOrderLegacyWeakCommaStringRemainsOneElementByDefault(t *testing.T) {
	t.Parallel()

	type legacyOrder struct {
		PostalCode string   `mapstructure:"postal_code"`
		Tags       []string `mapstructure:"tags"`
	}

	input := map[string]interface{}{
		"postal_code": 200000,
		"tags":        "a,b,c,d",
	}

	var weak legacyOrder
	if err := mapstructure.WeakDecode(input, &weak); err != nil {
		t.Fatalf("historical WeakDecode behavior changed: %v", err)
	}
	if weak.PostalCode != "200000" {
		t.Fatalf("weak PostalCode = %q, want 200000", weak.PostalCode)
	}
	if !reflect.DeepEqual(weak.Tags, []string{"a,b,c,d"}) {
		t.Fatalf("historical weak tag lifting = %#v, want one comma string", weak.Tags)
	}

	var normalized legacyOrder
	config := mapstructure.NormalizationDecoderConfig(&normalized)
	decoder, err := mapstructure.NewDecoder(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(input); err != nil {
		t.Fatalf("separator normalization failed: %v", err)
	}
	if !reflect.DeepEqual(normalized.Tags, []string{"a", "b", "c", "d"}) {
		t.Fatalf("normalized Tags = %#v, want four tags", normalized.Tags)
	}
}

func TestTaskOrderRequiredGapsAreReportedWithPaths(t *testing.T) {
	t.Parallel()

	input := map[string]interface{}{
		"order_no":    "ORD-MISSING-FIELDS",
		"postal_code": "",
		"tags":        []string{},
		"created_at":  nil,
	}

	var order taskOrder
	err := mapstructure.NormalizeDecode(input, &order)
	if err == nil {
		t.Fatal("expected required-field errors")
	}

	var aggregate *mapstructure.Error
	if !errors.As(err, &aggregate) {
		t.Fatalf("expected *mapstructure.Error, got %T: %v", err, err)
	}

	wantErrors := []string{
		"'qty' is required",
		"'postal_code' is required",
		"'tags' is required",
		"'created_at' is required",
	}
	if len(aggregate.Errors) != len(wantErrors) {
		t.Fatalf("expected %d ordered errors, got %d: %#v", len(wantErrors), len(aggregate.Errors), aggregate.Errors)
	}
	for i, want := range wantErrors {
		if aggregate.Errors[i] != want {
			t.Errorf("error %d = %q, want %q; all=%#v", i, aggregate.Errors[i], want, aggregate.Errors)
		}
	}

	if order.OrderNo != "ORD-MISSING-FIELDS" {
		t.Errorf("present valid field was not decoded: %#v", order)
	}
}

func TestTaskOrderNonIntegralQtyIsRejectedAtFieldPath(t *testing.T) {
	t.Parallel()

	want := taskWantOrder()
	input := taskGatewayOrder(want)
	input["qty"] = 2.5

	var order taskOrder
	err := mapstructure.NormalizeDecode(input, &order)
	if err == nil {
		t.Fatal("expected non-integral qty to fail")
	}

	var aggregate *mapstructure.Error
	if !errors.As(err, &aggregate) {
		t.Fatalf("expected aggregate error, got %T: %v", err, err)
	}
	if len(aggregate.Errors) != 1 {
		t.Fatalf("expected one qty error, got %#v", aggregate.Errors)
	}
	if !strings.Contains(aggregate.Errors[0], "'qty'") || !strings.Contains(aggregate.Errors[0], "integer") {
		t.Fatalf("qty error does not identify field and integer requirement: %q", aggregate.Errors[0])
	}
	if order.Qty != 0 {
		t.Fatalf("invalid qty was silently truncated to %d", order.Qty)
	}
}

func TestTaskOrderTimeNormalizationForms(t *testing.T) {
	t.Parallel()

	wantInstant := time.Date(2026, 12, 10, 0, 30, 5, 0, time.UTC)
	cases := []struct {
		name  string
		value interface{}
		want  time.Time
	}{
		{name: "rfc3339", value: "2026-12-10T08:30:05+08:00", want: wantInstant},
		{name: "space layout utc", value: "2026-12-10 00:30:05", want: wantInstant},
		{name: "unix map", value: map[string]interface{}{"seconds": float64(wantInstant.Unix()), "nanos": float64(0)}, want: wantInstant},
		{name: "date components", value: map[string]interface{}{
			"year": float64(2026), "month": float64(12), "day": float64(10),
			"hour": float64(0), "minute": float64(30), "second": float64(5),
		}, want: wantInstant},
		{name: "unix milliseconds", value: float64(wantInstant.UnixMilli()), want: wantInstant},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var result struct {
				CreatedAt time.Time `mapstructure:"created_at"`
			}
			config := mapstructure.NormalizationDecoderConfig(&result)
			decoder, err := mapstructure.NewDecoder(config)
			if err != nil {
				t.Fatal(err)
			}
			if err := decoder.Decode(map[string]interface{}{"created_at": tc.value}); err != nil {
				t.Fatalf("time form %T failed: %v", tc.value, err)
			}
			if !result.CreatedAt.Equal(tc.want) {
				t.Fatalf("CreatedAt = %v, want %v", result.CreatedAt, tc.want)
			}
		})
	}
}

func TestTaskOrderInvalidTimeIsReportedInsteadOfZero(t *testing.T) {
	t.Parallel()

	var result struct {
		CreatedAt time.Time `mapstructure:"created_at"`
	}
	err := mapstructure.NormalizeDecode(map[string]interface{}{"created_at": "not-a-time"}, &result)
	if err == nil {
		t.Fatal("expected invalid time error")
	}
	if !strings.Contains(err.Error(), "created_at") || !strings.Contains(err.Error(), "cannot parse") {
		t.Fatalf("error does not identify time field and bad value: %v", err)
	}
	if !result.CreatedAt.IsZero() {
		t.Fatalf("invalid time populated a fake instant: %v", result.CreatedAt)
	}
}

func TestTaskOrderNormalizationThroughput100000(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping throughput probe in short mode")
	}

	const count = 100000
	input := make([]map[string]interface{}, count)
	baseTime := taskWantOrder().CreatedAt
	for i := 0; i < count; i++ {
		input[i] = map[string]interface{}{
			"order_no":    "ORD-BENCH",
			"qty":         i%7 + 1,
			"postal_code": 200000,
			"tags":        "a,b,c,d",
			"created_at": map[string]interface{}{
				"seconds": float64(baseTime.Unix() + int64(i)),
				"nanos":   float64(0),
			},
			"customer": "benchmark",
			"amount":   12.5 + float64(i%100),
		}
	}

	var order taskOrder
	decoder, err := mapstructure.NewDecoder(mapstructure.NormalizationDecoderConfig(&order))
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	for i := 0; i < count; i++ {
		if err := decoder.Decode(input[i]); err != nil {
			t.Fatalf("record %d failed: %v", i, err)
		}
	}
	elapsed := time.Since(start)
	t.Logf("normalized %d generic order maps in %s (%.1f ns/record)", count, elapsed, float64(elapsed.Nanoseconds())/count)
	if order.PostalCode != "200000" || len(order.Tags) != 4 || order.CreatedAt.IsZero() {
		t.Fatalf("benchmark final record incomplete: %#v", order)
	}
}

func BenchmarkTaskOrderNormalization100000(b *testing.B) {
	const count = 100000
	input := make([]map[string]interface{}, count)
	baseTime := taskWantOrder().CreatedAt
	for i := 0; i < count; i++ {
		input[i] = map[string]interface{}{
			"order_no":    "ORD-BENCH",
			"qty":         i%7 + 1,
			"postal_code": 200000,
			"tags":        "a,b,c,d",
			"created_at": map[string]interface{}{
				"seconds": float64(baseTime.Unix() + int64(i)),
				"nanos":   float64(0),
			},
			"customer": "benchmark",
			"amount":   12.5 + float64(i%100),
		}
	}

	var order taskOrder
	decoder, err := mapstructure.NewDecoder(mapstructure.NormalizationDecoderConfig(&order))
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := decoder.Decode(input[i%count]); err != nil {
			b.Fatal(err)
		}
	}
}
