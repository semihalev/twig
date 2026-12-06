package twig

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// Templates registered from strings must stay renderable when caching is off.
func TestRegisterStringWithCacheDisabled(t *testing.T) {
	engine := New()
	engine.SetDevelopmentMode(true)
	if err := engine.RegisterString("hello", "Hello {{ name }}"); err != nil {
		t.Fatal(err)
	}
	got, err := engine.Render("hello", map[string]interface{}{"name": "World"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Hello World" {
		t.Fatalf("got %q, want %q", got, "Hello World")
	}
}

// A FileSystemLoader must be safe for concurrent use.
func TestFileSystemLoaderConcurrent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "page.twig"), []byte("Hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewFileSystemLoader([]string{dir})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if src, err := loader.Load("page"); err != nil || src != "Hi" {
					t.Errorf("Load: %q, %v", src, err)
					return
				}
				if _, err := loader.GetModifiedTime("page"); err != nil {
					t.Error(err)
					return
				}
				loader.Exists("missing")
			}
		}()
	}
	wg.Wait()
}

// Concurrent renders of cached templates, with relative includes, must not race.
func TestConcurrentRenderRelativeInclude(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pages/a.twig":    "A{% include './part.twig' %}",
		"pages/part.twig": "[{{ name }}]",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	engine := New()
	engine.RegisterLoader(NewFileSystemLoader([]string{dir}))
	// Load once so the goroutines below render cached templates
	if got, err := engine.Render("pages/a.twig", map[string]interface{}{"name": "x"}); err != nil || got != "A[x]" {
		t.Fatalf("got %q, %v", got, err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				got, err := engine.Render("pages/a.twig", map[string]interface{}{"name": "x"})
				if err != nil || got != "A[x]" {
					t.Errorf("got %q, %v", got, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// A relative path is resolved against the template that contains it, not
// the template that was rendered first.
func TestRelativePathFromIncludedTemplate(t *testing.T) {
	engine := New()
	engine.RegisterLoader(NewArrayLoader(map[string]string{
		"page.twig":           "{% include 'partials/outer.twig' %}",
		"partials/outer.twig": "outer:{% include './inner.twig' %}",
		"partials/inner.twig": "inner",
		"inner.twig":          "WRONG",
	}))
	got, err := engine.Render("page.twig", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "outer:inner" {
		t.Fatalf("got %q, want %q", got, "outer:inner")
	}
}

// CompiledLoader.LoadAll must find files with the ".twig.compiled" extension
func TestCompiledLoaderLoadAll(t *testing.T) {
	dir := t.TempDir()
	source := New()
	if err := source.RegisterString("hello", "Hello {{ name }}"); err != nil {
		t.Fatal(err)
	}
	if err := NewCompiledLoader(dir).SaveCompiled(source, "hello"); err != nil {
		t.Fatal(err)
	}

	engine := New()
	if err := NewCompiledLoader(dir).LoadAll(engine); err != nil {
		t.Fatal(err)
	}
	if n := engine.GetCachedTemplateCount(); n != 1 {
		t.Fatalf("LoadAll loaded %d templates, want 1", n)
	}
	got, err := engine.Render("hello", map[string]interface{}{"name": "World"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Hello World" {
		t.Fatalf("got %q, want %q", got, "Hello World")
	}
}

// Corrupt compiled data with a huge length must fail, not allocate it
func TestDeserializeCorruptLength(t *testing.T) {
	data := []byte{1, 0xff, 0xff, 0xff, 0xff} // version 1, name length 4 GiB
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := deserializeBinaryFormat(data); err == nil {
		t.Fatal("want an error for corrupt data")
	}
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Fatalf("allocated %d bytes for 5 bytes of input", allocated)
	}
}

// A FileSystemLoader must not read files outside its paths.
func TestFileSystemLoaderRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "templates")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.twig"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewFileSystemLoader([]string{dir})
	for _, name := range []string{"../secret", "../secret.twig", "a/../../secret"} {
		if src, err := loader.Load(name); err == nil {
			t.Errorf("Load(%q) = %q, want error", name, src)
		}
		if loader.Exists(name) {
			t.Errorf("Exists(%q) = true, want false", name)
		}
	}
}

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
