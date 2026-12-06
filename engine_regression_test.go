package twig

import "testing"

// A cached template must render the same output every time.
func TestCachedTemplateRendersRepeatedly(t *testing.T) {
	engine := New()
	if err := engine.RegisterString("hello", "Hello {{ name }}"); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		got, err := engine.Render("hello", map[string]interface{}{"name": "World"})
		if err != nil {
			t.Fatal(err)
		}
		if got != "Hello World" {
			t.Fatalf("render %d: got %q, want %q", i+1, got, "Hello World")
		}
	}
}
