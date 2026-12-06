package twig

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Loader defines the interface for template loading
type Loader interface {
	// Load loads a template by name, returning its source code
	Load(name string) (string, error)

	// Exists checks if a template exists
	Exists(name string) bool
}

// TimestampAwareLoader is an interface for loaders that can check modification times
type TimestampAwareLoader interface {
	Loader

	// GetModifiedTime returns the last modification time of a template
	GetModifiedTime(name string) (int64, error)
}

// FileSystemLoader loads templates from the file system
type FileSystemLoader struct {
	paths        []string
	suffix       string
	defaultPaths []string
	// Stores paths for each loaded template to avoid repeatedly searching for the file
	templatePaths map[string]string
	mu            sync.RWMutex // guards templatePaths
}

// ArrayLoader loads templates from an in-memory array
type ArrayLoader struct {
	templates map[string]string
}

// ChainLoader chains multiple loaders together
type ChainLoader struct {
	loaders []Loader
}

// NewFileSystemLoader creates a new file system loader
func NewFileSystemLoader(paths []string) *FileSystemLoader {
	// Add default path
	defaultPaths := []string{"."}

	// If no paths provided, use default
	if len(paths) == 0 {
		paths = defaultPaths
	}

	// Normalize paths
	normalizedPaths := make([]string, len(paths))
	for i, path := range paths {
		normalizedPaths[i] = filepath.Clean(path)
	}

	return &FileSystemLoader{
		paths:         normalizedPaths,
		suffix:        ".twig",
		defaultPaths:  defaultPaths,
		templatePaths: make(map[string]string),
	}
}

// find returns the path and file info of a template, using the path cache
// when it can. Names that resolve outside the loader's paths are not found.
func (l *FileSystemLoader) find(name string) (string, os.FileInfo, error) {
	l.mu.RLock()
	filePath, ok := l.templatePaths[name]
	suffix := l.suffix
	l.mu.RUnlock()
	if ok {
		if info, err := os.Stat(filePath); err == nil {
			return filePath, info, nil
		}
		// The file moved or was removed: forget it and search again
		l.mu.Lock()
		delete(l.templatePaths, name)
		l.mu.Unlock()
	}

	for _, path := range l.paths {
		filePath := filepath.Join(path, name)

		// Reject names such as "../secret" that escape the template path
		if rel, err := filepath.Rel(path, filePath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}

		// Add suffix if not already present
		if !strings.HasSuffix(filePath, suffix) {
			filePath += suffix
		}

		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			l.mu.Lock()
			l.templatePaths[name] = filePath
			l.mu.Unlock()
			return filePath, info, nil
		}
	}

	return "", nil, fmt.Errorf("%w: %s", ErrTemplateNotFound, name)
}

// Load loads a template from the file system
func (l *FileSystemLoader) Load(name string) (string, error) {
	filePath, _, err := l.find(name)
	if err != nil {
		return "", err
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("error reading template %s: %w", name, err)
	}

	return string(content), nil
}

// Exists checks if a template exists in the file system
func (l *FileSystemLoader) Exists(name string) bool {
	_, _, err := l.find(name)
	return err == nil
}

// SetSuffix sets the file suffix for templates
func (l *FileSystemLoader) SetSuffix(suffix string) {
	l.mu.Lock()
	l.suffix = suffix
	l.templatePaths = make(map[string]string) // cached paths used the old suffix
	l.mu.Unlock()
}

// GetModifiedTime returns the last modification time of a template file
func (l *FileSystemLoader) GetModifiedTime(name string) (int64, error) {
	_, info, err := l.find(name)
	if err != nil {
		return 0, err
	}

	return info.ModTime().UnixNano(), nil
}

// NewArrayLoader creates a new array loader
func NewArrayLoader(templates map[string]string) *ArrayLoader {
	return &ArrayLoader{
		templates: templates,
	}
}

// Load loads a template from the array
func (l *ArrayLoader) Load(name string) (string, error) {
	if template, ok := l.templates[name]; ok {
		return template, nil
	}

	return "", fmt.Errorf("%w: %s", ErrTemplateNotFound, name)
}

// Exists checks if a template exists in the array
func (l *ArrayLoader) Exists(name string) bool {
	_, ok := l.templates[name]
	return ok
}

// SetTemplate adds or updates a template in the array
func (l *ArrayLoader) SetTemplate(name, template string) {
	l.templates[name] = template
}

// NewChainLoader creates a new chain loader
func NewChainLoader(loaders []Loader) *ChainLoader {
	return &ChainLoader{
		loaders: loaders,
	}
}

// Load loads a template from the first loader that has it
func (l *ChainLoader) Load(name string) (string, error) {
	for _, loader := range l.loaders {
		if loader.Exists(name) {
			return loader.Load(name)
		}
	}

	return "", fmt.Errorf("%w: %s", ErrTemplateNotFound, name)
}

// Exists checks if a template exists in any of the loaders
func (l *ChainLoader) Exists(name string) bool {
	for _, loader := range l.loaders {
		if loader.Exists(name) {
			return true
		}
	}

	return false
}

// AddLoader adds a loader to the chain
func (l *ChainLoader) AddLoader(loader Loader) {
	l.loaders = append(l.loaders, loader)
}
