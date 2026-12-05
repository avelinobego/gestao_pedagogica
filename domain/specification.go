package domain

type Specification[T any] interface {
	IsSatisfiedBy(T) bool
}

type SpecificationFunc[T any] func(T) bool

func (s SpecificationFunc[T]) IsSatisfiedBy(value T) bool {
	return s(value)
}

func And[T any](specifications ...Specification[T]) Specification[T] {
	return SpecificationFunc[T](func(value T) bool {
		for _, specification := range specifications {
			if specification == nil || !specification.IsSatisfiedBy(value) {
				return false
			}
		}
		return true
	})
}

func Or[T any](specifications ...Specification[T]) Specification[T] {
	return SpecificationFunc[T](func(value T) bool {
		for _, specification := range specifications {
			if specification != nil && specification.IsSatisfiedBy(value) {
				return true
			}
		}
		return false
	})
}

func Not[T any](specification Specification[T]) Specification[T] {
	return SpecificationFunc[T](func(value T) bool {
		return specification != nil && !specification.IsSatisfiedBy(value)
	})
}
