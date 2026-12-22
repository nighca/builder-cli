package files

// MetadataKey associates a caller-defined value with a File in memory.
// Share the key pointer between writers and readers.
type MetadataKey[T any] struct {
	// Pointers to distinct zero-sized values may compare equal.
	_ byte
}

// Wrap interface values so an explicitly stored nil is distinguishable from absence.
type metadataValue[T any] struct{ value T }

// Metadata returns the stored value and whether the key has been set.
func (f *File) Metadata[T any](key *MetadataKey[T]) (T, bool) {
	v, ok := f.metadata.Load(key)
	if !ok {
		var zero T
		return zero, false
	}
	return v.(metadataValue[T]).value, true
}

// SetMetadata replaces the value for this key without opening or modifying file contents.
// Access to a key is concurrency-safe. Callers synchronize mutations of the value itself.
func (f *File) SetMetadata[T any](key *MetadataKey[T], value T) {
	f.metadata.Store(key, metadataValue[T]{value})
}
