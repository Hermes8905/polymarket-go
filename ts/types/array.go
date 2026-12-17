// 翻译自 packages/types/src/array.ts
package types

// NonEmptyArray represents a slice expected to contain at least one element.
type NonEmptyArray[T any] []T

// NewNonEmptyArray constructs a NonEmptyArray from a required head element and optional tail elements.
func NewNonEmptyArray[T any](head T, tail ...T) NonEmptyArray[T] {
	out := make(NonEmptyArray[T], 0, 1+len(tail))
	out = append(out, head)
	out = append(out, tail...)
	return out
}

// IsValid reports whether the slice contains at least one element.
func (a NonEmptyArray[T]) IsValid() bool {
	return len(a) > 0
}
