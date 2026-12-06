package twig

import (
	"fmt"
	"reflect"
	"testing"
)

// Struct for testing attribute cache
type testType struct {
	Field1 string
	Field2 int
	Field3 bool
}

func (t *testType) Method1() string {
	return t.Field1
}

func (t testType) Method2() int {
	return t.Field2
}

// Create many distinct types to stress the attribute cache
type dynamicType struct {
	name   string
	fields map[string]interface{}
}

// Custom interface to showcase reflection
type displayable interface {
	Display() string
}

func (d dynamicType) Display() string {
	return fmt.Sprintf("Type: %s", d.name)
}

// Benchmark the attribute cache with a small number of types
func BenchmarkAttributeCache_FewTypes(b *testing.B) {
	// Reset the attribute cache
	attributeCache.Clear()

	// Create a render context
	ctx := NewRenderContext(nil, nil, nil)
	defer ctx.Release()

	obj := &testType{
		Field1: "test",
		Field2: 123,
		Field3: true,
	}

	// Run the benchmark
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Access different fields and methods
		_, _ = ctx.getAttribute(obj, "Field1")
		_, _ = ctx.getAttribute(obj, "Field2")
		_, _ = ctx.getAttribute(obj, "Field3")
		_, _ = ctx.getAttribute(obj, "Method1")
		_, _ = ctx.getAttribute(obj, "Method2")
	}
}

// Benchmark the attribute cache with many different types
func BenchmarkAttributeCache_ManyTypes(b *testing.B) {
	// Reset the attribute cache
	attributeCache.Clear()

	// Create a render context
	ctx := NewRenderContext(nil, nil, nil)
	defer ctx.Release()

	// Create 2000 different types (more than the cache limit)
	types := make([]interface{}, 2000)
	for i := 0; i < 2000; i++ {
		types[i] = dynamicType{
			name: fmt.Sprintf("Type%d", i),
			fields: map[string]interface{}{
				"field1": fmt.Sprintf("value%d", i),
				"field2": i,
			},
		}
	}

	// Run the benchmark
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Access attributes across different types
		typeIdx := i % 2000
		_, _ = ctx.getAttribute(types[typeIdx], "name")
		_, _ = ctx.getAttribute(types[typeIdx], "fields")
	}
}

// Verify that attribute lookups are cached per type and attribute
func TestAttributeCacheStoresLookups(t *testing.T) {
	attributeCache.Clear()

	ctx := NewRenderContext(nil, nil, nil)
	defer ctx.Release()

	obj := &testType{Field1: "test"}
	if v, _ := ctx.getAttribute(obj, "field1"); v != "test" {
		t.Fatalf("field1 = %v, want test", v)
	}

	key := attributeCacheKey{typ: reflect.TypeOf(*obj), attr: "field1"}
	cached, found := attributeCache.Load(key)
	if !found {
		t.Fatal("expected the lookup to be cached")
	}
	if cached.(attributeCacheEntry).kind != attrField {
		t.Errorf("cached kind = %v, want attrField", cached.(attributeCacheEntry).kind)
	}
}
